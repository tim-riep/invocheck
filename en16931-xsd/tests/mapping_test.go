package tests

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/tim-riep/go-xslt/engine"
)

// Every mapping is tested by a round trip: every valid test case is mapped
// to the syntax and back, and must come out with the same content. Every
// element of the test cases must be covered by the mapping table.
//
// With EN16931_UBL_SCHEMA_DIR set to the UBL 2.1 schemas (xsdrt of the OASIS
// UBL-2.1.zip, with maindoc and common), every UBL document produced on the
// way is also validated against the UBL schema, and with
// EN16931_CII_SCHEMA_DIR set to the directory of
// CrossIndustryInvoice_100pD16B.xsd every CII document against the CII
// schema.
//
// The mappings lie in ../mapping/<syntax>. EN16931_MAPPING_DIR changes
// ../mapping.

// syntaxes are the mappings under test.
var syntaxes = []string{"ubl", "cii"}

func mappingDir(syntax string) string {
	root := filepath.Join("..", "mapping")
	if d := os.Getenv("EN16931_MAPPING_DIR"); d != "" {
		root = d
	}
	return filepath.Join(root, syntax)
}

func compileSheet(t *testing.T, syntax, name string) *engine.Stylesheet {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(mappingDir(syntax), name))
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.Abs(mappingDir(syntax))
	if err != nil {
		t.Fatal(err)
	}
	// BaseDir resolves the include of handlers.xsl.
	sheet, diags := engine.Compile(engine.Request{Stylesheet: string(b), BaseDir: dir})
	for _, d := range diags {
		if d.Severity == engine.SeverityError {
			t.Fatalf("%s: %s", name, d.Message)
		}
	}
	return sheet
}

// sheets are the generated stylesheets of a mapping.
type sheets struct {
	to, from, checks, export *engine.Stylesheet
}

func compileMapping(t *testing.T, syntax string) sheets {
	t.Helper()
	return sheets{
		to:     compileSheet(t, syntax, "billing-to-"+syntax+".xsl"),
		from:   compileSheet(t, syntax, syntax+"-to-billing.xsl"),
		checks: compileSheet(t, syntax, syntax+"-checks.xsl"),
		export: compileSheet(t, syntax, "billing-to-"+syntax+"-checks.xsl"),
	}
}

func transform(sheet *engine.Stylesheet, source string) (string, error) {
	res := sheet.Transform(engine.TransformRequest{Source: source})
	var msgs []string
	for _, d := range res.Diagnostics {
		if d.Severity == engine.SeverityError {
			msgs = append(msgs, d.Message)
		}
	}
	if len(msgs) > 0 {
		return "", fmt.Errorf("%s", strings.Join(msgs, "; "))
	}
	return res.Output, nil
}

// leaf is one value of a document: an element with text or an attribute,
// identified by its path of local names.
type leaf struct {
	path  string // /BillingDocument/Seller/Name or .../Identifier/@schemeID
	elem  string // path of the element the value belongs to
	value string
}

// leaves lists the values of a document in document order.
func leaves(doc string) ([]leaf, error) {
	dec := xml.NewDecoder(strings.NewReader(doc))
	var stack []string
	var text strings.Builder
	var out []leaf
	children := []int{0}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			children[len(children)-1]++
			stack = append(stack, tok.Name.Local)
			children = append(children, 0)
			text.Reset()
			p := "/" + strings.Join(stack, "/")
			for _, a := range tok.Attr {
				if a.Name.Space == "xmlns" || a.Name.Local == "xmlns" {
					continue
				}
				out = append(out, leaf{path: p + "/@" + a.Name.Local, elem: p, value: a.Value})
			}
		case xml.CharData:
			text.Write(tok)
		case xml.EndElement:
			p := "/" + strings.Join(stack, "/")
			if children[len(children)-1] == 0 {
				out = append(out, leaf{path: p, elem: p, value: text.String()})
			}
			text.Reset()
			stack = stack[:len(stack)-1]
			children = children[:len(children)-1]
		}
	}
}

// mappedPaths returns the element paths on our side that the mapping table
// covers. A term with a handler covers its element with everything below.
// A group adds its element to the path of its children, if it has one.
func mappedPaths(t *testing.T, syntax string) map[string]bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(mappingDir(syntax), "mapping.xml"))
	if err != nil {
		t.Fatal(err)
	}
	// en:Identifier[@schemeID] covers Identifier, en:X/@schemeID covers X.
	local := func(s string) string {
		s = strings.TrimSpace(s)
		if i := strings.IndexAny(s, "[/"); i >= 0 {
			s = s[:i]
		}
		if i := strings.Index(s, ":"); i >= 0 {
			return s[i+1:]
		}
		return s
	}
	paths := map[string]bool{}
	dec := xml.NewDecoder(strings.NewReader(string(b)))
	stack := []string{""} // our path of each open mapping element
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return paths
		}
		if err != nil {
			t.Fatal(err)
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			path := stack[len(stack)-1]
			ours := false
			for _, a := range tok.Attr {
				if a.Name.Local == "ours" && a.Name.Space == "" {
					path += "/" + local(a.Value)
					ours = true
				}
			}
			// A term without ours is only written to the syntax. A group
			// with a handler covers everything below its element.
			handler := false
			for _, a := range tok.Attr {
				if a.Name.Local == "handler" && a.Name.Space == "" {
					handler = true
				}
			}
			if ours && (tok.Name.Local == "term" || handler) {
				paths[path] = true
			}
			stack = append(stack, path)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
}

func TestMappingRoundTrip(t *testing.T) {
	for _, syntax := range syntaxes {
		t.Run(syntax, func(t *testing.T) { roundTrip(t, syntax) })
	}
}

func roundTrip(t *testing.T, syntax string) {
	m := compileMapping(t, syntax)
	mapped := mappedPaths(t, syntax)

	files, err := filepath.Glob(filepath.Join("cases", "*", "valid-*.xml"))
	if err != nil || len(files) == 0 {
		t.Fatal("no valid test cases found")
	}
	sort.Strings(files)
	unmapped := map[string]bool{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		orig, err := leaves(string(b))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		var want []leaf
		for _, l := range orig {
			if isMapped(mapped, l.elem) {
				want = append(want, l)
			} else {
				unmapped[l.elem] = true
			}
		}

		// A document that the syntax cannot hold must be reported before
		// the mapping, and only such a document.
		key := filepath.ToSlash(strings.TrimPrefix(f, "cases"+string(filepath.Separator)))
		report, err := transform(m.export, string(b))
		if err != nil {
			t.Errorf("%s: export checks: %v", f, err)
			continue
		}
		if got, want := failedRules(report), exportExpected[syntax][key]; strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%s: export checks fail with %v, want %v\n%s", f, got, want, report)
		}
		source := string(b)
		if len(exportExpected[syntax][key]) > 0 {
			// The reported occurrences are removed, the rest must make the
			// round trip.
			source = prune(t, source, report)
			if orig, err = leaves(source); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			want = want[:0]
			for _, l := range orig {
				if isMapped(mapped, l.elem) {
					want = append(want, l)
				}
			}
		}
		doc, err := transform(m.to, source)
		if err != nil {
			t.Errorf("%s: to %s: %v", f, syntax, err)
			continue
		}
		// What the mapping writes, it must be able to read: no check may fail.
		if report, err := transform(m.checks, doc); err != nil {
			t.Errorf("%s: checks: %v", f, err)
		} else if strings.Contains(report, "failed-assert") {
			t.Errorf("%s: the document written by the mapping fails its own checks:\n%s", f, report)
		}
		back, err := transform(m.from, doc)
		if err != nil {
			t.Errorf("%s: from %s: %v", f, syntax, err)
			continue
		}
		got, err := leaves(back)
		if err != nil {
			t.Errorf("%s: result is not well-formed: %v", f, err)
			continue
		}
		if a, b := render(want), render(got); a != b {
			t.Errorf("%s: round trip differs\nwant:\n%s\ngot:\n%s\n%s:\n%s", f, a, b, syntax, doc)
		}
	}
	if len(unmapped) > 0 {
		var list []string
		for p := range unmapped {
			list = append(list, p)
		}
		sort.Strings(list)
		t.Errorf("%d element paths of the test cases are not mapped: %v", len(list), list)
	}
}

var failedLocation = regexp.MustCompile(`<svrl:failed-assert[^>]*\blocation="([^"]+)"`)

// prune removes the elements at the locations of an SVRL report from a
// document.
func prune(t *testing.T, doc, report string) string {
	t.Helper()
	var locs []string
	for _, m := range failedLocation.FindAllStringSubmatch(report, -1) {
		locs = append(locs, "'"+m[1]+"'")
	}
	sheet, diags := engine.Compile(engine.Request{Stylesheet: `<xsl:stylesheet version="2.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform">
  <xsl:template match="@*|node()"><xsl:copy><xsl:apply-templates select="@*|node()"/></xsl:copy></xsl:template>
  <xsl:template match="*[string-join(for $n in ancestor-or-self::* return concat('/', name($n), '[', count($n/preceding-sibling::*[node-name(.) = node-name($n)]) + 1, ']'), '') = (` + strings.Join(locs, ", ") + `)]"/>
</xsl:stylesheet>`})
	if sheet == nil {
		t.Fatal(diags)
	}
	out, err := transform(sheet, doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// exportExpected lists, per syntax, the test cases that the syntax cannot
// hold, with the rules of the export checks that report it.
var exportExpected = map[string]map[string][]string{
	"cii": {
		// CII holds one preceding invoice reference only.
		"BASE/valid-header-invoice.xml":     {"CII-EXP-0"},
		"BASE/valid-header-credit-note.xml": {"CII-EXP-0"},
	},
}

var failedRule = regexp.MustCompile(`<svrl:failed-assert[^>]*\bid="([^"]+)"`)

// failedRules lists the distinct rules of the failed asserts of an SVRL
// report, sorted.
func failedRules(report string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range failedRule.FindAllStringSubmatch(report, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	sort.Strings(out)
	return out
}

func render(ls []leaf) string {
	var b strings.Builder
	for _, l := range ls {
		fmt.Fprintf(&b, "  %s = %q\n", l.path, l.value)
	}
	return b.String()
}

// TestMappingFromUBLKeepsAll checks that the way from UBL takes over every
// value, also where our schema allows only one. The cardinality is left to
// the validation of the result.
func TestMappingFromUBLKeepsAll(t *testing.T) {
	fromUBL := compileSheet(t, "ubl", "ubl-to-billing.xsl")
	ubl := `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
    xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
    xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">
  <cbc:ID>1</cbc:ID>
  <cac:ProjectReference><cbc:ID>P1</cbc:ID></cac:ProjectReference>
  <cac:ProjectReference><cbc:ID>P2</cbc:ID></cac:ProjectReference>
</Invoice>`
	out, err := transform(fromUBL, ubl)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, "<ProjectReference>"); n != 2 {
		t.Fatalf("want 2 ProjectReference, got %d:\n%s", n, out)
	}
	full := loadSchemas(t, schemaDir())
	res := validate(full, full.write(t), out)
	if res.Valid {
		t.Fatal("result with two ProjectReference must be invalid")
	}
	found := false
	for _, d := range res.Diagnostics {
		if strings.Contains(d.Message+d.Path, "ProjectReference") {
			found = true
		}
	}
	if !found {
		t.Errorf("no diagnostic names ProjectReference: %v", res.Diagnostics)
	}
}

// isMapped reports whether an element path or one of its ancestors is mapped.
func isMapped(mapped map[string]bool, path string) bool {
	for p := path; p != ""; p = p[:strings.LastIndex(p, "/")] {
		if mapped[p] {
			return true
		}
	}
	return false
}

// TestUBLChecks checks the conditions the mapping relies on, reported as
// SVRL by ubl-checks.xsl.
func TestUBLChecks(t *testing.T) {
	checks := compileSheet(t, "ubl", "ubl-checks.xsl")
	party := func(id string) string {
		return `<cac:Party><cac:PartyIdentification><cbc:ID schemeID="SEPA">` + id + `</cbc:ID></cac:PartyIdentification></cac:Party>`
	}
	doc := func(seller, payee string) string {
		return `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
    xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
    xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">
  <cac:AccountingSupplierParty>` + seller + `</cac:AccountingSupplierParty>` + payee + `
</Invoice>`
	}
	for name, tc := range map[string]struct {
		doc    string
		failed bool
	}{
		"seller only":      {doc(party("DE98ZZZ1"), ""), false},
		"seller and payee": {doc(party("DE98ZZZ1"), `<cac:PayeeParty><cac:PartyIdentification><cbc:ID schemeID="SEPA">DE98ZZZ2</cbc:ID></cac:PartyIdentification></cac:PayeeParty>`), true},
	} {
		out, err := transform(checks, tc.doc)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := strings.Contains(out, `id="UBL-MAP-1"`); got != tc.failed {
			t.Errorf("%s: UBL-MAP-1 failed=%v, want %v\n%s", name, got, tc.failed, out)
		}
	}

	// The code must be the same in every cac:PaymentMeans, text and
	// remittance information where given.
	means := func(code, name, id string) string {
		m := `<cac:PaymentMeans><cbc:PaymentMeansCode`
		if name != "" {
			m += ` name="` + name + `"`
		}
		m += `>` + code + `</cbc:PaymentMeansCode>`
		if id != "" {
			m += `<cbc:PaymentID>` + id + `</cbc:PaymentID>`
		}
		return m + `</cac:PaymentMeans>`
	}
	for name, tc := range map[string]struct {
		means string
		rule  string // failed rule, empty if none
	}{
		"same":           {means("30", "Transfer", "R1") + means("30", "Transfer", "R1"), ""},
		"other code":     {means("30", "", "") + means("58", "", ""), "UBL-MAP-2"},
		"text only once": {means("30", "Transfer", "R1") + means("30", "", ""), ""},
		"other text":     {means("30", "Transfer", "") + means("30", "Card", ""), "UBL-MAP-3"},
		"other payment":  {means("30", "", "R1") + means("30", "", "R2"), "UBL-MAP-4"},
	} {
		out, err := transform(checks, doc("", tc.means))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, r := range []string{"UBL-MAP-2", "UBL-MAP-3", "UBL-MAP-4"} {
			if got := strings.Contains(out, `id="`+r+`"`); got != (r == tc.rule) {
				t.Errorf("%s: %s failed=%v, want %v\n%s", name, r, got, r == tc.rule, out)
			}
		}
	}
}

// TestMappingChargeIndicator checks that every lexical form of the boolean
// cbc:ChargeIndicator is read.
func TestMappingChargeIndicator(t *testing.T) {
	fromUBL := compileSheet(t, "ubl", "ubl-to-billing.xsl")
	ac := func(indicator, amount string) string {
		return `<cac:AllowanceCharge><cbc:ChargeIndicator>` + indicator + `</cbc:ChargeIndicator><cbc:Amount currencyID="EUR">` + amount + `</cbc:Amount></cac:AllowanceCharge>`
	}
	ubl := `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
    xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
    xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">` +
		ac("false", "1.00") + ac(" 0 ", "2.00") + ac("true", "3.00") + ac("1", "4.00") + `</Invoice>`
	out, err := transform(fromUBL, ubl)
	if err != nil {
		t.Fatal(err)
	}
	ls, err := leaves(out)
	if err != nil {
		t.Fatal(err)
	}
	got := render(ls)
	want := render([]leaf{
		{path: "/BillingDocument/DocumentAllowance/Amount", value: "1.00"},
		{path: "/BillingDocument/DocumentAllowance/Amount", value: "2.00"},
		{path: "/BillingDocument/DocumentCharge/Amount", value: "3.00"},
		{path: "/BillingDocument/DocumentCharge/Amount", value: "4.00"},
	})
	if got != want {
		t.Errorf("want\n%s\ngot\n%s", want, got)
	}
}

// TestMappingUBLSchema validates the UBL documents of the round trip against
// the UBL 2.1 schemas.
func TestMappingUBLSchema(t *testing.T) {
	dir := os.Getenv("EN16931_UBL_SCHEMA_DIR")
	if dir == "" {
		t.Skip("EN16931_UBL_SCHEMA_DIR not set")
	}
	toUBL := compileSheet(t, "ubl", "billing-to-ubl.xsl")
	schemas := map[string]string{}
	for _, root := range []string{"Invoice", "CreditNote"} {
		b, err := os.ReadFile(filepath.Join(dir, "maindoc", "UBL-"+root+"-2.1.xsd"))
		if err != nil {
			t.Fatal(err)
		}
		schemas[root] = string(b)
	}
	maindoc := filepath.Join(dir, "maindoc")
	files, _ := filepath.Glob(filepath.Join("cases", "*", "valid-*.xml"))
	sort.Strings(files)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		ubl, err := transform(toUBL, string(b))
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		root := "Invoice"
		if strings.Contains(ubl[:min(len(ubl), 200)], "<CreditNote") {
			root = "CreditNote"
		}
		res := engine.Validate(engine.ValidateRequest{
			Schemas:  []string{schemas[root]},
			Instance: ubl,
			Version:  engine.XSD10,
			BaseDir:  maindoc,
		})
		if !res.Valid {
			t.Errorf("%s: UBL output is not schema valid: %v", f, res.Diagnostics)
		}
	}
}

// TestUBLChecksCurrency checks that amounts in a foreign currency are
// reported, apart from the VAT total in accounting currency.
func TestUBLChecksCurrency(t *testing.T) {
	checks := compileSheet(t, "ubl", "ubl-checks.xsl")
	doc := func(subtotal, accounting string) string {
		return `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
    xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
    xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">
  <cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode><cbc:TaxCurrencyCode>SEK</cbc:TaxCurrencyCode>
  <cac:TaxTotal><cbc:TaxAmount currencyID="EUR">19.00</cbc:TaxAmount>
    <cac:TaxSubtotal><cbc:TaxAmount currencyID="` + subtotal + `">19.00</cbc:TaxAmount></cac:TaxSubtotal></cac:TaxTotal>
  <cac:TaxTotal><cbc:TaxAmount currencyID="` + accounting + `">210.00</cbc:TaxAmount></cac:TaxTotal>
</Invoice>`
	}
	for name, tc := range map[string]struct {
		doc    string
		failed bool
	}{
		"document and accounting currency": {doc("EUR", "SEK"), false},
		"subtotal in accounting currency":  {doc("SEK", "SEK"), true},
		"third currency":                   {doc("EUR", "USD"), true},
	} {
		out, err := transform(checks, tc.doc)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := strings.Contains(out, `id="UBL-MAP-5"`); got != tc.failed {
			t.Errorf("%s: UBL-MAP-5 failed=%v, want %v\n%s", name, got, tc.failed, out)
		}
	}
}

// TestUBLChecksCreditNoteDueDate checks that a credit note gives the payment
// due date in one cac:PaymentMeans at most.
func TestUBLChecksCreditNoteDueDate(t *testing.T) {
	checks := compileSheet(t, "ubl", "ubl-checks.xsl")
	means := `<cac:PaymentMeans><cbc:PaymentMeansCode>30</cbc:PaymentMeansCode><cbc:PaymentDueDate>2026-11-16</cbc:PaymentDueDate></cac:PaymentMeans>`
	doc := func(root, body string) string {
		return `<` + root + ` xmlns="urn:oasis:names:specification:ubl:schema:xsd:` + root + `-2"
    xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
    xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">` + body + `</` + root + `>`
	}
	for name, tc := range map[string]struct {
		doc    string
		failed bool
	}{
		"credit note, once":  {doc("CreditNote", means), false},
		"credit note, twice": {doc("CreditNote", means+means), true},
		"invoice, twice":     {doc("Invoice", means+means), false},
	} {
		out, err := transform(checks, tc.doc)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := strings.Contains(out, `id="UBL-MAP-6"`); got != tc.failed {
			t.Errorf("%s: UBL-MAP-6 failed=%v, want %v\n%s", name, got, tc.failed, out)
		}
	}
}

// TestUBLChecksUnmapped checks that content the mapping does not read is
// reported as fatal, unless UBL requires it.
func TestUBLChecksUnmapped(t *testing.T) {
	checks := compileSheet(t, "ubl", "ubl-checks.xsl")
	doc := func(body string) string {
		return `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"
    xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
    xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">` + body + `</Invoice>`
	}
	for name, tc := range map[string]struct {
		body     string
		location string // reported location, empty if nothing is reported
	}{
		"mapped":             {`<cbc:ID>1</cbc:ID>`, ""},
		"unmapped element":   {`<cbc:ID>1</cbc:ID><cbc:UUID>x</cbc:UUID>`, "/Invoice[1]/cbc:UUID[1]"},
		"unmapped attribute": {`<cbc:ID schemeAgencyID="9">1</cbc:ID>`, "/Invoice[1]/cbc:ID[1]/@schemeAgencyID"},
		"unmapped in party": {`<cac:AccountingSupplierParty><cac:Party><cac:PostalAddress><cbc:BuildingNumber>5</cbc:BuildingNumber>` +
			`<cac:Country><cbc:IdentificationCode>DE</cbc:IdentificationCode></cac:Country></cac:PostalAddress></cac:Party></cac:AccountingSupplierParty>`,
			"/Invoice[1]/cac:AccountingSupplierParty[1]/cac:Party[1]/cac:PostalAddress[1]/cbc:BuildingNumber[1]"},
		// Elements that no predicate of the mapping selects are lost.
		"reference of no kind read": {`<cac:InvoiceLine><cac:DocumentReference><cbc:ID>X</cbc:ID></cac:DocumentReference></cac:InvoiceLine>`,
			"/Invoice[1]/cac:InvoiceLine[1]/cac:DocumentReference[1]"},
		"content not read for its kind": {`<cac:AdditionalDocumentReference><cbc:ID>X</cbc:ID><cbc:DocumentTypeCode>130</cbc:DocumentTypeCode>` +
			`<cbc:DocumentDescription>d</cbc:DocumentDescription></cac:AdditionalDocumentReference>`,
			"/Invoice[1]/cac:AdditionalDocumentReference[1]/cbc:DocumentDescription[1]"},
		"vat with spaces": {`<cac:AllowanceCharge><cbc:ChargeIndicator>false</cbc:ChargeIndicator><cbc:Amount currencyID="EUR">1</cbc:Amount>` +
			`<cac:TaxCategory><cbc:ID>S</cbc:ID><cac:TaxScheme><cbc:ID> VAT</cbc:ID></cac:TaxScheme></cac:TaxCategory></cac:AllowanceCharge>`,
			"/Invoice[1]/cac:AllowanceCharge[1]/cac:TaxCategory[1]"},
		// cac:TaxScheme is required by UBL, so it is not reported although no value of it is read.
		"required by UBL": {`<cac:InvoiceLine><cac:Item><cac:ClassifiedTaxCategory><cbc:ID>S</cbc:ID>` +
			`<cac:TaxScheme><cbc:ID>VAT</cbc:ID></cac:TaxScheme></cac:ClassifiedTaxCategory></cac:Item></cac:InvoiceLine>`, ""},
	} {
		out, err := transform(checks, doc(tc.body))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if tc.location == "" {
			if strings.Contains(out, "UBL-MAP-0") {
				t.Errorf("%s: unexpected report\n%s", name, out)
			}
			continue
		}
		if !strings.Contains(out, `location="`+tc.location+`"`) || !strings.Contains(out, `role="fatal"`) {
			t.Errorf("%s: want a fatal report at %s\n%s", name, tc.location, out)
		}
	}
}

// cenExceptions lists, per test case, the fatal rules of the CEN validation
// artefacts that our schema deliberately does not share.
var cenExceptions = map[string][]string{
	// The EN allows EL as prefix for Greece. The CEN artefacts do not.
	"BT-31/valid-vat-id-greece-el.xml":                    {"BR-CO-09"},
	"BT-48/valid-buyer-vat-prefix-valid.xml":              {"BR-CO-09"},
	"BT-63/valid-tax-representative-vat-prefix-valid.xml": {"BR-CO-09"},
	// Our code lists depend on the issue date, the CEN artefacts use the
	// current lists only. BGN was valid before 2026-05-15.
	"BT-5/valid-bgn-before-removal.xml": {"BR-CL-03", "BR-CL-04"},
}

var cenFatal = regexp.MustCompile(`(?s)<svrl:failed-assert[^>]*flag="fatal"[^>]*>.*?<svrl:text>\[([A-Z][A-Za-z0-9-]+)\]`)

// TestMappingCEN maps every valid test case to UBL and validates it with the
// CEN validation artefacts (EN16931-UBL-validation.xslt), set with
// EN16931_CEN_XSLT. No fatal rule may fail, apart from the documented
// exceptions.
func TestMappingCEN(t *testing.T) {
	path := os.Getenv("EN16931_CEN_XSLT")
	if path == "" {
		t.Skip("EN16931_CEN_XSLT not set")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cen, diags := engine.Compile(engine.Request{Stylesheet: string(b), BaseDir: filepath.Dir(path)})
	if cen == nil {
		t.Fatal(diags)
	}
	toUBL := compileSheet(t, "ubl", "billing-to-ubl.xsl")
	files, _ := filepath.Glob(filepath.Join("cases", "*", "valid-*.xml"))
	sort.Strings(files)
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		ubl, err := transform(toUBL, string(src))
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		report, err := transform(cen, ubl)
		if err != nil {
			t.Errorf("%s: CEN validation: %v", f, err)
			continue
		}
		key := filepath.ToSlash(strings.TrimPrefix(f, "cases"+string(filepath.Separator)))
		for _, m := range cenFatal.FindAllStringSubmatch(report, -1) {
			if !contains(cenExceptions[key], m[1]) {
				t.Errorf("%s: CEN rule %s fails", f, m[1])
			}
		}
	}
}
