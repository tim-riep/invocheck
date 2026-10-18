package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tests need the schemas of the syntaxes, which are not part of the
// repository. Set MAPGEN_UBL to the directory of the UBL 2.1 schemas that
// contains maindoc and common, for example xsdrt of the official OASIS
// UBL-2.1.zip, and MAPGEN_CII to the directory of
// CrossIndustryInvoice_100pD16B.xsd.

// schemaDir is the BillingDocument schema, en16931-xsd/schema in the
// repository.
// MAPGEN_SCHEMA overrides it.
func schemaDir() string {
	if d := os.Getenv("MAPGEN_SCHEMA"); d != "" {
		return d
	}
	return filepath.Join("..", "..", "en16931-xsd", "schema")
}

func syntaxDir(t *testing.T, env string) string {
	d := os.Getenv(env)
	if d == "" {
		t.Skip(env + " not set")
	}
	return d
}

func ublDir(t *testing.T) string { return syntaxDir(t, "MAPGEN_UBL") }

const ublHeader = `<mapping xmlns="urn:riep-tech:syntax-mapping"
    xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe"
    xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"
    xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
    syntax="ubl" title="UBL">
  <namespace prefix="cac" uri="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"/>
  <namespace prefix="cbc" uri="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"/>
  <root name="Invoice" prefix="inv" uri="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" schema="maindoc/UBL-Invoice-2.1.xsd"/>
  <root name="CreditNote" prefix="cn" uri="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2" schema="maindoc/UBL-CreditNote-2.1.xsd"
        paths="credit-note" when="en:DocumentTypeCode = '381'"/>
`

func writeFile(t *testing.T, text string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "mapping.xml")
	if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func writeMapping(t *testing.T, terms string) string {
	t.Helper()
	return writeFile(t, ublHeader+`  <document ours="en:BillingDocument">`+terms+`</document>
</mapping>`)
}

// directions maps the keys of the tests to the directions of the generator.
var directions = map[string]string{"to-ubl": "to-syntax", "from-ubl": "from-syntax"}

func run(t *testing.T, terms string) (map[string]string, error) {
	t.Helper()
	input, err := buildInput(writeMapping(t, terms), schemaDir(), ublDir(t))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, dir := range []string{"to-ubl", "from-ubl"} {
		text, err := generate(input, directions[dir])
		if err != nil {
			return nil, err
		}
		out[dir] = text
	}
	return out, nil
}

func TestSchemaOrder(t *testing.T) {
	// Listed against schema order on both sides: the output must follow the schemas.
	out, err := run(t, `
    <term id="BT-2" ours="en:IssueDate" ubl="cbc:IssueDate"/>
    <term id="BT-1" ours="en:DocumentNumber" ubl="cbc:ID"/>`)
	if err != nil {
		t.Fatal(err)
	}
	for dir, first := range map[string][2]string{
		"to-ubl":   {"<cbc:ID>", "<cbc:IssueDate>"},
		"from-ubl": {"<DocumentNumber>", "<IssueDate>"},
	} {
		text := out[dir]
		a, b := strings.Index(text, first[0]), strings.Index(text, first[1])
		if a < 0 || b < 0 || a > b {
			t.Errorf("%s: %s must come before %s\n%s", dir, first[0], first[1], text)
		}
	}
}

func TestMergedContainer(t *testing.T) {
	// Two values below one UBL container produce a single container.
	out, err := run(t, `
    <term id="X-1" ours="en:BuyerReference" ubl="cac:OrderReference/cbc:ID"/>
    <term id="X-2" ours="en:PurchaseOrderReference" ubl="cac:OrderReference/cbc:SalesOrderID"/>`)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out["to-ubl"], "<cac:OrderReference>"); n != 2 { // once per root
		t.Errorf("want one OrderReference per root, found %d\n%s", n, out["to-ubl"])
	}
}

func TestErrors(t *testing.T) {
	for name, tc := range map[string]struct{ terms, want string }{
		"not in UBL schema": {`<term id="X" ours="en:DocumentNumber" ubl="cbc:Nonsense"/>`, "cbc:Nonsense is not a child of"},
		"not in our schema": {`<term id="X" ours="en:Nonsense" ubl="cbc:ID"/>`, "en:Nonsense is not a child of"},
		"same target":       {`<term id="A" ours="en:DocumentNumber" ubl="cbc:ID"/><term id="B" ours="en:BuyerReference" ubl="cbc:ID"/>`, "A, B all map to cbc:ID"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := run(t, tc.terms)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestCreditNotePath(t *testing.T) {
	out, err := run(t, `<term id="BT-3" ours="en:DocumentTypeCode" ubl="cbc:InvoiceTypeCode" ubl-credit-note="cbc:CreditNoteTypeCode"/>`)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<cbc:InvoiceTypeCode>", "<cbc:CreditNoteTypeCode>"} {
		if n := strings.Count(out["to-ubl"], want); n != 1 {
			t.Errorf("to-ubl: want %s once, found %d", want, n)
		}
	}
	if !strings.Contains(out["from-ubl"], "self::inv:Invoice/cbc:InvoiceTypeCode | self::cn:CreditNote/cbc:CreditNoteTypeCode") {
		t.Errorf("from-ubl does not select by root:\n%s", out["from-ubl"])
	}
}

func TestPredicate(t *testing.T) {
	out, err := run(t, `<term id="BT-11" ours="en:ProjectReference"
	    ubl="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '50']/cbc:ID"/>`)
	if err != nil {
		t.Fatal(err)
	}
	// The fixed code is written after cbc:ID, as the schema requires.
	text := out["to-ubl"]
	if a, b := strings.Index(text, "<cbc:ID>"), strings.Index(text, "<cbc:DocumentTypeCode>50</cbc:DocumentTypeCode>"); a < 0 || b < a {
		t.Errorf("to-ubl: fixed DocumentTypeCode missing or out of order\n%s", text)
	}
	if !strings.Contains(out["from-ubl"], "cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '50']/cbc:ID") {
		t.Errorf("from-ubl does not select by the predicate\n%s", out["from-ubl"])
	}
}

func TestBadPredicate(t *testing.T) {
	_, err := run(t, `<term id="X" ours="en:ProjectReference" ubl="cac:AdditionalDocumentReference[1]/cbc:ID"/>`)
	if err == nil || !strings.Contains(err.Error(), "is not supported") {
		t.Errorf("want unsupported predicate error, got %v", err)
	}
}

func TestUBLCardinality(t *testing.T) {
	// cbc:ID occurs once in UBL: only the first is taken. cac:ProjectReference
	// may repeat: every occurrence is taken, whatever our schema allows.
	out, err := run(t, `
    <term id="BT-1" ours="en:DocumentNumber" ubl="cbc:ID"/>
    <term id="BT-11" ours="en:ProjectReference" ubl="cac:ProjectReference/cbc:ID"
          ubl-credit-note="cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '50']/cbc:ID"/>`)
	if err != nil {
		t.Fatal(err)
	}
	text := out["from-ubl"]
	for _, want := range []string{
		`select="(cbc:ID)[1]"`,
		`select="(self::inv:Invoice/cac:ProjectReference/cbc:ID | self::cn:CreditNote/cac:AdditionalDocumentReference[cbc:DocumentTypeCode = '50']/cbc:ID)"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("from-ubl lacks %s\n%s", want, text)
		}
	}
}

func TestHandler(t *testing.T) {
	out, err := run(t, `<term id="BG-1" ours="en:Note" ubl="cbc:Note" handler="note"/>`)
	if err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string][]string{
		"to-ubl":   {`<xsl:include href="handlers.xsl"/>`, `<xsl:for-each select="en:Note">`, `<xsl:call-template name="to-ubl-note">`},
		"from-ubl": {`<xsl:include href="handlers.xsl"/>`, `<xsl:for-each select="cbc:Note">`, `<xsl:call-template name="from-ubl-note"/>`},
	} {
		for _, w := range want {
			if !strings.Contains(out[dir], w) {
				t.Errorf("%s lacks %s\n%s", dir, w, out[dir])
			}
		}
	}
	// A handler with a longer path gets the containers written around it,
	// as the payment means of CII inside the settlement.
	out, err = run(t, `<term id="X" ours="en:Note" ubl="cac:OrderReference/cbc:ID" handler="x"/>`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out["to-ubl"], "<cac:OrderReference>") || !strings.Contains(out["to-ubl"], `<xsl:call-template name="to-ubl-x">`) {
		t.Errorf("to-ubl lacks the container or the call\n%s", out["to-ubl"])
	}
}

func TestGroups(t *testing.T) {
	out, err := run(t, `
    <group id="BG-2" ours="en:ProcessControl">
      <term id="BT-24" ours="en:SpecificationIdentifier" ubl="cbc:CustomizationID"/>
    </group>
    <group id="BG-3" ours="en:PrecedingDocument" ubl="cac:BillingReference/cac:InvoiceDocumentReference">
      <term id="BT-25" ours="en:Reference" ubl="cbc:ID"/>
    </group>`)
	if err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string][]string{
		// Our group without UBL element: its path is prefixed. A group with
		// both sides: one UBL element per occurrence.
		"to-ubl": {`<xsl:for-each select="en:ProcessControl/en:SpecificationIdentifier">`,
			`<xsl:for-each select="en:PrecedingDocument">`},
		// Our element is created when one of its values exists.
		"from-ubl": {`<xsl:if test="cbc:CustomizationID">`,
			`<xsl:for-each select="cac:BillingReference/cac:InvoiceDocumentReference">`},
	} {
		for _, w := range want {
			if !strings.Contains(out[dir], w) {
				t.Errorf("%s lacks %s\n%s", dir, w, out[dir])
			}
		}
	}
	if _, err := run(t, `<group id="BG-3" ours="en:PrecedingDocument"><term id="BT-25" ours="en:Reference" ubl="cbc:ID"/></group>`); err == nil ||
		!strings.Contains(err.Error(), "needs an element of the syntax per occurrence") {
		t.Errorf("want error for a repeating group without UBL element, got %v", err)
	}
}

func TestRepeatInsideSharedContainer(t *testing.T) {
	// en:Identifier repeats. cac:Party occurs once, cac:PartyIdentification
	// may repeat: the occurrences share one Party and get one
	// PartyIdentification each.
	out, err := run(t, `
    <group id="BG-4" ours="en:Seller" ubl="cac:AccountingSupplierParty">
      <term id="BT-27" ours="en:Name" ubl="cac:Party/cac:PartyLegalEntity/cbc:RegistrationName"/>
      <term id="BT-29" ours="en:Identifier" ubl="cac:Party/cac:PartyIdentification/cbc:ID"/>
      <term id="BT-32" ours="en:TaxRegistrationIdentifier"
            ubl="cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']/cbc:CompanyID"
            ubl-write="cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'FC']/cbc:CompanyID"/>
    </group>`)
	if err != nil {
		t.Fatal(err)
	}
	text := out["to-ubl"]
	if n := strings.Count(text, "<cac:Party>"); n != 2 { // once per root
		t.Errorf("want one cac:Party per root, found %d\n%s", n, text)
	}
	for _, want := range []string{`<xsl:for-each select="en:Seller/en:Identifier">`, `<cbc:ID>FC</cbc:ID>`} {
		if !strings.Contains(text, want) {
			t.Errorf("to-ubl lacks %s\n%s", want, text)
		}
	}
	if !strings.Contains(out["from-ubl"], `cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']/cbc:CompanyID`) {
		t.Errorf("from-ubl does not read with the != predicate\n%s", out["from-ubl"])
	}
	if _, err := run(t, `<group id="BG-4" ours="en:Seller" ubl="cac:AccountingSupplierParty">
      <term id="X" ours="en:TaxRegistrationIdentifier" ubl="cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID != 'VAT']/cbc:CompanyID"/>
    </group>`); err == nil || !strings.Contains(err.Error(), "Give the path to write in ubl-write") {
		t.Errorf("want error for != without ubl-write, got %v", err)
	}
}

func TestNestedGroupSharesContainer(t *testing.T) {
	// BG-5 lies in cac:Party like the terms of BG-4: one Party, not two.
	out, err := run(t, `
    <group id="BG-4" ours="en:Seller" ubl="cac:AccountingSupplierParty">
      <term id="BT-27" ours="en:Name" ubl="cac:Party/cac:PartyLegalEntity/cbc:RegistrationName"/>
      <group id="BG-5" ours="en:PostalAddress" ubl="cac:Party/cac:PostalAddress">
        <term id="BT-40" ours="en:CountryCode" ubl="cac:Country/cbc:IdentificationCode"/>
      </group>
    </group>`)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out["to-ubl"], "<cac:Party>"); n != 2 { // once per root
		t.Errorf("want one cac:Party per root, found %d\n%s", n, out["to-ubl"])
	}
	if !strings.Contains(out["from-ubl"], `<xsl:for-each select="(cac:Party/cac:PostalAddress)[1]">`) {
		t.Errorf("from-ubl does not read the nested group\n%s", out["from-ubl"])
	}
}

func TestWriteOnlyPredicate(t *testing.T) {
	// Written with the VAT scheme, read without requiring it.
	out, err := run(t, `
    <group id="BG-7" ours="en:Buyer" ubl="cac:AccountingCustomerParty">
      <term id="BT-48" ours="en:VATIdentifier" ubl="cac:Party/cac:PartyTaxScheme/cbc:CompanyID"
            ubl-write="cac:Party/cac:PartyTaxScheme[cac:TaxScheme/cbc:ID = 'VAT']/cbc:CompanyID"/>
    </group>`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out["to-ubl"], "<cbc:ID>VAT</cbc:ID>") {
		t.Errorf("to-ubl does not write the scheme\n%s", out["to-ubl"])
	}
	if !strings.Contains(out["from-ubl"], `select="cac:Party/cac:PartyTaxScheme/cbc:CompanyID"`) {
		t.Errorf("from-ubl must read without the predicate\n%s", out["from-ubl"])
	}
	if _, err := run(t, `<group id="BG-7" ours="en:Buyer" ubl="cac:AccountingCustomerParty">
      <term id="X" ours="en:VATIdentifier" ubl="cac:Party/cac:PartyTaxScheme/cbc:CompanyID"
            ubl-write="cac:Party/cac:PartyLegalEntity/cbc:CompanyID"/></group>`); err == nil ||
		!strings.Contains(err.Error(), "must name the same elements") {
		t.Errorf("want error for a different write path, got %v", err)
	}
}

func TestWriteOnlyAndParentHandler(t *testing.T) {
	out, err := run(t, `
    <group id="BG-4" ours="en:Seller" ubl="cac:AccountingSupplierParty">
      <term id="BT-90" select="../en:PaymentInstructions/en:DirectDebit/en:CreditorIdentifier"
            ubl="cac:Party/cac:PartyIdentification/cbc:ID[@schemeID = 'SEPA']"/>
    </group>
    <group id="BG-16" ours="en:PaymentInstructions" ubl="cac:PaymentMeans" handler="payment-means" handler-context="parent">
      <term id="BT-81" ours="en:PaymentMeansCode" ubl="cbc:PaymentMeansCode"/>
    </group>`)
	if err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string][]string{
		"to-ubl": {
			`<xsl:attribute name="schemeID" select="'SEPA'"/>`,
			`<xsl:with-param name="root" select="'CreditNote'"/>`,
		},
		"from-ubl": {
			`<xsl:if test="cac:PaymentMeans">`,
			`<xsl:call-template name="from-ubl-payment-means"/>`,
		},
	} {
		for _, w := range want {
			if !strings.Contains(out[dir], w) {
				t.Errorf("%s lacks %s\n%s", dir, w, out[dir])
			}
		}
	}
	// The write-only term is not read.
	if strings.Contains(out["from-ubl"], "SEPA") {
		t.Errorf("from-ubl reads the write-only term\n%s", out["from-ubl"])
	}
}

func TestChecks(t *testing.T) {
	input, err := buildInput(writeMapping(t, ""), schemaDir(), ublDir(t))
	if err != nil {
		t.Fatal(err)
	}
	input = strings.Replace(input, "</document>", `</document>
  <check id="X-1" test="cbc:ID"><message xml:lang="en">No ID.</message></check>`, 1)
	text, err := generate(input, "checks")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{`<xsl:if test="not(cbc:ID)">`, `id="X-1"`, `<svrl:text xml:lang="en">No ID.</svrl:text>`} {
		if !strings.Contains(text, w) {
			t.Errorf("checks lack %s\n%s", w, text)
		}
	}
}

func TestCurrencyID(t *testing.T) {
	out, err := run(t, `
    <group id="BG-20" ours="en:DocumentAllowance" ubl="cac:AllowanceCharge[cbc:ChargeIndicator = 'false']">
      <term id="BT-92" ours="en:Amount" ubl="cbc:Amount"/>
      <term id="BT-97" ours="en:Reason" ubl="cbc:AllowanceChargeReason"/>
    </group>`)
	if err != nil {
		t.Fatal(err)
	}
	// Only the amount gets a currency.
	if n := strings.Count(out["to-ubl"], `<xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>`); n != 2 { // once per root
		t.Errorf("want currencyID for the amount once per root, found %d\n%s", n, out["to-ubl"])
	}
}

func TestPartitionByCurrency(t *testing.T) {
	// Two tax totals need cbc:TaxAmount once each: two cac:TaxTotal.
	out, err := run(t, `
    <group id="BG-22" ours="en:DocumentTotals">
      <term id="BT-110" ours="en:VATTotal" ubl="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:DocumentCurrencyCode]/cbc:TaxAmount"
            ubl-write="cac:TaxTotal/cbc:TaxAmount"/>
      <term id="BT-111" ours="en:VATTotalInAccountingCurrency" currency="/*/en:TaxCurrencyCode"
            ubl="cac:TaxTotal[cbc:TaxAmount/@currencyID = /*/cbc:TaxCurrencyCode]/cbc:TaxAmount"
            ubl-write="cac:TaxTotal/cbc:TaxAmount"/>
    </group>`)
	if err != nil {
		t.Fatal(err)
	}
	text := out["to-ubl"]
	if n := strings.Count(text, "<cac:TaxTotal>"); n != 4 { // twice per root
		t.Errorf("want two cac:TaxTotal per root, found %d\n%s", n, text)
	}
	if !strings.Contains(text, `<xsl:attribute name="currencyID" select="/*/en:TaxCurrencyCode"/>`) {
		t.Errorf("BT-111 does not use the tax currency\n%s", text)
	}
}

func TestSharedUpToLastRepeatableStep(t *testing.T) {
	// cac:TaxTotal and cac:TaxSubtotal may both repeat. Every VATBreakdown
	// gets a cac:TaxSubtotal of its own, all within the cac:TaxTotal of BT-110.
	out, err := run(t, `
    <group id="BG-22" ours="en:DocumentTotals">
      <term id="BT-110" ours="en:VATTotal" ubl="cac:TaxTotal/cbc:TaxAmount"/>
    </group>
    <group id="BG-23" ours="en:VATBreakdown" ubl="cac:TaxTotal/cac:TaxSubtotal">
      <term id="BT-116" ours="en:TaxableAmount" ubl="cbc:TaxableAmount"/>
    </group>`)
	if err != nil {
		t.Fatal(err)
	}
	text := out["to-ubl"]
	if n := strings.Count(text, "<cac:TaxTotal>"); n != 2 { // once per root
		t.Errorf("want one cac:TaxTotal per root, found %d\n%s", n, text)
	}
	if !strings.Contains(text, `<xsl:for-each select="en:VATBreakdown">`) {
		t.Errorf("no TaxSubtotal per VATBreakdown\n%s", text)
	}
}

func TestAttributeOfOtherTerm(t *testing.T) {
	out, err := run(t, `
    <group id="BG-25" ours="en:Line" ubl="cac:InvoiceLine" ubl-credit-note="cac:CreditNoteLine">
      <term id="BT-129" ours="en:Quantity" ubl="cbc:InvoicedQuantity" ubl-credit-note="cbc:CreditedQuantity"/>
      <term id="BT-130" ours="en:UnitCode" ubl="cbc:InvoicedQuantity/@unitCode" ubl-credit-note="cbc:CreditedQuantity/@unitCode"/>
    </group>`)
	if err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string][]string{
		"to-ubl": {`<xsl:attribute name="unitCode" select="."/>`, `<cbc:CreditedQuantity>`, `<cbc:InvoicedQuantity>`},
		// Below the document, the CreditNote path is a union.
		"from-ubl": {`(cbc:InvoicedQuantity/@unitCode | cbc:CreditedQuantity/@unitCode)`,
			`(self::inv:Invoice/cac:InvoiceLine | self::cn:CreditNote/cac:CreditNoteLine)`},
	} {
		for _, w := range want {
			if !strings.Contains(out[dir], w) {
				t.Errorf("%s lacks %s\n%s", dir, w, out[dir])
			}
		}
	}
}
