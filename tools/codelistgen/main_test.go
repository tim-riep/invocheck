package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/go-xslt/engine"
)

const testNS = "https://xsd.riep-tech.de/electronic-invoicing/europe"

// gc builds a minimal genericode file.
func gc(name, version string, codes ...string) []byte {
	var rows strings.Builder
	for _, c := range codes {
		fmt.Fprintf(&rows, `<Row><Value ColumnRef="Code"><SimpleValue>%s</SimpleValue></Value></Row>`, c)
	}
	return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<gc:CodeList xmlns:gc="http://docs.oasis-open.org/codelist/ns/genericode/1.0/" xmlns="">
  <Identification><ShortName>%s</ShortName><Version>%s</Version></Identification>
  <ColumnSet><Column Id="Code" Use="required"><ShortName>Code</ShortName><Data Type="string"/></Column></ColumnSet>
  <SimpleCodeList>%s</SimpleCodeList>
</gc:CodeList>`, name, version, rows.String()))
}

// zipOf packs files into an in-memory ZIP archive.
func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// documentSchema is a stand-in for the billing document that extends the
// generated base type.
const documentSchema = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"
    xmlns:en="` + testNS + `" targetNamespace="` + testNS + `" elementFormDefault="qualified">
  <xs:include schemaLocation="codelists.xsd"/>
  <xs:element name="BillingDocument">
    <xs:complexType>
      <xs:complexContent>
        <xs:extension base="en:CodeListRulesType">
          <xs:sequence>
            <xs:element name="IssueDate" type="xs:date"/>
            <xs:element name="DocumentTypeCode" type="xs:string"/>
            <xs:element name="DocumentCurrencyCode" type="xs:string"/>
            <xs:element name="TaxCurrencyCode" type="xs:string" minOccurs="0"/>
          </xs:sequence>
        </xs:extension>
      </xs:complexContent>
    </xs:complexType>
  </xs:element>
</xs:schema>`

// testBindings binds the elements of documentSchema. It is independent of the
// shipped bindings.xml, which grows with the data model.
const testBindings = `<codeListBindings targetNamespace="` + testNS + `" typeName="CodeListRulesType" issueDatePath="en:IssueDate">
  <binding term="BT-3" path="en:DocumentTypeCode" list="1001"/>
  <binding term="BT-5" path="en:DocumentCurrencyCode" list="Currency"/>
  <binding term="BT-6" path="en:TaxCurrencyCode" list="Currency"/>
</codeListBindings>`

func TestGenerateDateDependentRules(t *testing.T) {
	// Two outer releases, one of them delivered twice, one as a nested ZIP.
	r1 := zipOf(t, map[string][]byte{
		"1001.gc":     gc("1001", "2024-01-01", "380", "381"),
		"Currency.gc": gc("Currency", "2024-01-01", "EUR", "BGN"),
	})
	r2 := zipOf(t, map[string][]byte{
		"1001.gc":     gc("1001", "2025-01-01", "380", "381", "471"),
		"Currency.gc": gc("Currency", "2025-01-01", "EUR"),
	})
	r3 := zipOf(t, map[string][]byte{ // same content as r2: must merge into one segment
		"1001.gc":     gc("1001", "2025-06-01", "381", "380", "471"),
		"Currency.gc": gc("Currency", "2025-06-01", "EUR"),
	})
	outer := zipOf(t, map[string][]byte{
		"r1.zip": r1, "r1 (copy).zip": r1, "r2.zip": r2, "nested/r3.zip": zipOf(t, map[string][]byte{"r3.zip": r3}),
	})

	c := newCollector()
	if err := c.addFile("all.zip", outer); err != nil {
		t.Fatal(err)
	}
	schema, msgs, err := generate(c.sorted(), []byte(testBindings), defaultXSLT)
	if err != nil {
		t.Fatalf("%v\nmessages: %v", err, msgs)
	}
	if strings.Contains(schema, "2025-06-01')") {
		t.Errorf("unchanged release 2025-06-01 should not start a new segment:\n%s", schema)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "codelists.xsd"), []byte(schema), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		date, typ, cur, tax string
		valid               bool
	}{
		{"2024-06-30", "380", "EUR", "", true},
		{"2024-06-30", "471", "EUR", "", false}, // 471 only from 2025-01-01
		{"2025-01-01", "471", "EUR", "", true},
		{"2024-12-31", "380", "BGN", "", true}, // BGN until 2024-12-31
		{"2025-01-01", "380", "BGN", "", false},
		{"2025-01-01", "380", "EUR", "BGN", false}, // TaxCurrencyCode checked too
		{"2020-01-01", "381", "EUR", "", true},     // before first release: oldest applies
		{"2030-01-01", "999", "EUR", "", false},
		{"2025-01-01", "380|381", "EUR", "", false}, // separator must not bridge two codes
	}
	for _, tc := range cases {
		tax := ""
		if tc.tax != "" {
			tax = "<TaxCurrencyCode>" + tc.tax + "</TaxCurrencyCode>"
		}
		inst := fmt.Sprintf(`<BillingDocument xmlns="%s"><IssueDate>%s</IssueDate><DocumentTypeCode>%s</DocumentTypeCode><DocumentCurrencyCode>%s</DocumentCurrencyCode>%s</BillingDocument>`,
			testNS, tc.date, tc.typ, tc.cur, tax)
		res := engine.Validate(engine.ValidateRequest{
			Schemas: []string{documentSchema}, Instance: inst, Version: engine.XSD11, BaseDir: dir,
		})
		if res.Valid != tc.valid {
			t.Errorf("%+v: valid=%v, want %v, diagnostics %v", tc, res.Valid, tc.valid, res.Diagnostics)
		}
	}
}

func TestConflictingDuplicateIsRejected(t *testing.T) {
	c := newCollector()
	if err := c.addFile("a.gc", gc("1001", "2024-01-01", "380")); err != nil {
		t.Fatal(err)
	}
	if err := c.addFile("b.gc", gc("1001", "2024-01-01", "381")); err == nil {
		t.Fatal("expected an error for two different lists with the same name and version")
	}
}

func TestUnknownListInBindingFails(t *testing.T) {
	c := newCollector()
	c.addFile("a.gc", gc("1001", "2024-01-01", "380"))
	bindings := []byte(`<codeListBindings targetNamespace="` + testNS + `" typeName="T" issueDatePath="en:IssueDate">
  <binding term="BT-5" path="en:DocumentCurrencyCode" list="Currency"/></codeListBindings>`)
	if _, _, err := generate(c.sorted(), bindings, defaultXSLT); err == nil {
		t.Fatal("expected an error for a binding to a list that is not in any release")
	}
}

// mandatoryTail holds the mandatory groups that follow the optional content
// of every real-data sample document.
const mandatoryTail = `<ProcessControl><SpecificationIdentifier>urn:cen.eu:en16931:2017</SpecificationIdentifier></ProcessControl><Seller><Name>Seller Ltd</Name><VATIdentifier>DE123456789</VATIdentifier><PostalAddress><CountryCode>DE</CountryCode></PostalAddress></Seller><Buyer><Name>Buyer Ltd</Name><PostalAddress><CountryCode>DE</CountryCode></PostalAddress></Buyer><DocumentTotals><LineNetTotal>100.00</LineNetTotal><TotalWithoutVAT>100.00</TotalWithoutVAT><VATTotal>19.00</VATTotal><TotalWithVAT>119.00</TotalWithVAT><AmountDue>119.00</AmountDue></DocumentTotals><VATBreakdown><TaxableAmount>100.00</TaxableAmount><VATAmount>19.00</VATAmount><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate></VATBreakdown><Line><LineIdentifier>1</LineIdentifier><Quantity>1</Quantity><UnitCode>C62</UnitCode><NetAmount>100.00</NetAmount><PriceDetails><NetPrice>100.00</NetPrice></PriceDetails><VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate></VATInformation><ItemInformation><Name>Item</Name></ItemInformation></Line>`

// artefacts is the copy of en16931-xsd that holds the generated files.
const artefacts = "../../en16931-xsd"

// TestRealData validates sample documents against the full schema set built
// from real releases. Set CODELISTGEN_INPUT to a ZIP or directory with the
// genericode releases. CODELISTGEN_SCHEMAS changes the directory holding
// en16931-billing-document.xsd and the schemas it includes, by default the
// schema of en16931-xsd in this repository.
func TestRealData(t *testing.T) {
	input, schemas := os.Getenv("CODELISTGEN_INPUT"), os.Getenv("CODELISTGEN_SCHEMAS")
	if input == "" {
		t.Skip("CODELISTGEN_INPUT not set")
	}
	if schemas == "" {
		schemas = filepath.Join(artefacts, "schema")
	}
	c := newCollector()
	if err := c.addPath(input); err != nil {
		t.Fatal(err)
	}
	out, msgs, err := generate(c.sorted(), defaultBindings, defaultXSLT)
	if err != nil {
		t.Fatalf("%v\nmessages: %v", err, msgs)
	}
	dir := t.TempDir()
	for _, f := range []string{"en16931-primitive-types.xsd", "en16931-semantic-types.xsd", "en16931-billing-document.xsd"} {
		b, err := os.ReadFile(filepath.Join(schemas, f))
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, f), b, 0o644)
	}
	os.WriteFile(filepath.Join(dir, "en16931-codelists.xsd"), []byte(out), 0o644)
	entry, _ := os.ReadFile(filepath.Join(dir, "en16931-billing-document.xsd"))

	cases := []struct {
		date, typ, cur, obj string
		valid               bool
	}{
		{"2026-10-17", "380", "EUR", "", true},
		{"2025-05-14", "471", "EUR", "", false},
		{"2025-05-15", "471", "EUR", "", true},
		{"2026-05-14", "380", "BGN", "", true},
		{"2026-05-15", "380", "BGN", "", false},
		{"2026-10-17", "380", "XCG", "", true},
		{"2026-05-14", "380", "XCG", "", false},
		{"2026-10-17", "380", "EUR", `<BilledObjectIdentifier>M-1</BilledObjectIdentifier>`, true},
		{"2026-10-17", "380", "EUR", `<BilledObjectIdentifier schemeID="AAA">M-1</BilledObjectIdentifier>`, true},
		{"2026-10-17", "380", "EUR", `<BilledObjectIdentifier schemeID="QQQ">M-1</BilledObjectIdentifier>`, false},
		{"2026-10-17", "380", "EUR", `<BilledObjectIdentifier schemeID="AAA" schemeVersionID="1">M-1</BilledObjectIdentifier>`, false},
		{"2026-10-17", "380", "EUR", `<Note><Content>a</Content></Note><Note><SubjectCode>AAI</SubjectCode><Content>b</Content></Note>`, true},
		{"2026-10-17", "380", "EUR", `<Note><SubjectCode>QQQ</SubjectCode><Content>b</Content></Note>`, false},
		{"2026-10-17", "380", "EUR", `<Note><SubjectCode>AAI</SubjectCode></Note>`, false},
	}
	for _, tc := range cases {
		inst := fmt.Sprintf(`<BillingDocument xmlns="%s"><DocumentNumber>1</DocumentNumber><IssueDate>%s</IssueDate><DocumentTypeCode>%s</DocumentTypeCode><DocumentCurrencyCode>%s</DocumentCurrencyCode><PaymentDueDate>2026-11-30</PaymentDueDate>%s%s</BillingDocument>`,
			testNS, tc.date, tc.typ, tc.cur, tc.obj, mandatoryTail)
		res := engine.Validate(engine.ValidateRequest{Schemas: []string{string(entry)}, Instance: inst, Version: engine.XSD11, BaseDir: dir})
		if res.Valid != tc.valid {
			t.Errorf("%+v: valid=%v, want %v, diagnostics %v", tc, res.Valid, tc.valid, res.Diagnostics)
		}
	}
}

// TestGeneratedUpToDate makes sure that the generated files in en16931-xsd
// are what codelistgen writes from the releases in CODELISTGEN_INPUT, so
// that nobody edits them by hand.
func TestGeneratedUpToDate(t *testing.T) {
	input := os.Getenv("CODELISTGEN_INPUT")
	if input == "" {
		t.Skip("CODELISTGEN_INPUT not set")
	}
	c := newCollector()
	if err := c.addPath(input); err != nil {
		t.Fatal(err)
	}
	lists := c.sorted()
	schema, msgs, err := generate(lists, defaultBindings, defaultXSLT)
	if err != nil {
		t.Fatalf("%v\nmessages: %v", err, msgs)
	}
	names, err := labels(lists)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var versions []string
	for _, l := range lists {
		if !seen[l.Version] {
			seen[l.Version] = true
			versions = append(versions, l.Version)
		}
	}
	for file, want := range map[string]string{
		filepath.Join(artefacts, "schema", "en16931-codelists.xsd"):            schema,
		filepath.Join(artefacts, "visualization", "billing-to-html-codes.xsl"): labelsModule(names, versions),
	} {
		got, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s is not what codelistgen writes from %s. Generate it again, see the README.", file, input)
		}
	}
}
