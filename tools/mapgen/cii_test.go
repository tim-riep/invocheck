package main

import (
	"fmt"
	"strings"
	"testing"
)

const ciiHeader = `<mapping xmlns="urn:riep-tech:syntax-mapping"
    xmlns:en="https://xsd.riep-tech.de/electronic-invoicing/europe"
    syntax="cii" title="CII">
  <namespace prefix="qdt" uri="urn:un:unece:uncefact:data:standard:QualifiedDataType:100"/>
  <namespace prefix="ram" uri="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100"/>
  <namespace prefix="udt" uri="urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100"/>
  <root name="rsm:CrossIndustryInvoice" prefix="rsm" uri="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"
        schema="CrossIndustryInvoice_100pD16B.xsd"/>
  <conversion name="date102" write="translate(., '-', '')" read="concat(substring(., 1, 4), '-', substring(., 5, 2), '-', substring(., 7, 2))"/>
`

// ciiRun generates all directions for a CII mapping with the given terms.
func ciiRun(t *testing.T, terms, extra string) (map[string]string, error) {
	t.Helper()
	f := writeFile(t, ciiHeader+`  <document ours="en:BillingDocument">`+terms+`</document>`+extra+`
</mapping>`)
	input, err := buildInput(f, schemaDir(), syntaxDir(t, "MAPGEN_CII"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{"input": input}
	for _, dir := range []string{"to-syntax", "from-syntax", "checks", "export-checks"} {
		text, err := generate(input, dir)
		if err != nil {
			return nil, err
		}
		out[dir] = text
	}
	return out, nil
}

func wantAll(t *testing.T, out map[string]string, want map[string][]string) {
	t.Helper()
	for dir, ws := range want {
		for _, w := range ws {
			if !strings.Contains(out[dir], w) {
				t.Errorf("%s lacks %s\n%s", dir, w, out[dir])
			}
		}
	}
}

// TestCatalogByType checks that the catalog tells apart elements of the same
// name in different types: ram:ID is required once in the exchanged
// document, but optional and repeatable in a trade party.
func TestCatalogByType(t *testing.T) {
	out, err := ciiRun(t, "", "")
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, map[string][]string{"input": {
		`<root name="CrossIndustryInvoice" type="rsm:CrossIndustryInvoiceType"/>`,
		`<type name="ram:ExchangedDocumentType"><child name="ram:ID" type="udt:IDType" min="1" max="1"/>`,
		`<type name="ram:TradePartyType"><child name="ram:ID" type="udt:IDType" min="0" max="unbounded"/>`,
	}})
}

// TestSingleRoot checks a syntax with one root: no choice of the root, and
// the prefixed name of the root in the output.
func TestSingleRoot(t *testing.T) {
	out, err := ciiRun(t, `<group cii="rsm:ExchangedDocument"><term id="BT-1" ours="en:DocumentNumber" cii="ram:ID"/></group>`, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out["to-syntax"], "<xsl:choose>") {
		t.Errorf("to-syntax chooses a root\n%s", out["to-syntax"])
	}
	wantAll(t, out, map[string][]string{
		"to-syntax":   {`<xsl:element name="rsm:CrossIndustryInvoice"`, `<rsm:ExchangedDocument>`},
		"from-syntax": {`<xsl:template match="/rsm:CrossIndustryInvoice">`, `select="(rsm:ExchangedDocument/ram:ID)[1]"`},
		"checks":      {`id="CII-MAP-0"`},
	})
}

// TestConversion checks that a conversion is applied in both directions.
func TestConversion(t *testing.T) {
	out, err := ciiRun(t, `<group cii="rsm:ExchangedDocument">
      <term id="BT-2" ours="en:IssueDate" cii="ram:IssueDateTime/udt:DateTimeString[@format = '102']" convert="date102"/></group>`, "")
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, map[string][]string{
		"to-syntax":   {`<xsl:attribute name="format" select="'102'"/>`, `<xsl:value-of select="translate(., '-', '')"/>`},
		"from-syntax": {`<xsl:value-of select="concat(substring(., 1, 4), '-', substring(., 5, 2), '-', substring(., 7, 2))"/>`},
	})
	if _, err := ciiRun(t, `<group cii="rsm:ExchangedDocument"><term id="BT-2" ours="en:IssueDate" cii="ram:IssueDateTime/udt:DateTimeString" convert="x"/></group>`, ""); err == nil ||
		!strings.Contains(err.Error(), "Conversion x is not defined") {
		t.Errorf("want error for an unknown conversion, got %v", err)
	}
}

// TestOursPredicateAndAttribute checks an identifier that is split by its
// scheme, and an attribute of ours that is an element of its own in CII.
func TestOursPredicateAndAttribute(t *testing.T) {
	out, err := ciiRun(t, `<group cii="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement">
      <group id="BG-4" ours="en:Seller" cii="ram:SellerTradeParty">
        <term id="BT-29" ours="en:Identifier[not(@schemeID)]" cii="ram:ID"/>
        <term id="BT-29" ours="en:Identifier[@schemeID]" cii="ram:GlobalID"/>
      </group>
      <term id="BT-18" ours="en:BilledObjectIdentifier" cii="ram:AdditionalReferencedDocument[ram:TypeCode = '130']/ram:IssuerAssignedID"/>
      <term id="BT-18" ours="en:BilledObjectIdentifier/@schemeID" cii="ram:AdditionalReferencedDocument[ram:TypeCode = '130']/ram:ReferenceTypeCode"/>
    </group>`, "")
	if err != nil {
		t.Fatal(err)
	}
	to, from := out["to-syntax"], out["from-syntax"]
	wantAll(t, out, map[string][]string{
		"to-syntax": {`<xsl:for-each select="en:Seller/en:Identifier[not(@schemeID)]">`, `<xsl:for-each select="en:Seller/en:Identifier[@schemeID]">`,
			`<xsl:for-each select="en:BilledObjectIdentifier/@schemeID">`},
		"from-syntax": {`<xsl:for-each select="../ram:ReferenceTypeCode">`, `<xsl:attribute name="schemeID" select="."/>`},
	})
	// ram:ID is written before ram:GlobalID, as the schema wants.
	if strings.Index(to, "<ram:ID>") > strings.Index(to, "<ram:GlobalID>") {
		t.Errorf("ram:ID must come before ram:GlobalID\n%s", to)
	}
	// The scheme of the object identifier is not copied onto ram:IssuerAssignedID.
	if i := strings.Index(to, "<ram:IssuerAssignedID>"); i < 0 || strings.Contains(to[i:i+150], "@schemeID") {
		t.Errorf("the scheme must not be copied onto ram:IssuerAssignedID\n%s", to)
	}
	if strings.Count(from, "<Identifier>") != 2 {
		t.Errorf("from-syntax must read ram:ID and ram:GlobalID into Identifier\n%s", from)
	}
}

// TestAlwaysAndRepeatedValue checks a container that is written even when it
// stays empty, and two terms that fill the same repeatable element.
func TestAlwaysAndRepeatedValue(t *testing.T) {
	out, err := ciiRun(t, `
    <group cii="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeDelivery" always="true">
      <term id="BT-16" ours="en:DespatchAdviceReference" cii="ram:DespatchAdviceReferencedDocument/ram:IssuerAssignedID"/>
    </group>
    <group cii="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement">
      <group id="BG-22" ours="en:DocumentTotals" cii="ram:SpecifiedTradeSettlementHeaderMonetarySummation">
        <term id="BT-110" ours="en:VATTotal" currency="/*/en:DocumentCurrencyCode" cii="ram:TaxTotalAmount"/>
        <term id="BT-111" ours="en:VATTotalInAccountingCurrency" currency="/*/en:TaxCurrencyCode" cii="ram:TaxTotalAmount"/>
      </group>
    </group>`, "")
	if err != nil {
		t.Fatal(err)
	}
	to := out["to-syntax"]
	i := strings.Index(to, "<ram:ApplicableHeaderTradeDelivery>")
	if i < 0 || strings.Contains(to[i-80:i], "<xsl:if") {
		t.Errorf("the delivery must be written without condition\n%s", to)
	}
	wantAll(t, out, map[string][]string{"to-syntax": {
		`<xsl:attribute name="currencyID" select="/*/en:DocumentCurrencyCode"/>`,
		`<xsl:attribute name="currencyID" select="/*/en:TaxCurrencyCode"/>`,
	}})
	if n := strings.Count(to, "<ram:TaxTotalAmount>"); n != 2 {
		t.Errorf("want two ram:TaxTotalAmount, found %d\n%s", n, to)
	}
}

// TestExportConflicts checks that a place where our format allows more
// occurrences than CII becomes a check before the mapping, and that export
// checks of the mapping are added.
func TestExportConflicts(t *testing.T) {
	out, err := ciiRun(t, `<group cii="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement">
      <group id="BG-3" ours="en:PrecedingDocument" cii="ram:InvoiceReferencedDocument">
        <term id="BT-25" ours="en:Reference" cii="ram:IssuerAssignedID"/>
      </group>
      <group id="BG-23" ours="en:VATBreakdown" cii="ram:ApplicableTradeTax">
        <term id="BT-116" ours="en:TaxableAmount" cii="ram:BasisAmount"/>
      </group>
    </group>`, `
  <export-check id="CII-EXP-1" test="en:DocumentNumber"><message xml:lang="en">No number.</message></export-check>`)
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, map[string][]string{"export-checks": {
		`<xsl:for-each select="/en:BillingDocument/en:PrecedingDocument[position() gt 1]">`,
		`id="CII-EXP-0"`,
		`<xsl:if test="not(en:DocumentNumber)">`, `id="CII-EXP-1"`,
	}})
	// The VAT breakdown may repeat in CII as well.
	if strings.Contains(out["export-checks"], "en:VATBreakdown") {
		t.Errorf("no conflict for the VAT breakdown\n%s", out["export-checks"])
	}
}

// TestReadAll checks that read="all" reads every occurrence of an element
// the schema of the syntax allows once, as BG-3 in CII, while the export
// still reports the second preceding invoice.
func TestReadAll(t *testing.T) {
	group := `<group cii="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement">
      <group id="BG-3" ours="en:PrecedingDocument" cii="ram:InvoiceReferencedDocument"%s>
        <term id="BT-25" ours="en:Reference" cii="ram:IssuerAssignedID"/>
      </group>
    </group>`
	first := `<xsl:for-each select="(rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument)[1]">`
	every := `<xsl:for-each select="rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument">`
	for _, c := range []struct{ attr, want, not string }{{"", first, every}, {` read="all"`, every, first}} {
		out, err := ciiRun(t, fmt.Sprintf(group, c.attr), "")
		if err != nil {
			t.Fatal(err)
		}
		from := out["from-syntax"]
		if !strings.Contains(from, c.want) || strings.Contains(from, c.not) {
			t.Errorf("%q: want %s\n%s", c.attr, c.want, from)
		}
		if !strings.Contains(out["export-checks"], `id="CII-EXP-0"`) {
			t.Errorf("%q: no CII-EXP-0 for the second preceding invoice\n%s", c.attr, out["export-checks"])
		}
	}
}
