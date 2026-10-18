package tests

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tim-riep/go-xslt/engine"
)

// mappable returns a test case as it can be written in the syntax: the
// occurrences that the export checks report are removed.
func mappable(t *testing.T, m sheets, f string) string {
	t.Helper()
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	report, err := transform(m.export, string(b))
	if err != nil {
		t.Fatalf("%s: export checks: %v", f, err)
	}
	if len(failedRules(report)) == 0 {
		return string(b)
	}
	return prune(t, string(b), report)
}

func validCases(t *testing.T) []string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join("cases", "*", "valid-*.xml"))
	if len(files) == 0 {
		t.Fatal("no valid test cases found")
	}
	sort.Strings(files)
	return files
}

// TestMappingCIISchema validates the CII documents written for the valid
// test cases against CrossIndustryInvoice_100pD16B.xsd, in the directory
// set with EN16931_CII_SCHEMA_DIR.
func TestMappingCIISchema(t *testing.T) {
	dir := os.Getenv("EN16931_CII_SCHEMA_DIR")
	if dir == "" {
		t.Skip("EN16931_CII_SCHEMA_DIR not set")
	}
	b, err := os.ReadFile(filepath.Join(dir, "CrossIndustryInvoice_100pD16B.xsd"))
	if err != nil {
		t.Fatal(err)
	}
	m := compileMapping(t, "cii")
	for _, f := range validCases(t) {
		cii, err := transform(m.to, mappable(t, m, f))
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		res := engine.Validate(engine.ValidateRequest{
			Schemas:  []string{string(b)},
			Instance: cii,
			Version:  engine.XSD10,
			BaseDir:  dir,
		})
		if !res.Valid {
			t.Errorf("%s: CII output is not schema valid: %v", f, res.Diagnostics)
		}
	}
}

// ciiCENExceptions lists, per test case, the fatal rules of the CEN CII
// artefacts that fail although the CEN UBL artefacts accept the same
// content.
var ciiCENExceptions = map[string][]string{
	// The CII artefacts check the IGIC rules (category L) under the
	// identifiers BR-IP and require a rate greater than zero. The EN and the
	// UBL artefacts allow zero (BR-IG-05).
	"BR-IG-5/valid-line-rate-zero.xml":      {"BR-IP-05"},
	"BR-IG-6/valid-allowance-rate-zero.xml": {"BR-IP-05", "BR-IP-06"},
	"BR-IG-7/valid-charge-rate-zero.xml":    {"BR-IP-05", "BR-IP-07"},
	// The CII artefacts also require a line, allowance or charge with
	// category E for a VAT breakdown with E. The EN rule and the UBL
	// artefacts only require the breakdown for such a line.
	"BT-118/valid-breakdown-category-valid.xml": {"BR-E-01"},
	"BR-E-1/valid-breakdown-without-line.xml":   {"BR-E-01"},
}

// TestMappingCENCII maps every valid test case to CII and validates it with
// the CEN validation artefacts (EN16931-CII-validation.xslt), set with
// EN16931_CEN_CII_XSLT. No fatal rule may fail, apart from the documented
// exceptions.
func TestMappingCENCII(t *testing.T) {
	path := os.Getenv("EN16931_CEN_CII_XSLT")
	if path == "" {
		t.Skip("EN16931_CEN_CII_XSLT not set")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cen, diags := engine.Compile(engine.Request{Stylesheet: string(b), BaseDir: filepath.Dir(path)})
	if cen == nil {
		t.Fatal(diags)
	}
	m := compileMapping(t, "cii")
	for _, f := range validCases(t) {
		cii, err := transform(m.to, mappable(t, m, f))
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		report, err := transform(cen, cii)
		if err != nil {
			t.Errorf("%s: CEN validation: %v", f, err)
			continue
		}
		key := filepath.ToSlash(strings.TrimPrefix(f, "cases"+string(filepath.Separator)))
		for _, r := range cenFatalRules(report) {
			if !contains(cenExceptions[key], r) && !contains(ciiCENExceptions[key], r) {
				t.Errorf("%s: CEN rule %s fails", f, r)
			}
		}
	}
}

// cenFatalRules lists the fatal rules of a report of the CEN artefacts.
func cenFatalRules(report string) []string {
	var out []string
	for _, m := range cenFatal.FindAllStringSubmatch(report, -1) {
		if !contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

const ciiNS = `xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100"
    xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100"
    xmlns:udt="urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100"
    xmlns:qdt="urn:un:unece:uncefact:data:standard:QualifiedDataType:100"`

func ciiDoc(transaction string) string {
	return `<rsm:CrossIndustryInvoice ` + ciiNS + `>
  <rsm:ExchangedDocument><ram:ID>1</ram:ID><ram:IssueDateTime><udt:DateTimeString format="102">20261017</udt:DateTimeString></ram:IssueDateTime></rsm:ExchangedDocument>
  <rsm:SupplyChainTradeTransaction>` + transaction + `</rsm:SupplyChainTradeTransaction>
</rsm:CrossIndustryInvoice>`
}

func settlement(body string) string {
	return `<ram:ApplicableHeaderTradeAgreement/><ram:ApplicableHeaderTradeDelivery/><ram:ApplicableHeaderTradeSettlement>` +
		`<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>` + body + `</ram:ApplicableHeaderTradeSettlement>`
}

func line(agreement string) string {
	return `<ram:IncludedSupplyChainTradeLineItem><ram:AssociatedDocumentLineDocument><ram:LineID>1</ram:LineID></ram:AssociatedDocumentLineDocument>` +
		`<ram:SpecifiedLineTradeAgreement>` + agreement + `</ram:SpecifiedLineTradeAgreement>` +
		`<ram:SpecifiedLineTradeSettlement/></ram:IncludedSupplyChainTradeLineItem>`
}

func tax(extra string) string {
	return `<ram:ApplicableTradeTax><ram:CalculatedAmount>19.00</ram:CalculatedAmount><ram:TypeCode>VAT</ram:TypeCode>` +
		`<ram:BasisAmount>100.00</ram:BasisAmount><ram:CategoryCode>S</ram:CategoryCode>` + extra +
		`<ram:RateApplicablePercent>19</ram:RateApplicablePercent></ram:ApplicableTradeTax>`
}

// TestCIIChecks checks the conditions the mapping relies on, reported as
// SVRL by cii-checks.xsl. Each document must fail exactly the given rules.
func TestCIIChecks(t *testing.T) {
	checks := compileSheet(t, "cii", "cii-checks.xsl")
	means := func(code, info string) string {
		m := `<ram:SpecifiedTradeSettlementPaymentMeans><ram:TypeCode>` + code + `</ram:TypeCode>`
		if info != "" {
			m += `<ram:Information>` + info + `</ram:Information>`
		}
		return m + `</ram:SpecifiedTradeSettlementPaymentMeans>`
	}
	price := func(gross, net string) string {
		return `<ram:GrossPriceProductTradePrice><ram:ChargeAmount>10</ram:ChargeAmount>` + gross + `</ram:GrossPriceProductTradePrice>` +
			`<ram:NetPriceProductTradePrice><ram:ChargeAmount>9</ram:ChargeAmount>` + net + `</ram:NetPriceProductTradePrice>`
	}
	qty := func(v, unit string) string {
		return `<ram:BasisQuantity unitCode="` + unit + `">` + v + `</ram:BasisQuantity>`
	}
	totals := func(amounts string) string {
		return `<ram:SpecifiedTradeSettlementHeaderMonetarySummation>` + amounts + `</ram:SpecifiedTradeSettlementHeaderMonetarySummation>`
	}
	taxPoint := func(date string) string {
		return `<ram:TaxPointDate><udt:DateString format="102">` + date + `</udt:DateString></ram:TaxPointDate>`
	}
	allowance := func(indicator string) string {
		return `<ram:SpecifiedTradeAllowanceCharge><ram:ChargeIndicator>` + indicator + `</ram:ChargeIndicator>` +
			`<ram:ActualAmount>1.00</ram:ActualAmount><ram:CategoryTradeTax><ram:TypeCode>VAT</ram:TypeCode><ram:CategoryCode>S</ram:CategoryCode></ram:CategoryTradeTax></ram:SpecifiedTradeAllowanceCharge>`
	}
	for name, tc := range map[string]struct {
		doc   string
		rules []string
	}{
		"plain":                {ciiDoc(settlement("")), nil},
		"same base quantity":   {ciiDoc(line(price(qty("1", "C62"), qty("1.0", "C62"))) + settlement("")), nil},
		"other base quantity":  {ciiDoc(line(price(qty("2", "C62"), qty("1", "C62"))) + settlement("")), []string{"CII-MAP-1"}},
		"other base unit":      {ciiDoc(line(price(qty("1", "H87"), qty("1", "C62"))) + settlement("")), []string{"CII-MAP-1"}},
		"gross quantity only":  {ciiDoc(line(price(qty("1", "C62"), "")) + settlement("")), []string{"CII-MAP-1"}},
		"same means":           {ciiDoc(settlement(means("58", "SEPA") + means("58", "SEPA"))), nil},
		"other code":           {ciiDoc(settlement(means("58", "") + means("30", ""))), []string{"CII-MAP-2"}},
		"other text":           {ciiDoc(settlement(means("58", "SEPA") + means("58", "Transfer"))), []string{"CII-MAP-3"}},
		"one tax point date":   {ciiDoc(settlement(tax(taxPoint("20261001")) + tax(""))), nil},
		"two tax point dates":  {ciiDoc(settlement(tax(taxPoint("20261001")) + tax(taxPoint("20261002")))), []string{"CII-MAP-4"}},
		"same due date codes":  {ciiDoc(settlement(tax(`<ram:DueDateTypeCode>5</ram:DueDateTypeCode>`) + tax(`<ram:DueDateTypeCode>5</ram:DueDateTypeCode>`))), nil},
		"other due date codes": {ciiDoc(settlement(tax(`<ram:DueDateTypeCode>5</ram:DueDateTypeCode>`) + tax(`<ram:DueDateTypeCode>29</ram:DueDateTypeCode>`))), []string{"CII-MAP-5"}},
		"vat totals": {ciiDoc(settlement(`<ram:TaxCurrencyCode>SEK</ram:TaxCurrencyCode>` +
			totals(`<ram:TaxTotalAmount currencyID="EUR">19.00</ram:TaxTotalAmount><ram:TaxTotalAmount currencyID="SEK">210.00</ram:TaxTotalAmount>`))), nil},
		"vat total in third currency": {ciiDoc(settlement(totals(`<ram:TaxTotalAmount currencyID="USD">19.00</ram:TaxTotalAmount>`))), []string{"CII-MAP-0", "CII-MAP-6"}},
		"vat total without currency":  {ciiDoc(settlement(totals(`<ram:TaxTotalAmount>19.00</ram:TaxTotalAmount>`))), []string{"CII-MAP-0", "CII-MAP-6"}},
		"date in other format": {strings.Replace(ciiDoc(settlement("")), `format="102">20261017`, `format="203">202610171200`, 1),
			[]string{"CII-MAP-0", "CII-MAP-7"}},
		"indicator false":       {ciiDoc(settlement(allowance(`<udt:Indicator> false </udt:Indicator>`))), nil},
		"indicator as string":   {ciiDoc(settlement(allowance(`<udt:IndicatorString>false</udt:IndicatorString>`))), []string{"CII-MAP-0", "CII-MAP-8"}},
		"tax other than vat":    {ciiDoc(settlement(strings.Replace(tax(""), ">VAT<", ">GST<", 1))), []string{"CII-MAP-0", "CII-MAP-9"}},
		"vat with spaces":       {ciiDoc(settlement(strings.Replace(tax(""), ">VAT<", "> VAT <", 1))), []string{"CII-MAP-0", "CII-MAP-9"}},
		"tax without type":      {ciiDoc(settlement(strings.Replace(tax(""), "<ram:TypeCode>VAT</ram:TypeCode>", "", 1))), []string{"CII-MAP-0", "CII-MAP-9"}},
		"allowance tax not vat": {ciiDoc(settlement(strings.Replace(allowance(`<udt:Indicator>false</udt:Indicator>`), ">VAT<", ">GST<", 1))), []string{"CII-MAP-0", "CII-MAP-9"}},
		"unmapped element":      {ciiDoc(settlement(`<ram:PaymentCurrencyCode>EUR</ram:PaymentCurrencyCode>`)), []string{"CII-MAP-0"}},
		"currency on amount":    {ciiDoc(settlement(totals(`<ram:LineTotalAmount currencyID="EUR">1.00</ram:LineTotalAmount>`))), []string{"CII-MAP-0"}},
		// A predicate that selects no entry would lose the element.
		"reference of no kind read": {ciiDoc(strings.Replace(settlement(""), "<ram:ApplicableHeaderTradeAgreement/>",
			`<ram:ApplicableHeaderTradeAgreement><ram:AdditionalReferencedDocument><ram:IssuerAssignedID>X</ram:IssuerAssignedID></ram:AdditionalReferencedDocument></ram:ApplicableHeaderTradeAgreement>`, 1)), []string{"CII-MAP-0"}},
		"content not read for its kind": {ciiDoc(strings.Replace(settlement(""), "<ram:ApplicableHeaderTradeAgreement/>",
			`<ram:ApplicableHeaderTradeAgreement><ram:AdditionalReferencedDocument><ram:IssuerAssignedID>X</ram:IssuerAssignedID><ram:TypeCode>130</ram:TypeCode><ram:Name>n</ram:Name></ram:AdditionalReferencedDocument></ram:ApplicableHeaderTradeAgreement>`, 1)), []string{"CII-MAP-0"}},
		"required by the schema": {ciiDoc(settlement(`<ram:ReceivableSpecifiedTradeAccountingAccount><ram:ID>4711</ram:ID></ram:ReceivableSpecifiedTradeAccountingAccount>`)), nil},
	} {
		out, err := transform(checks, tc.doc)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := failedRules(out); strings.Join(got, " ") != strings.Join(tc.rules, " ") {
			t.Errorf("%s: failed rules %v, want %v\n%s", name, got, tc.rules, out)
		}
	}
}

// TestExportChecks checks the reports of the checks before the mapping.
func TestExportChecks(t *testing.T) {
	doc := func(body string) string {
		return `<BillingDocument xmlns="https://xsd.riep-tech.de/electronic-invoicing/europe">` + body + `</BillingDocument>`
	}
	preceding := `<PrecedingDocument><Reference>A</Reference></PrecedingDocument>`
	priceLine := func(details string) string {
		return `<Line><PriceDetails>` + details + `</PriceDetails></Line>`
	}
	for _, tc := range []struct {
		syntax, name, doc string
		rules             []string
		location          string
	}{
		{"cii", "one preceding invoice", doc(preceding), nil, ""},
		{"cii", "two preceding invoices", doc(preceding + preceding), []string{"CII-EXP-0"}, "/BillingDocument[1]/PrecedingDocument[2]"},
		{"ubl", "two preceding invoices", doc(preceding + preceding), nil, ""},
		{"cii", "discount with gross price", doc(priceLine(`<NetPrice>9</NetPrice><PriceDiscount>1</PriceDiscount><GrossPrice>10</GrossPrice>`)), nil, ""},
		{"cii", "discount without gross price", doc(priceLine(`<NetPrice>9</NetPrice><PriceDiscount>1</PriceDiscount>`)), []string{"CII-EXP-1"}, ""},
		{"ubl", "discount without gross price", doc(priceLine(`<NetPrice>9</NetPrice><PriceDiscount>1</PriceDiscount>`)), nil, ""},
		{"ubl", "credit note with due date", doc(`<DocumentTypeCode>381</DocumentTypeCode><PaymentDueDate>2026-11-16</PaymentDueDate>`), []string{"UBL-EXP-1"}, ""},
		{"ubl", "invoice with due date", doc(`<DocumentTypeCode>380</DocumentTypeCode><PaymentDueDate>2026-11-16</PaymentDueDate>`), nil, ""},
	} {
		export := compileSheet(t, tc.syntax, "billing-to-"+tc.syntax+"-checks.xsl")
		out, err := transform(export, tc.doc)
		if err != nil {
			t.Fatalf("%s %s: %v", tc.syntax, tc.name, err)
		}
		if got := failedRules(out); strings.Join(got, " ") != strings.Join(tc.rules, " ") {
			t.Errorf("%s %s: failed rules %v, want %v\n%s", tc.syntax, tc.name, got, tc.rules, out)
		}
		if tc.location != "" && !strings.Contains(out, `location="`+tc.location+`"`) {
			t.Errorf("%s %s: want a report at %s\n%s", tc.syntax, tc.name, tc.location, out)
		}
	}
}

// TestMappingFromCII checks details of the way from CII: dates, the code of
// the tax point date, identifiers with and without scheme, and the parts of
// the payment instructions outside the payment means.
func TestMappingFromCII(t *testing.T) {
	from := compileSheet(t, "cii", "cii-to-billing.xsl")
	agreement := `<ram:ApplicableHeaderTradeAgreement><ram:SellerTradeParty>` +
		`<ram:ID>S-1</ram:ID><ram:GlobalID schemeID="0088">4000001000005</ram:GlobalID><ram:Name>Seller</ram:Name>` +
		`</ram:SellerTradeParty>` +
		`<ram:AdditionalReferencedDocument><ram:IssuerAssignedID>OBJ-1</ram:IssuerAssignedID><ram:TypeCode>130</ram:TypeCode><ram:ReferenceTypeCode>AAA</ram:ReferenceTypeCode></ram:AdditionalReferencedDocument>` +
		`</ram:ApplicableHeaderTradeAgreement>`
	body := `<ram:CreditorReferenceID>DE98ZZZ09999999999</ram:CreditorReferenceID><ram:PaymentReference>R-1</ram:PaymentReference>` +
		`<ram:InvoiceCurrencyCode>EUR</ram:InvoiceCurrencyCode>` +
		`<ram:SpecifiedTradeSettlementPaymentMeans><ram:TypeCode>59</ram:TypeCode>` +
		`<ram:PayerPartyDebtorFinancialAccount><ram:IBANID>DE02120300000000202051</ram:IBANID></ram:PayerPartyDebtorFinancialAccount></ram:SpecifiedTradeSettlementPaymentMeans>` +
		tax(`<ram:DueDateTypeCode>29</ram:DueDateTypeCode>`) +
		`<ram:SpecifiedTradePaymentTerms><ram:DirectDebitMandateID>M-1</ram:DirectDebitMandateID></ram:SpecifiedTradePaymentTerms>`
	doc := strings.Replace(ciiDoc(settlement(body)), "<ram:ApplicableHeaderTradeAgreement/>", agreement, 1)
	out, err := transform(from, doc)
	if err != nil {
		t.Fatal(err)
	}
	ls, err := leaves(out)
	if err != nil {
		t.Fatal(err)
	}
	got := render(ls)
	want := render([]leaf{
		{path: "/BillingDocument/DocumentNumber", value: "1"},
		{path: "/BillingDocument/IssueDate", value: "2026-10-17"},
		{path: "/BillingDocument/DocumentCurrencyCode", value: "EUR"},
		{path: "/BillingDocument/TaxPointDateCode", value: "35"},
		{path: "/BillingDocument/BilledObjectIdentifier/@schemeID", value: "AAA"},
		{path: "/BillingDocument/BilledObjectIdentifier", value: "OBJ-1"},
		{path: "/BillingDocument/Seller/Name", value: "Seller"},
		{path: "/BillingDocument/Seller/Identifier", value: "S-1"},
		{path: "/BillingDocument/Seller/Identifier/@schemeID", value: "0088"},
		{path: "/BillingDocument/Seller/Identifier", value: "4000001000005"},
		{path: "/BillingDocument/PaymentInstructions/PaymentMeansCode", value: "59"},
		{path: "/BillingDocument/PaymentInstructions/RemittanceInformation", value: "R-1"},
		{path: "/BillingDocument/PaymentInstructions/DirectDebit/MandateReference", value: "M-1"},
		{path: "/BillingDocument/PaymentInstructions/DirectDebit/CreditorIdentifier", value: "DE98ZZZ09999999999"},
		{path: "/BillingDocument/PaymentInstructions/DirectDebit/DebitedAccountIdentifier", value: "DE02120300000000202051"},
		{path: "/BillingDocument/VATBreakdown/TaxableAmount", value: "100.00"},
		{path: "/BillingDocument/VATBreakdown/VATAmount", value: "19.00"},
		{path: "/BillingDocument/VATBreakdown/VATCategoryCode", value: "S"},
		{path: "/BillingDocument/VATBreakdown/VATRate", value: "19"},
	})
	if got != want {
		t.Errorf("want\n%s\ngot\n%s", want, got)
	}
}

// cenExample is the expected outcome of an example of the CEN artefacts:
// the failed rules of the checks before the mapping, and whether the
// mapped document is valid against our schema.
type cenExample struct {
	checks []string
	valid  bool
}

// cenExamples lists the examples of the CEN artefacts, per syntax. An
// example that is not listed must pass the checks and map to a valid
// document.
var cenExamples = map[string]map[string]cenExample{
	"ubl": {
		// Split payment, category B is not in the code list (see the CEN issue).
		"FT G2G_TD01 con Allegato, Bonifico e Split Payment.xml": {nil, false},
		// An empty cbc:LineID in cac:OrderLineReference.
		"guide-example2.xml":     {nil, false},
		"ubl-tc434-example2.xml": {nil, false},
		// The tax scheme of an allowance is " VAT" with a space, not VAT: its
		// tax category is not read.
		"issue116.xml": {[]string{"UBL-MAP-0"}, false},
		// A line document reference without the code 130 of an object identifier.
		"ubl-tc434-example5.xml": {[]string{"UBL-MAP-0"}, true},
		// The amount due does not fit the totals (BR-CO-25).
		"ubl-tc434-creditnote1.xml": {nil, false},
	},
	"cii": {
		// The gross price has another base quantity than the net price.
		"CII_business_example_01.xml": {[]string{"CII-MAP-1"}, true},
		"CII_example2.xml":            {[]string{"CII-MAP-1"}, true},
		// Also two document references without type code.
		"CII_example5.xml": {[]string{"CII-MAP-0", "CII-MAP-1"}, true},
		// Empty elements, which our schema does not allow.
		"CII-BR-CO-10-RoundingIssue.xml": {nil, false},
		"CII_business_example_02.xml":    {nil, false},
		// Also line document references without type code.
		"XRechnung-O.xml": {[]string{"CII-MAP-0"}, false},
		// Quantities with more decimals than our schema allows, and the
		// rounding of the VAT amount (BR-S-09, BR-CO-17).
		// Also a document reference without type code.
		"huf_example_cii.xml": {[]string{"CII-MAP-0"}, false},
	},
}

// TestCENExamples maps the examples of the CEN artefacts to our format. Set
// EN16931_CEN_EXAMPLES to the root of the eInvoicing-EN16931 repository,
// which holds ubl/examples and cii/examples.
func TestCENExamples(t *testing.T) {
	root := os.Getenv("EN16931_CEN_EXAMPLES")
	if root == "" {
		t.Skip("EN16931_CEN_EXAMPLES not set")
	}
	full := loadSchemas(t, schemaDir())
	dir := full.write(t)
	for _, syntax := range syntaxes {
		t.Run(syntax, func(t *testing.T) {
			m := compileMapping(t, syntax)
			files, _ := filepath.Glob(filepath.Join(root, syntax, "examples", "*"))
			if len(files) == 0 {
				t.Fatalf("no examples in %s", filepath.Join(root, syntax, "examples"))
			}
			sort.Strings(files)
			for _, f := range files {
				b, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				name := filepath.Base(f)
				want, listed := cenExamples[syntax][name]
				if !listed {
					want = cenExample{nil, true}
				}
				report, err := transform(m.checks, string(b))
				if err != nil {
					t.Errorf("%s: checks: %v", name, err)
					continue
				}
				if got := failedRules(report); strings.Join(got, " ") != strings.Join(want.checks, " ") {
					t.Errorf("%s: checks fail with %v, want %v\n%s", name, got, want.checks, report)
				}
				out, err := transform(m.from, string(b))
				if err != nil {
					t.Errorf("%s: mapping: %v", name, err)
					continue
				}
				if res := validate(full, dir, out); res.Valid != want.valid {
					t.Errorf("%s: valid=%v, want %v: %v", name, res.Valid, want.valid, res.Diagnostics)
				}
			}
		})
	}
}
