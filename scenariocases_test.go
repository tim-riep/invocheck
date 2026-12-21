package invocheck

import (
	"bytes"
	"encoding/xml"
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/internal/pdfattach/pdfgen"
)

var updateScenarios = flag.Bool("update-scenarios", false, "rewrite the generated documents in tests/scenarios")

// tests/scenarios holds made-up invoices of whole business cases, more
// complex than the cases of a single rule: several lines and VAT categories,
// allowances and charges, credit notes, foreign currencies, payment means and
// profiles. Each scenario is a directory:
//
//	tests/scenarios/<scenario>/billing.xml          the BillingDocument, written by hand
//	tests/scenarios/<scenario>/valid-ubl.xml        written from it by the mappings
//	tests/scenarios/<scenario>/valid-cii.xml
//	tests/scenarios/<scenario>/invalid-<variant>-<syntax>.xml
//	                                                a variant that breaks the rules of
//	                                                its comment <!-- rules: ... -->
//	tests/scenarios/<scenario>/warning-<variant>-<syntax>.xml
//	                                                a variant that only gets the warnings
//	                                                of its rules comment, so it stays valid
//	tests/scenarios/<scenario>/*-cii.pdf            a scenario with pdf: each CII document
//	                                                embedded in a PDF of ZUGFeRD / Factur-X,
//	                                                which must report the same as the XML
//	                                                (handwritten ones too)
//
// A scenario marked handwritten has no billing.xml: its documents are
// written by hand, to try what the mappings never write (other prefixes,
// separators in identifiers), and valid-ubl.xml and valid-cii.xml must map
// to the same values.
//
// The valid documents must be valid in both syntaxes and map back to the
// values of billing.xml, so UBL and CII hold the same business content. An
// invalid variant must report exactly the rules of its comment (warnings
// only where expected). TestScenarios writes the documents with
// -update-scenarios. The key under which the server counts a document,
// seller VAT identifier (BT-31) or else tax registration (BT-32) plus the
// document number (BT-1), is checked on the BillingDocument of every valid
// document.

const scenariosDir = "tests/scenarios"

// scenario is one business case and its invalid variants.
type scenario struct {
	name string
	// cius is the CIUS that applies to the valid documents per syntax, ""
	// for none.
	cius map[string]string
	// key is the counting key, "" if the document cannot be counted.
	key      string
	variants []scenarioVariant
	// handwritten: the documents are written by hand, not generated from
	// a billing.xml; an invalid one names its rules in a rules comment.
	// valid-ubl.xml and valid-cii.xml must hold the same values.
	handwritten bool
	// pdf embeds each CII document in a PDF as well, written next to it
	// as .pdf: the PDF must report exactly what the XML reports, so its
	// container must raise no finding.
	pdf *scenarioPDF
}

// scenarioPDF is the PDF of a scenario: the name of the embedded file and
// the conformance level of the XMP metadata, matching the profile.
type scenarioPDF struct{ name, level string }

// pdfOf embeds a CII document in a PDF of ZUGFeRD / Factur-X.
func pdfOf(p *scenarioPDF, doc string) []byte {
	return pdfgen.Build(pdfgen.Options{
		Attachments: []pdfgen.Attachment{{Name: p.name, Data: []byte(doc), AFRelationship: "Alternative"}},
		Level:       p.level, FileName: p.name,
	})
}

// scenarioVariant breaks a scenario by edits of its BillingDocument and
// reports the rules of expect, per syntax ("" for both).
type scenarioVariant struct {
	name, about string
	edits       []edit
	expect      map[string][]string
	// only names the one syntax of a variant, if not both.
	only string
	// reject: only rules of the CIUS break, so the invoice is valid under
	// EN 16931 and the verdict is reject.
	reject bool
	// warn: the rules are warnings only, so the document stays valid; it
	// is written as warning-<variant>-<syntax>.xml.
	warn bool
}

func (v scenarioVariant) rules(syntax string) []string {
	if r, ok := v.expect[syntax]; ok {
		return r
	}
	return v.expect[""]
}

// rulesFor are the same rules in both syntaxes.
func rulesFor(rules ...string) map[string][]string {
	return map[string][]string{"": rules}
}

var zugferdEN16931 = map[string]string{"cii": "ZUGFeRD 2.5.2 EN16931"}

var scenarios = []scenario{
	{name: "domestic-mixed-rates", cius: zugferdEN16931, key: vatKey("DE123456788", "SC-2026-1001"), variants: []scenarioVariant{
		{name: "vat-amount", about: "the VAT of 19 % in the breakdown (BT-117) 9.00 too high, the VAT total (BT-110) unchanged",
			edits: []edit{{"<VATAmount>212.95</VATAmount>", "<VATAmount>221.95</VATAmount>"}}, expect: rulesFor("BR-CO-14", "BR-CO-17", "BR-S-09")},
		{name: "line-net-total", about: "a sum of the line net amounts (BT-106) 0.10 too high",
			edits: []edit{{"<LineNetTotal>1833.20</LineNetTotal>", "<LineNetTotal>1833.30</LineNetTotal>"}}, expect: rulesFor("BR-CO-10", "BR-CO-13")},
		{name: "exemption-reason", about: "no exemption reason for the category E",
			edits: []edit{{"<ExemptionReason>Steuerfrei nach § 4 Nr. 21 UStG</ExemptionReason>", ""}}, expect: rulesFor("BR-E-10")},
		{name: "allowance-category", about: "a document level allowance without VAT category (BT-95)",
			edits: []edit{{"<Percentage>3</Percentage><VATCategoryCode>S</VATCategoryCode>", "<Percentage>3</Percentage>"}},
			// The schema of the profile and FeRD require the category in CII.
			expect: map[string][]string{"ubl": {"BR-32", "BR-S-08"}, "cii": {"BR-32", "BR-S-08", "(structural)", "FX-SCH-A-000474"}}},
		{name: "amount-due", about: "a prepaid amount (BT-113) the amount due (BT-115) does not account for",
			edits: []edit{{"<PaidAmount>500.00</PaidAmount>", "<PaidAmount>600.00</PaidAmount>"}}, expect: rulesFor("BR-CO-16")},
		{name: "line-period", about: "a line invoicing period that ends before it starts",
			edits: []edit{{"<NetAmount>500.00</NetAmount>", "<NetAmount>500.00</NetAmount><BillingPeriod><StartDate>2026-10-14</StartDate><EndDate>2026-10-13</EndDate></BillingPeriod>"}}, expect: rulesFor("BR-30")},
		{name: "credit-transfer-account", about: "a SEPA credit transfer without account identifier (BT-84)",
			edits: []edit{{"<AccountIdentifier>DE02120300000000202051</AccountIdentifier>", ""}}, expect: map[string][]string{"ubl": {"BR-50"}, "cii": {"BR-50", "BR-61", "CII-SR-470"}}},
		{name: "outside-scope", about: "the training as not subject to VAT (O) besides lines with VAT, which EN 16931 does not allow",
			edits: []edit{{"<VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate><ExemptionReason>Steuerfrei nach § 4 Nr. 21 UStG", "<VATCategoryCode>O</VATCategoryCode><ExemptionReason>Nicht steuerbar"}, {"<VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate></VATInformation>", "<VATInformation><VATCategoryCode>O</VATCategoryCode></VATInformation>"}}, expect: rulesFor("BR-O-02", "BR-O-11", "BR-O-12", "BR-O-13", "BR-O-14")},
	}},
	{name: "reverse-charge", cius: zugferdEN16931, key: vatKey("DE314159262", "RC-2026-0310"), variants: []scenarioVariant{
		{name: "buyer-vat", about: "reverse charge without the VAT identifier of the buyer (BT-48)",
			edits: []edit{{"<VATIdentifier>ATU12345675</VATIdentifier>", ""}}, expect: rulesFor("BR-AE-02", "BR-AE-04")},
		{name: "line-rate", about: "a line in reverse charge with a VAT rate of 19 %",
			edits: []edit{{"<NetPrice>65.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>AE</VATCategoryCode><VATRate>0</VATRate>", "<NetPrice>65.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>AE</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-AE-05")},
	}},
	{name: "intra-community", cius: zugferdEN16931, key: vatKey("DE123456788", "IG-2026-0077"), variants: []scenarioVariant{
		{name: "delivery-country", about: "an intra-community supply without the delivery address (BG-15)",
			edits: []edit{{"<Address><Line1>Industrieweg 9</Line1><City>Nieuwegein</City><PostCode>3433 NM</PostCode><CountryCode>NL</CountryCode></Address>", ""}}, expect: rulesFor("BR-IC-12")},
		{name: "no-delivery-date", about: "an intra-community supply without delivery date (BT-72) or invoicing period (BG-14)",
			edits: []edit{{"<ActualDeliveryDate>2026-10-19</ActualDeliveryDate>", ""}}, expect: rulesFor("BR-IC-11")},
		{name: "vat-amount", about: "an intra-community supply with VAT in the breakdown, but not in the VAT total",
			edits: []edit{{"<VATAmount>0.00</VATAmount><VATCategoryCode>K</VATCategoryCode>", "<VATAmount>849.07</VATAmount><VATCategoryCode>K</VATCategoryCode>"}}, expect: rulesFor("BR-CO-14", "BR-CO-17", "BR-IC-09")},
	}},
	{name: "export-foreign-currency", cius: zugferdEN16931, key: vatKey("DE987654328", "EX-2026-0019"), variants: []scenarioVariant{
		{name: "accounting-vat", about: "an accounting currency (BT-6) without the VAT total in it (BT-111)",
			edits: []edit{{"<VATTotalInAccountingCurrency>0.00</VATTotalInAccountingCurrency>", ""}}, expect: map[string][]string{"ubl": {"BR-53"}, "cii": {"BR-53", "BR-DEC-15"}}},
		{name: "exemption", about: "an export without exemption reason or code",
			edits: []edit{{"<ExemptionReason>Export outside the EU</ExemptionReason><ExemptionReasonCode>VATEX-EU-G</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-G-10")},
		{name: "currency-code", about: "a document currency (BT-5) of no list",
			edits: []edit{{"<DocumentCurrencyCode>USD</DocumentCurrencyCode>", "<DocumentCurrencyCode>USX</DocumentCurrencyCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-03", "BR-CL-04"}, "cii": {"BR-CL-03", "BR-CL-04", "FX-SCH-A-000595", "FX-SCH-A-000606"}}},
		{name: "card-number", about: "the full card number (BT-87) instead of its last digits",
			edits: []edit{{"<PrimaryAccountNumber>4242</PrimaryAccountNumber>", "<PrimaryAccountNumber>4242424242424242</PrimaryAccountNumber>"}}, expect: rulesFor("BR-51"),
			// In UBL, CEN reports BR-51 as a warning only.
			only: "cii"},
	}},
	{name: "small-business", cius: zugferdEN16931, key: taxKey("201/123/45678", "2026-041"), variants: []scenarioVariant{
		{name: "no-tax-number", about: "exempt without tax number (BT-32) or VAT identifier of the seller",
			edits: []edit{{"<TaxRegistrationIdentifier>201/123/45678</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-E-02")},
		{name: "vat-charged", about: "exempt, but with a VAT rate of 19 % on a line",
			edits: []edit{{"<VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate></VATInformation>\n    <ItemInformation><Name>Logo", "<VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>19</VATRate></VATInformation>\n    <ItemInformation><Name>Logo"}}, expect: rulesFor("BR-E-05")},
	}},
	{name: "not-countable", cius: zugferdEN16931, key: "", variants: []scenarioVariant{
		{name: "seller-vat", about: "not subject to VAT, but with a VAT identifier of the seller",
			edits: []edit{{"<LegalRegistrationIdentifier>VR 4711</LegalRegistrationIdentifier>", "<LegalRegistrationIdentifier>VR 4711</LegalRegistrationIdentifier><VATIdentifier>DE123456788</VATIdentifier>"}}, expect: rulesFor("BR-O-02")},
		{name: "no-seller-identifier", about: "a seller without any identifier",
			edits: []edit{{"<LegalRegistrationIdentifier>VR 4711</LegalRegistrationIdentifier>", ""}}, expect: rulesFor("BR-CO-26")},
	}},
	{name: "canary-islands", cius: zugferdEN16931, key: vatKey("ESA12345674", "LP-2026/0457"), variants: []scenarioVariant{
		{name: "seller-vat", about: "IGIC without the VAT identifier of the seller, its only identifier",
			edits: []edit{{"<VATIdentifier>ESA12345674</VATIdentifier>", ""}}, expect: rulesFor("BR-AF-02", "BR-AF-03", "BR-CO-26")},
		{name: "breakdown-rate", about: "the allowance at 7 % taken from the taxable amount at 3 %",
			edits: []edit{{"<TaxableAmount>855.00</TaxableAmount><VATAmount>59.85</VATAmount>", "<TaxableAmount>900.00</TaxableAmount><VATAmount>63.00</VATAmount>"}, {"<TaxableAmount>120.00</TaxableAmount><VATAmount>3.60</VATAmount>", "<TaxableAmount>75.00</TaxableAmount><VATAmount>2.25</VATAmount>"}, {"<VATTotal>63.45</VATTotal>", "<VATTotal>65.25</VATTotal>"}, {"<TotalWithVAT>1038.45</TotalWithVAT>", "<TotalWithVAT>1040.25</TotalWithVAT>"}, {"<AmountDue>1038.45</AmountDue>", "<AmountDue>1040.25</AmountDue>"}}, expect: rulesFor("BR-AF-08"),
			// The CII Schematron of CEN never reports BR-AF-08: it reads the
			// rate from the parent of the breakdown (see cenLaxer).
			only: "ubl"},
	}},
	// BASIC is a profile of CII only: the UBL is a plain invoice of EN 16931,
	// and the variants break only the schema of the profile.
	{name: "zugferd-basic-hotel", cius: map[string]string{"cii": "ZUGFeRD 2.5.2 BASIC"}, key: vatKey("DE161803398", "H-2026-118842"), variants: []scenarioVariant{
		{name: "rounding", about: "a rounding amount (BT-114), which BASIC leaves out",
			edits: []edit{{"<AmountDue>0.00</AmountDue>", "<RoundingAmount>0.01</RoundingAmount><AmountDue>0.01</AmountDue>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "card", about: "payment by card (BG-18), which BASIC leaves out",
			edits: []edit{{"<PaymentMeansCode>10</PaymentMeansCode>", "<PaymentMeansCode>54</PaymentMeansCode><PaymentCard><PrimaryAccountNumber>5100</PrimaryAccountNumber></PaymentCard>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "supporting-document", about: "a supporting document (BG-24), which BASIC leaves out",
			edits: []edit{{"<Line>\n    <LineIdentifier>1</LineIdentifier>", "<SupportingDocument><Reference>MELDE-1</Reference><Description>Meldeschein</Description></SupportingDocument><Line>\n    <LineIdentifier>1</LineIdentifier>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
	}},
	{name: "handwritten-prefixes", handwritten: true, cius: zugferdEN16931, key: vatKey("DE 314 159 262", "HW-2026-0001")},
	{name: "advance-payment", cius: zugferdEN16931, key: vatKey("DE123456788", "SC-2026-0950"), variants: []scenarioVariant{
		{name: "line-category", about: "a line without VAT category (BT-151)",
			edits:  []edit{{"<VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate></VATInformation>", ""}},
			expect: map[string][]string{"ubl": {"BR-CO-04", "BR-S-01", "BR-S-08", "UBL-SR-48"}, "cii": {"BR-CO-04", "BR-S-08", "(structural)", "FX-SCH-A-000278"}}},
	}},
	{name: "factoring", cius: zugferdEN16931, key: vatKey("DE271828180", "F-2026-3317"), variants: []scenarioVariant{
		{name: "payee-name", about: "a payee (BG-10) without name (BT-59)",
			edits:  []edit{{"<Name>Ruhr Factoring AG</Name>", ""}},
			expect: map[string][]string{"ubl": {"BR-17", "UBL-SR-19", "UBL-SR-20", "UBL-SR-21"}, "cii": {"BR-17", "FX-SCH-A-000469"}}},
	}},
	// The VAT identifier belongs to the tax representative (BT-63), not to
	// the seller: the server cannot count the document.
	{name: "tax-representative", cius: zugferdEN16931, key: "", variants: []scenarioVariant{
		{name: "representative-vat", about: "a tax representative (BG-11) without VAT identifier (BT-63)",
			edits:  []edit{{"<VATIdentifier>DE123456788</VATIdentifier>", ""}},
			expect: map[string][]string{"ubl": {"BR-56", "BR-S-02"}, "cii": {"BR-56", "BR-S-02", "FX-SCH-A-000169"}}},
		{name: "representative-country", about: "a tax representative without country in the address",
			edits:  []edit{{"<City>Mainz</City><PostCode>55116</PostCode><CountryCode>DE</CountryCode>", "<City>Mainz</City><PostCode>55116</PostCode>"}},
			expect: map[string][]string{"ubl": {"BR-20"}, "cii": {"BR-20", "(structural)", "FX-SCH-A-000433"}}},
		{name: "representative-name", about: "a tax representative without name (BT-62)",
			edits: []edit{{"<Name>Fiskalvertretung Mainz GmbH</Name>", ""}}, expect: map[string][]string{"ubl": {"BR-18"}, "cii": {"BR-18", "FX-SCH-A-000431"}}},
		{name: "representative-address", about: "a tax representative without postal address (BG-12)",
			edits: []edit{{"<PostalAddress><Line1>Rheinstraße 50</Line1><City>Mainz</City><PostCode>55116</PostCode><CountryCode>DE</CountryCode></PostalAddress>", ""}},
			// CII asks for the country (BR-20) of the address itself.
			expect: map[string][]string{"ubl": {"BR-19"}, "cii": {"BR-19", "BR-20", "FX-SCH-A-000432"}}},
	}},
	{name: "ceuta-ipsi", cius: zugferdEN16931, key: vatKey("ESA12345674", "CE-2026-0208"), variants: []scenarioVariant{
		{name: "line-without-rate", about: "an IPSI line without VAT rate (BT-152)",
			edits: []edit{{"<VATInformation><VATCategoryCode>M</VATCategoryCode><VATRate>10</VATRate></VATInformation>", "<VATInformation><VATCategoryCode>M</VATCategoryCode></VATInformation>"}},
			// The CII Schematron of CEN never reports BR-AG-08 (see
			// canary-islands).
			expect: map[string][]string{"ubl": {"BR-AG-05", "BR-AG-08"}, "cii": {"BR-AG-05"}}},
	}},
	{name: "xrechnung-credit-note", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE271828180", "XR-GS-2026-0003"), variants: []scenarioVariant{
		{name: "seller-telephone", about: "an XRechnung without the telephone of the seller contact (BT-42)",
			edits: []edit{{"<Telephone>+49 221 4400100</Telephone>", ""}}, expect: rulesFor("BR-DE-6"), reject: true},
		{name: "buyer-address", about: "an XRechnung without the post code of the buyer (BT-53)",
			edits: []edit{{"<City>Köln</City><PostCode>50679</PostCode>", "<City>Köln</City>"}}, expect: rulesFor("BR-DE-9"), reject: true},
	}},
	{name: "credit-note", cius: zugferdEN16931, key: vatKey("DE123456788", "GS-2026-0042"), variants: []scenarioVariant{
		{name: "type-code", about: "a type code (BT-3) of no list",
			edits: []edit{{"<DocumentTypeCode>381</DocumentTypeCode>", "<DocumentTypeCode>999</DocumentTypeCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-01"}, "cii": {"BR-CL-01", "FX-SCH-A-000555"}}},
		{name: "vat-total", about: "a VAT total (BT-110) that misses the VAT of 7 %",
			edits: []edit{{"<VATTotal>46.11</VATTotal>", "<VATTotal>43.32</VATTotal>"}, {"<TotalWithVAT>314.01</TotalWithVAT>", "<TotalWithVAT>311.22</TotalWithVAT>"}, {"<AmountDue>314.01</AmountDue>", "<AmountDue>311.22</AmountDue>"}}, expect: rulesFor("BR-CO-14")},
		{name: "unit-code", about: "a unit of measure (BT-130) of no list",
			edits:  []edit{{"<Quantity>2</Quantity>\n    <UnitCode>C62</UnitCode>", "<Quantity>2</Quantity>\n    <UnitCode>STUECK</UnitCode>"}},
			expect: map[string][]string{"ubl": {"BR-CL-23"}, "cii": {"BR-CL-23", "FX-SCH-A-000613"}}},
	}},
	{name: "xrechnung-direct-debit", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE271828180", "XR-2026-10-0007"), variants: []scenarioVariant{
		{name: "buyer-reference", about: "an XRechnung without buyer reference (BT-10)",
			edits: []edit{{"<BuyerReference>05315000-IT-2026-11</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
		{name: "mandate", about: "a direct debit without mandate reference (BT-89)",
			edits: []edit{{"<MandateReference>RZW-MANDAT-0031</MandateReference>", ""}}, expect: rulesFor("PEPPOL-EN16931-R061"), reject: true},
		{name: "seller-contact", about: "an XRechnung without the e-mail of the seller contact (BT-43)",
			edits: []edit{{"<Email>buchhaltung@rz-west.example</Email>", ""}}, expect: rulesFor("BR-DE-7"), reject: true},
		{name: "attachment-mime", about: "an attachment of a media type XRechnung does not allow",
			edits: []edit{{`mimeCode="text/csv"`, `mimeCode="application/zip"`}}, expect: rulesFor("BR-CL-24")},
		{name: "attachment-names", about: "two attachments with the same file name",
			edits: []edit{{`filename="speicher-2026-10.csv"`, `filename="stundennachweis-2026-10.pdf"`}}, expect: rulesFor("BR-DE-22"), reject: true},
		{name: "seller-city", about: "an XRechnung without the city of the seller (BT-37)",
			edits: []edit{{"<City>Köln</City><PostCode>50667</PostCode>", "<PostCode>50667</PostCode>"}}, expect: rulesFor("BR-DE-3"), reject: true},
		{name: "debited-iban", about: "a SEPA direct debit from an IBAN (BT-91) with a wrong check digit",
			edits: []edit{{"<DebitedAccountIdentifier>DE89370400440532013000</DebitedAccountIdentifier>", "<DebitedAccountIdentifier>DE89370400440532013001</DebitedAccountIdentifier>"}}, expect: rulesFor("BR-DE-20"), warn: true},
	}},
	// A corrected invoice (384) without BG-3 breaks only BR-DE-26, a
	// warning: no variant.
	{name: "xrechnung-partial-invoice", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE135792460", "AR-2026-0312-02"), variants: []scenarioVariant{
		{name: "object-scheme", about: "a billed object (BT-18) of a scheme of no list",
			edits: []edit{{`schemeID="AAQ"`, `schemeID="OBJEKT"`}}, expect: rulesFor("BR-CL-07")},
		{name: "line-period", about: "a line period (BG-26) that ends before it starts",
			edits: []edit{{"<StartDate>2026-09-21</StartDate><EndDate>2026-10-31</EndDate>", "<StartDate>2026-10-31</StartDate><EndDate>2026-09-21</EndDate>"}}, expect: rulesFor("BR-30")},
		{name: "unit", about: "a unit of measure (BT-130) of no list",
			edits: []edit{{"<UnitCode>LS</UnitCode>", "<UnitCode>PAUSCH</UnitCode>"}}, expect: rulesFor("BR-CL-23")},
	}},
	{name: "factur-x-paid", cius: zugferdEN16931, key: vatKey("FR32123456789", "FA-2026-11-0093"), variants: []scenarioVariant{
		{name: "amount-due", about: "paid by card, but the amount due (BT-115) left at the total",
			edits: []edit{{"<AmountDue>0.00</AmountDue>", "<AmountDue>1009.19</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "legal-scheme", about: "a legal registration identifier (BT-30) of a scheme of no list",
			edits: []edit{{`<LegalRegistrationIdentifier schemeID="0002">`, `<LegalRegistrationIdentifier schemeID="SIREN">`}}, expect: map[string][]string{"ubl": {"BR-CL-11"}, "cii": {"BR-CL-11", "FX-SCH-A-000581"}}},
		// BR-S-09 allows a difference of up to one unit of the currency.
		{name: "reduced-rate", about: "the VAT of the books at 5.5 % computed at 20 %",
			edits: []edit{{"<VATAmount>3.05</VATAmount>", "<VATAmount>11.10</VATAmount>"}, {"<VATTotal>151.49</VATTotal>", "<VATTotal>159.54</VATTotal>"}, {"<TotalWithVAT>1009.19</TotalWithVAT>", "<TotalWithVAT>1017.24</TotalWithVAT>"}, {"<PaidAmount>1009.19</PaidAmount>", "<PaidAmount>1017.24</PaidAmount>"}}, expect: rulesFor("BR-CO-17", "BR-S-09")},
		{name: "card-means", about: "card details (BG-18) with the payment means of a credit transfer (code 58)",
			edits: []edit{{"<PaymentMeansCode>48</PaymentMeansCode>", "<PaymentMeansCode>58</PaymentMeansCode>"}}, expect: map[string][]string{"ubl": {"BR-61"}, "cii": {"CII-SR-470"}}},
	}},
	{name: "rounding-many-lines", cius: zugferdEN16931, key: vatKey("DE246813573", "FG-2026-005512"), variants: []scenarioVariant{
		{name: "line-decimals", about: "a line net amount (BT-131) of three decimals",
			edits:  []edit{{"<NetAmount>52.38</NetAmount>", "<NetAmount>52.375</NetAmount>"}, {"<LineNetTotal>140.92</LineNetTotal>", "<LineNetTotal>140.915</LineNetTotal>"}},
			expect: map[string][]string{"ubl": {"BR-CO-10", "BR-CO-13", "BR-DEC-09", "BR-DEC-23", "UBL-DT-01"}, "cii": {"BR-CO-10", "BR-DEC-09", "BR-DEC-23"}}},
		{name: "rounding", about: "an amount due (BT-115) rounded without a rounding amount (BT-114)",
			edits: []edit{{"<RoundingAmount>0.01</RoundingAmount>", ""}}, expect: rulesFor("BR-CO-16")},
		{name: "tax-point-and-code", about: "a tax point code (BT-8) besides the tax point date (BT-7)",
			edits: []edit{{"<TaxPointDate>2026-11-03</TaxPointDate>", "<TaxPointDate>2026-11-03</TaxPointDate><TaxPointDateCode>3</TaxPointDateCode>"}}, expect: rulesFor("BR-CO-03")},
	}},
	{name: "foreign-currency-vat", cius: zugferdEN16931, key: vatKey("DE987654328", "USD-2026-0042"), variants: []scenarioVariant{
		{name: "tax-currency", about: "an accounting currency (BT-6) of no list",
			edits:  []edit{{"<TaxCurrencyCode>EUR</TaxCurrencyCode>", "<TaxCurrencyCode>EURO</TaxCurrencyCode>"}},
			expect: map[string][]string{"ubl": {"BR-CL-03", "BR-CL-05"}, "cii": {"BR-CL-03", "BR-CL-05", "FX-SCH-A-000607", "FX-SCH-A-000610"}}},
		// BT-111 is then written with an empty currency.
		{name: "no-accounting-currency", about: "the VAT total in the accounting currency (BT-111) without an accounting currency (BT-6)",
			edits: []edit{{"<TaxCurrencyCode>EUR</TaxCurrencyCode>", ""}}, expect: rulesFor("BR-CL-03")},
	}},
	// foreign-currency-vat once more, written differently: the same key
	// once normalised, see server/measure.
	{name: "resend-duplicate", cius: zugferdEN16931, key: vatKey("DE 987 654 328", "usd-2026-0042")},
	{name: "resend-lab-supplies", cius: zugferdEN16931, key: vatKey("DE-135.724.680", "LV-2026-48213")},
	{name: "xrechnung-skonto", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE161803398", "2026-T-00412"), variants: []scenarioVariant{
		{name: "skonto-format", about: "a cash discount in the payment terms with a comma as decimal separator",
			edits: []edit{{"#PROZENT=2.00#", "#PROZENT=2,00#"}}, expect: rulesFor("BR-DE-18"), reject: true},
		{name: "skonto-line-end", about: "a cash discount without the line break XRechnung asks for at its end",
			edits: []edit{{"#PROZENT=2.00#\n</PaymentTerms>", "#PROZENT=2.00#</PaymentTerms>"}}, expect: rulesFor("BR-DE-18"), reject: true},
		{name: "buyer-address", about: "an electronic address of the buyer (BT-49) without scheme",
			edits: []edit{{`<ElectronicAddress schemeID="0204">`, "<ElectronicAddress>"}}, expect: rulesFor("BR-63")},
		{name: "delivery-country", about: "a delivery address (BG-15) without country (BT-80)",
			edits: []edit{{"<PostCode>79100</PostCode><CountryCode>DE</CountryCode>", "<PostCode>79100</PostCode>"}}, expect: rulesFor("BR-57")},
	}},
	// The buyer issues the invoice for a seller with only a tax number and
	// an identifier the buyer gave it (BT-29).
	{name: "self-billing", cius: zugferdEN16931, key: taxKey("231/250/30417", "GU-2026-10-117"), variants: []scenarioVariant{
		{name: "no-seller-identifier", about: "a self-billed invoice without the tax number of the seller (BT-32)",
			edits: []edit{{"<TaxRegistrationIdentifier>231/250/30417</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-S-02")},
		{name: "period", about: "an invoicing period (BG-14) that ends before it starts",
			edits: []edit{{"<StartDate>2026-10-01</StartDate><EndDate>2026-10-31</EndDate>", "<StartDate>2026-10-31</StartDate><EndDate>2026-10-01</EndDate>"}}, expect: rulesFor("BR-29")},
		{name: "seller-country", about: "a seller address without country (BT-40)",
			edits: []edit{{"<City>Leipzig</City><PostCode>04275</PostCode><CountryCode>DE</CountryCode>", "<City>Leipzig</City><PostCode>04275</PostCode>"}}, expect: map[string][]string{"ubl": {"BR-09"}, "cii": {"BR-09", "(structural)", "FX-SCH-A-000035"}}},
		{name: "payment-means", about: "a payment means code (BT-81) of no list",
			edits: []edit{{"<PaymentMeansCode>58</PaymentMeansCode>", "<PaymentMeansCode>99</PaymentMeansCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-16"}, "cii": {"BR-CL-16", "FX-SCH-A-000609"}}},
	}},
	{name: "corrected-invoice", cius: zugferdEN16931, key: vatKey("DE314159262", "KR-2026-0815"), variants: []scenarioVariant{
		{name: "tax-point-date", about: "a tax point date (BT-7) besides the tax point code (BT-8)",
			edits: []edit{{"<TaxPointDateCode>35</TaxPointDateCode>", "<TaxPointDate>2026-09-30</TaxPointDate><TaxPointDateCode>35</TaxPointDateCode>"}}, expect: rulesFor("BR-CO-03")},
		{name: "classification-scheme", about: "an item classification (BT-158) without scheme",
			edits: []edit{{`<ClassificationIdentifier schemeID="HS">`, "<ClassificationIdentifier>"}}, expect: map[string][]string{"ubl": {"BR-65"}, "cii": {"BR-65", "FX-SCH-A-000296"}}},
		{name: "gtin-scheme", about: "an item standard identifier (BT-157) without scheme",
			edits: []edit{{`<StandardIdentifier schemeID="0160">`, "<StandardIdentifier>"}}, expect: map[string][]string{"ubl": {"BR-64"}, "cii": {"BR-64", "CII-SR-046", "FX-SCH-A-000551"}}},
		{name: "line-charge-reason", about: "a line charge without reason (BT-144) or reason code (BT-145)",
			edits: []edit{{"<Reason>Lieferung mit Kipper</Reason>", ""}}, expect: rulesFor("BR-44", "BR-CO-24")},
		// EN 16931 checks no line net amount against its price and
		// quantity, only the sums it goes into.
		{name: "line-net-amount", about: "a line net amount (BT-131) that leaves out the allowance of the line",
			edits: []edit{{"<NetAmount>547.20</NetAmount>", "<NetAmount>576.00</NetAmount>"}}, expect: rulesFor("BR-CO-10", "BR-S-08")},
		{name: "preceding-reference", about: "a corrected invoice whose preceding invoice (BG-3) has no number (BT-25)",
			edits: []edit{{"<Reference>R-2026-0790</Reference>", ""}}, expect: map[string][]string{"ubl": {"BR-55", "UBL-SR-07"}, "cii": {"BR-55", "FX-SCH-A-000415"}}},
	}},
	// The seller has a VAT identifier and a tax number: the server counts
	// by the VAT identifier. The number is the one of domestic-mixed-rates,
	// from another seller.
	{name: "wholesale-references", cius: zugferdEN16931, key: vatKey("DE577553312", "SC-2026-1001"), variants: []scenarioVariant{
		{name: "allowance-reason-code", about: "a document level allowance with a reason code (BT-98) of no list",
			edits: []edit{{"<Reason>Aktionsrabatt Herbst</Reason><ReasonCode>95</ReasonCode>", "<Reason>Aktionsrabatt Herbst</Reason><ReasonCode>999</ReasonCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-19"}, "cii": {"BR-CL-19", "FX-SCH-A-000601"}}},
		{name: "line-charge-reason-code", about: "a line charge with a reason code (BT-145) of no list",
			edits: []edit{{"<ReasonCode>ABL</ReasonCode>", "<ReasonCode>XYZ</ReasonCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-20"}, "cii": {"BR-CL-20", "FX-SCH-A-000624"}}},
		{name: "location-scheme", about: "a delivery location (BT-71) of a scheme of no list",
			edits: []edit{{`<LocationIdentifier schemeID="0088">`, `<LocationIdentifier schemeID="GLN">`}}, expect: map[string][]string{"ubl": {"BR-CL-26"}, "cii": {"BR-CL-26", "FX-SCH-A-000585"}}},
		{name: "negative-gross-price", about: "a negative gross price (BT-148)",
			edits: []edit{{"<GrossPrice>95.00</GrossPrice>", "<GrossPrice>-95.00</GrossPrice>"}}, expect: rulesFor("BR-28")},
		{name: "line-allowance-reason", about: "a line allowance without reason (BT-139) or reason code (BT-140)",
			edits: []edit{{"<Reason>Projektrabatt</Reason><ReasonCode>95</ReasonCode>", ""}}, expect: rulesFor("BR-42", "BR-CO-23")},
		{name: "charge-total", about: "a sum of the charges (BT-108) that leaves out the freight",
			edits: []edit{{"<ChargeTotal>25.00</ChargeTotal>", "<ChargeTotal>0.00</ChargeTotal>"}}, expect: rulesFor("BR-CO-12", "BR-CO-13")},
	}},
	// Zero-rated (Z) besides two rates of standard VAT, outside Germany.
	{name: "zero-rated-ireland", cius: zugferdEN16931, key: vatKey("IE9876543H", "INV-IE-2026-3301"), variants: []scenarioVariant{
		{name: "zero-line-rate", about: "a zero-rated line with a VAT rate of 23 %",
			edits: []edit{{"<VATInformation><VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate></VATInformation>\n    <ItemInformation><Name>Irish reader", "<VATInformation><VATCategoryCode>Z</VATCategoryCode><VATRate>23</VATRate></VATInformation>\n    <ItemInformation><Name>Irish reader"}}, expect: rulesFor("BR-Z-05")},
		{name: "zero-exemption", about: "a zero-rated breakdown with an exemption reason (BT-120)",
			edits: []edit{{"<VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate></VATBreakdown>", "<VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate><ExemptionReason>Zero-rated goods</ExemptionReason></VATBreakdown>"}}, expect: rulesFor("BR-Z-10")},
		{name: "zero-taxable", about: "a zero-rated taxable amount (BT-116) that misses the books",
			edits: []edit{{"<TaxableAmount>324.90</TaxableAmount>", "<TaxableAmount>195.00</TaxableAmount>"}}, expect: rulesFor("BR-Z-08")},
		{name: "attribute-value", about: "an item attribute (BG-32) without value (BT-161)",
			edits:  []edit{{"<Value>EU 33</Value>", ""}},
			expect: map[string][]string{"ubl": {"BR-54"}, "cii": {"BR-54", "(structural)", "CII-SR-072", "FX-SCH-A-000295"}}},
		{name: "origin-country", about: "a country of origin (BT-159) of no list",
			edits: []edit{{"<OriginCountryCode>PT</OriginCountryCode>", "<OriginCountryCode>PO</OriginCountryCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-15"}, "cii": {"BR-CL-15", "FX-SCH-A-000628"}}},
		{name: "paid-amount", about: "a deposit (BT-113) the amount due (BT-115) leaves out",
			edits: []edit{{"<AmountDue>572.33</AmountDue>", "<AmountDue>672.33</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
	}},
	// A credit note under reverse charge in a currency other than euro.
	{name: "credit-note-reverse-charge-pln", cius: zugferdEN16931, key: vatKey("DE864209750", "CN-2026-PL-0007"), variants: []scenarioVariant{
		{name: "buyer-vat-check-digit", about: "a VAT identifier of the buyer (BT-48) with a wrong check digit",
			edits: []edit{{"<VATIdentifier>PL5261048273</VATIdentifier>", "<VATIdentifier>PL5261048274</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "exemption", about: "reverse charge without exemption reason (BT-120) or code (BT-121)",
			edits: []edit{{"<ExemptionReason>Reverse charge</ExemptionReason><ExemptionReasonCode>VATEX-EU-AE</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-AE-10")},
		// EN 16931 does not check that the exemption code fits the
		// category (VATEX-EU-IC for AE passes), and a preceding invoice
		// issued on 31 September is only a warning of the schema of the
		// BillingDocument: no variants.
		//
		// UBL then has two VAT totals in zloty, which CEN cannot take as one
		// for BR-CO-15; CII has two in one currency where BR-53 wants one in
		// the accounting currency.
		{name: "same-currency", about: "the accounting currency (BT-6) the same as the document currency (BT-5)",
			edits:  []edit{{"<TaxCurrencyCode>EUR</TaxCurrencyCode>", "<TaxCurrencyCode>PLN</TaxCurrencyCode>"}},
			expect: map[string][]string{"ubl": {"BR-CO-15"}, "cii": {"BR-53", "FX-SCH-A-000042", "FX-SCH-A-000192"}}},
	}},
	// The seller has only a tax number: counted by BT-32.
	{name: "xrechnung-exempt-card", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: taxKey("14/215/09876", "LAB-26-004711"), variants: []scenarioVariant{
		{name: "exempt-rate", about: "an exempt line with a VAT rate of 7 %",
			edits: []edit{{"<VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate></VATInformation>", "<VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>7</VATRate></VATInformation>"}}, expect: rulesFor("BR-E-05")},
		{name: "exempt-taxable", about: "an exempt taxable amount (BT-116) that does not match the exempt line",
			edits: []edit{{"<TaxableAmount>1108.80</TaxableAmount>", "<TaxableAmount>1100.00</TaxableAmount>"}}, expect: rulesFor("BR-E-08")},
		{name: "card-number", about: "the full card number (BT-87) instead of its last digits",
			edits: []edit{{"<PrimaryAccountNumber>8823</PrimaryAccountNumber>", "<PrimaryAccountNumber>4111111111118823</PrimaryAccountNumber>"}}, expect: rulesFor("BR-51"),
			// In UBL, CEN reports BR-51 as a warning only.
			only: "cii"},
		{name: "no-card", about: "payment by card (code 54) without card details (BG-18)",
			edits: []edit{{"<PaymentCard><PrimaryAccountNumber>8823</PrimaryAccountNumber><HolderName>Landkreis Kassel</HolderName></PaymentCard>", ""}}, expect: rulesFor("BR-DE-24-a"), reject: true},
		{name: "seller-email", about: "an XRechnung without electronic address of the seller (BT-34)",
			edits: []edit{{`<ElectronicAddress schemeID="EM">rechnung@labor-albers.example</ElectronicAddress>`, ""}}, expect: rulesFor("PEPPOL-EN16931-R020"), reject: true},
		{name: "charge-category", about: "the shipping charge exempt (E), but left in the taxable amount at 19 %",
			edits: []edit{{"<Amount>12.50</Amount><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>", "<Amount>12.50</Amount><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate>"}}, expect: rulesFor("BR-E-08", "BR-S-08")},
	}},
	// Domestic reverse charge (§ 13b UStG) between a seller with only a
	// tax number and a register entry and a buyer with only a register
	// number: counted by BT-32.
	{name: "construction-13b", cius: zugferdEN16931, key: taxKey("27/840/11223", "TB-2026/118"), variants: []scenarioVariant{
		{name: "buyer-identifier", about: "reverse charge to a buyer with neither VAT identifier (BT-48) nor register number (BT-47)",
			edits: []edit{{"<LegalRegistrationIdentifier>HRB 731900</LegalRegistrationIdentifier>", ""}}, expect: rulesFor("BR-AE-02", "BR-AE-03")},
		{name: "seller-identifier", about: "reverse charge from a seller with neither VAT identifier (BT-31) nor tax number (BT-32)",
			edits: []edit{{"<TaxRegistrationIdentifier>27/840/11223</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-AE-02", "BR-AE-03")},
		{name: "allowance-rate", about: "a document allowance under reverse charge with a VAT rate of 19 %",
			edits: []edit{{"<VATCategoryCode>AE</VATCategoryCode><VATRate>0</VATRate><Reason>Nachlass", "<VATCategoryCode>AE</VATCategoryCode><VATRate>19</VATRate><Reason>Nachlass"}}, expect: rulesFor("BR-AE-06")},
		{name: "vat-charged", about: "reverse charge, but the VAT of 19 % in the breakdown and the totals",
			edits: []edit{{"<VATAmount>0.00</VATAmount><VATCategoryCode>AE</VATCategoryCode>", "<VATAmount>2738.28</VATAmount><VATCategoryCode>AE</VATCategoryCode>"}, {"<VATTotal>0.00</VATTotal>", "<VATTotal>2738.28</VATTotal>"}, {"<TotalWithVAT>14412.00</TotalWithVAT>", "<TotalWithVAT>17150.28</TotalWithVAT>"}, {"<AmountDue>6412.00</AmountDue>", "<AmountDue>9150.28</AmountDue>"}}, expect: rulesFor("BR-AE-09", "BR-CO-17")},
		{name: "amount-due", about: "an advance payment (BT-113) the amount due (BT-115) leaves out",
			edits: []edit{{"<AmountDue>6412.00</AmountDue>", "<AmountDue>14412.00</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
	}},
	// A cancellation as an invoice with negative quantities and totals.
	{name: "cancellation-negative", cius: zugferdEN16931, key: vatKey("DE314159279", "ST-2026-0031"), variants: []scenarioVariant{
		{name: "negative-price", about: "the sign on the price (BT-146) instead of the quantity",
			edits: []edit{{"<Quantity>-16</Quantity>", "<Quantity>16</Quantity>"}, {"<NetPrice>24.40</NetPrice>", "<NetPrice>-24.40</NetPrice>"}}, expect: rulesFor("BR-27")},
		// BR-S-09 compares the absolute amounts: only the VAT total
		// (BR-CO-14) sees the sign.
		{name: "positive-vat", about: "the VAT at 7 % in the breakdown (BT-117) without its minus sign",
			edits: []edit{{"<VATAmount>-27.33</VATAmount>", "<VATAmount>27.33</VATAmount>"}}, expect: rulesFor("BR-CO-14")},
		{name: "allowance-total", about: "the cancelled freight as a negative allowance total (BT-107)",
			edits: []edit{{"<AllowanceTotal>18.00</AllowanceTotal>", "<AllowanceTotal>-18.00</AllowanceTotal>"}}, expect: rulesFor("BR-CO-11", "BR-CO-13")},
	}},
	{name: "xrechnung-payee-delivery", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE732050804", "CAT-2026-1107"), variants: []scenarioVariant{
		{name: "no-iban", about: "a SEPA credit transfer of an XRechnung without account (BT-84)",
			edits:  []edit{{"<AccountIdentifier>DE75512108001245126199</AccountIdentifier>", ""}},
			expect: map[string][]string{"ubl": {"BR-50", "PEPPOL-EN16931-R008"}, "cii": {"BR-50", "BR-61", "CII-SR-470"}}},
		// CEN wants a payee other than the seller: UBL-SR-19 to 21 and BR-17
		// test that the names differ.
		{name: "payee-same-as-seller", about: "the seller named again as payee",
			edits:  []edit{{"<Name>Mensa-Gruppe Nord Zahlstelle GmbH</Name>\n    <Identifier>ZST-0042</Identifier>\n    <LegalRegistrationIdentifier>HRB 19001</LegalRegistrationIdentifier>", "<Name>Gaumenfreude Catering GmbH</Name>\n    <LegalRegistrationIdentifier>HRB 22451</LegalRegistrationIdentifier>"}},
			expect: map[string][]string{"ubl": {"UBL-SR-19", "UBL-SR-20", "UBL-SR-21"}, "cii": {"BR-17"}}},
		// A billed object (BT-18) without scheme breaks no rule: no variant.
		{name: "buyer-email-scheme", about: "an electronic address of the buyer (BT-49) of a scheme of no list",
			edits: []edit{{`<ElectronicAddress schemeID="0204">`, `<ElectronicAddress schemeID="LEITWEG">`}}, expect: rulesFor("BR-CL-25")},
		{name: "line-vat-mismatch", about: "a line at 19 % counted in the taxable amount at 7 %",
			edits: []edit{{"<TaxableAmount>1468.00</TaxableAmount><VATAmount>278.92</VATAmount>", "<TaxableAmount>828.00</TaxableAmount><VATAmount>157.32</VATAmount>"}, {"<TaxableAmount>2538.00</TaxableAmount><VATAmount>177.66</VATAmount>", "<TaxableAmount>3178.00</TaxableAmount><VATAmount>222.46</VATAmount>"}, {"<VATTotal>456.58</VATTotal>", "<VATTotal>379.78</VATTotal>"}, {"<TotalWithVAT>4462.58</TotalWithVAT>", "<TotalWithVAT>4385.78</TotalWithVAT>"}, {"<AmountDue>4462.58</AmountDue>", "<AmountDue>4385.78</AmountDue>"}}, expect: rulesFor("BR-S-08")},
	}},
	// Split payment (B) is Italian only: seller, buyer and delivery in Italy.
	// The profiles of ZUGFeRD do not allow the category B, so the invoice
	// follows Peppol BIS, for which invocheck has no CIUS.
	{name: "italy-split-payment", key: vatKey("IT00142370378", "2026/PA/0187"), variants: []scenarioVariant{
		{name: "buyer-country", about: "split payment to a buyer in Austria",
			edits: []edit{{"<PostCode>40124</PostCode><Region>BO</Region><CountryCode>IT</CountryCode>", "<PostCode>1010</PostCode><CountryCode>AT</CountryCode>"}}, expect: rulesFor("BR-B-01")},
		{name: "standard-line", about: "the paper at 22 % in the category S besides split payment",
			edits: []edit{{"<VATInformation><VATCategoryCode>B</VATCategoryCode><VATRate>22</VATRate></VATInformation>\n    <ItemInformation><Name>Carta", "<VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>22</VATRate></VATInformation>\n    <ItemInformation><Name>Carta"}, {"<VATBreakdown><TaxableAmount>3610.00</TaxableAmount><VATAmount>794.20</VATAmount>", "<VATBreakdown><TaxableAmount>510.00</TaxableAmount><VATAmount>112.20</VATAmount><VATCategoryCode>S</VATCategoryCode><VATRate>22</VATRate></VATBreakdown>\n  <VATBreakdown><TaxableAmount>3100.00</TaxableAmount><VATAmount>682.00</VATAmount>"}}, expect: rulesFor("BR-B-02")},
		{name: "allowance-reason", about: "a document level allowance with neither reason (BT-97) nor reason code (BT-98)",
			edits: []edit{{"<Reason>Sconto contrattuale</Reason><ReasonCode>95</ReasonCode>", ""}}, expect: rulesFor("BR-33", "BR-CO-21")},
	}},
	// A prepayment invoice (386) breaks only BR-DE-17, a warning: no variant.
	{name: "xrechnung-saas-subscription", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE812457300", "CW-2026-12-0042"), variants: []scenarioVariant{
		{name: "charge-reason", about: "a document level charge with neither reason (BT-104) nor reason code (BT-105)",
			edits: []edit{{"<Reason>Einrichtungsgebühr Mandant</Reason><ReasonCode>ABK</ReasonCode>", ""}}, expect: rulesFor("BR-38", "BR-CO-22")},
		{name: "charge-rate", about: "a document level charge in the category S without VAT rate (BT-103)",
			edits: []edit{{"<Amount>250.00</Amount><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>", "<Amount>250.00</Amount><VATCategoryCode>S</VATCategoryCode>"}}, expect: rulesFor("BR-S-07", "BR-S-08")},
		{name: "empty-period", about: "an invoicing period (BG-14) with neither start (BT-73) nor end date (BT-74)",
			edits: []edit{{"<Delivery>\n    <BillingPeriod><StartDate>2027-01-01</StartDate><EndDate>2027-12-31</EndDate></BillingPeriod>", "<Delivery>\n    <BillingPeriod></BillingPeriod>"}}, expect: rulesFor("BR-CO-19", "PEPPOL-EN16931-R008")},
		{name: "no-payment-instructions", about: "an XRechnung without payment instructions (BG-16)",
			edits: []edit{{"<PaymentInstructions>\n    <PaymentMeansCode>58</PaymentMeansCode>\n    <RemittanceInformation>CW-2026-12-0042</RemittanceInformation>\n    <CreditTransfer><AccountIdentifier>DE75512108001245126199</AccountIdentifier><AccountName>Cloudwerk Software GmbH</AccountName><ServiceProviderIdentifier>SOGEDEFFXXX</ServiceProviderIdentifier></CreditTransfer>\n  </PaymentInstructions>\n", ""}}, expect: rulesFor("BR-DE-1"), reject: true},
		{name: "line-allowance-rate", about: "a line allowance whose amount (BT-136) is not its percentage (BT-138) of its base (BT-137)",
			edits: []edit{{"<Allowance><Amount>1152.00</Amount>", "<Allowance><Amount>1150.00</Amount>"}, {"<NetAmount>10368.00</NetAmount>", "<NetAmount>10370.00</NetAmount>"}, {"<LineNetTotal>13018.00</LineNetTotal>", "<LineNetTotal>13020.00</LineNetTotal>"}, {"<TotalWithoutVAT>12920.96</TotalWithoutVAT>", "<TotalWithoutVAT>12922.96</TotalWithoutVAT>"}, {"<TaxableAmount>12920.96</TaxableAmount><VATAmount>2454.98</VATAmount>", "<TaxableAmount>12922.96</TaxableAmount><VATAmount>2455.36</VATAmount>"}, {"<VATTotal>2454.98</VATTotal>", "<VATTotal>2455.36</VATTotal>"}, {"<TotalWithVAT>15375.94</TotalWithVAT>", "<TotalWithVAT>15378.32</TotalWithVAT>"}, {"<AmountDue>15375.94</AmountDue>", "<AmountDue>15378.32</AmountDue>"}}, expect: rulesFor("PEPPOL-EN16931-R040"), reject: true},
		{name: "line-period-outside", about: "the workshop of December 2026 with a line period (BG-26) outside the invoicing period (BG-14) of 2027",
			edits: []edit{{"<NetAmount>1450.00</NetAmount>", "<NetAmount>1450.00</NetAmount>\n    <BillingPeriod><StartDate>2026-12-10</StartDate><EndDate>2026-12-10</EndDate></BillingPeriod>"}}, expect: rulesFor("PEPPOL-EN16931-R110"), reject: true},
	}},
	// Goods as an intra-community supply (K) and their installation under
	// reverse charge (AE) in one invoice. A gross price (BT-148) that is
	// not the net price plus the discount breaks no rule: no variant.
	{name: "machine-supply-austria", cius: zugferdEN16931, key: vatKey("DE293847560", "MB-2026-0731"), variants: []scenarioVariant{
		{name: "seller-vat-prefix", about: "a VAT identifier of the seller (BT-31) without a country code as prefix",
			edits: []edit{{"<VATIdentifier>DE293847560</VATIdentifier>", "<VATIdentifier>293847560</VATIdentifier>"}}, expect: rulesFor("BR-CO-09")},
		{name: "supply-rate", about: "the spare parts of the intra-community supply with a VAT rate of 19 %",
			edits: []edit{{"<NetPrice>420.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>K</VATCategoryCode><VATRate>0</VATRate>", "<NetPrice>420.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>K</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-IC-05")},
		{name: "supply-exemption", about: "an intra-community supply without exemption reason (BT-120) or code (BT-121)",
			edits: []edit{{"<ExemptionReason>Steuerfreie innergemeinschaftliche Lieferung</ExemptionReason><ExemptionReasonCode>VATEX-EU-IC</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-IC-10")},
		{name: "reverse-charge-taxable", about: "a taxable amount in reverse charge (BT-116) that leaves out the travel expenses",
			edits: []edit{{"<TaxableAmount>2920.00</TaxableAmount>", "<TaxableAmount>2280.00</TaxableAmount>"}}, expect: rulesFor("BR-AE-08")},
		{name: "freight-category", about: "the freight charged under reverse charge (AE), but counted in the taxable amount of the supply (K)",
			edits: []edit{{"<Amount>850.00</Amount><VATCategoryCode>K</VATCategoryCode>", "<Amount>850.00</Amount><VATCategoryCode>AE</VATCategoryCode>"}}, expect: rulesFor("BR-AE-08", "BR-IC-08")},
	}},
	// A negative amount due is a refund. VAT cut off instead of rounded
	// (20.10 for 20.1096) breaks no rule of CEN: no variant. Amounts of
	// three decimals that add up break BR-CO-16 in UBL, but not in CII.
	{name: "utility-settlement-refund", cius: zugferdEN16931, key: vatKey("DE147258365", "JA-2026-00481516"), variants: []scenarioVariant{
		{name: "paid-decimals", about: "deposits (BT-113) of three decimals",
			edits: []edit{{"<PaidAmount>1860.00</PaidAmount>", "<PaidAmount>1860.004</PaidAmount>"}, {"<AmountDue>-111.60</AmountDue>", "<AmountDue>-111.604</AmountDue>"}}, expect: map[string][]string{"ubl": {"BR-CO-16", "BR-DEC-16", "BR-DEC-18", "UBL-DT-01"}, "cii": {"BR-DEC-16", "BR-DEC-18"}}},
		{name: "refund-sign", about: "the refund as a positive amount due (BT-115)",
			edits: []edit{{"<AmountDue>-111.60</AmountDue>", "<AmountDue>111.60</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "base-quantity-unit", about: "a base quantity (BT-149) whose unit (BT-150) is of no list",
			edits: []edit{{"<BaseQuantityUnitCode>KWH</BaseQuantityUnitCode>", "<BaseQuantityUnitCode>KWX</BaseQuantityUnitCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-23"}, "cii": {"BR-CL-23", "FX-SCH-A-000612"}}},
		{name: "no-buyer-address", about: "a buyer without country (BT-55)",
			edits: []edit{{"<Line1>Lindenweg 7</Line1><City>Talheim</City><PostCode>74388</PostCode><CountryCode>DE</CountryCode></PostalAddress>", "<Line1>Lindenweg 7</Line1><City>Talheim</City><PostCode>74388</PostCode></PostalAddress>"}}, expect: map[string][]string{"ubl": {"BR-11"}, "cii": {"BR-11", "(structural)", "FX-SCH-A-000422"}}},
	}},
	// Export (G) besides VAT at 19 %, so BT-111 is not zero. A VAT total in
	// the accounting currency with a sign other than the VAT total breaks no
	// rule of CEN: no variant.
	{name: "export-switzerland-chf", cius: zugferdEN16931, key: vatKey("DE357913577", "EXP-CH-2026-0093"), variants: []scenarioVariant{
		{name: "export-rate", about: "an exported line with a VAT rate of 19 %",
			edits: []edit{{"<NetPrice>2150.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>G</VATCategoryCode><VATRate>0</VATRate>", "<NetPrice>2150.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>G</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-G-05")},
		{name: "charge-rate", about: "the packaging of the export charged with a VAT rate of 8.1 %",
			edits: []edit{{"<VATCategoryCode>G</VATCategoryCode><VATRate>0</VATRate><Reason>Exportverpackung", "<VATCategoryCode>G</VATCategoryCode><VATRate>8.1</VATRate><Reason>Exportverpackung"}}, expect: rulesFor("BR-G-07")},
		{name: "export-vat", about: "VAT in the breakdown of the export (BT-117)",
			edits: []edit{{"<TaxableAmount>19880.00</TaxableAmount><VATAmount>0.00</VATAmount>", "<TaxableAmount>19880.00</TaxableAmount><VATAmount>1.00</VATAmount>"}, {"<VATTotal>372.40</VATTotal>", "<VATTotal>373.40</VATTotal>"}, {"<TotalWithVAT>22212.40</TotalWithVAT>", "<TotalWithVAT>22213.40</TotalWithVAT>"}, {"<AmountDue>22212.40</AmountDue>", "<AmountDue>22213.40</AmountDue>"}}, expect: rulesFor("BR-CO-17", "BR-G-09")},
		{name: "no-seller-vat", about: "an export from a seller without VAT identifier (BT-31)",
			edits: []edit{{"<VATIdentifier>DE357913577</VATIdentifier>", ""}}, expect: rulesFor("BR-G-02", "BR-G-04", "BR-S-02")},
	}},
	// Nothing checks the check digit of a GTIN (BT-157): no variant.
	{name: "webshop-online-payment", cius: zugferdEN16931, key: vatKey("DE264815372", "WS-26-118204"), variants: []scenarioVariant{
		{name: "item-name", about: "a line without item name (BT-153)",
			edits: []edit{{"<ItemInformation><Name>Puzzle 1000 Teile, Bamberger Altstadt</Name></ItemInformation>", "<ItemInformation></ItemInformation>"}}, expect: map[string][]string{"ubl": {"BR-25"}, "cii": {"BR-25", "(structural)", "FX-SCH-A-000267"}}},
		{name: "line-unit", about: "a line without unit of measure (BT-130)",
			edits: []edit{{"<Quantity>3</Quantity>\n    <UnitCode>C62</UnitCode>", "<Quantity>3</Quantity>"}}, expect: rulesFor("BR-23")},
		{name: "shipping-split", about: "the share of the shipping at 7 % left out of the taxable amount at 7 %",
			edits: []edit{{"<TaxableAmount>41.23</TaxableAmount><VATAmount>2.89</VATAmount>", "<TaxableAmount>39.24</TaxableAmount><VATAmount>2.75</VATAmount>"}, {"<VATTotal>17.12</VATTotal>", "<VATTotal>16.98</VATTotal>"}, {"<TotalWithVAT>133.26</TotalWithVAT>", "<TotalWithVAT>133.12</TotalWithVAT>"}, {"<PaidAmount>133.26</PaidAmount>", "<PaidAmount>133.12</PaidAmount>"}}, expect: rulesFor("BR-S-08")},
		{name: "charge-decimals", about: "a shipping charge (BT-99) of three decimals",
			edits: []edit{{"<Amount>3.61</Amount>", "<Amount>3.612</Amount>"}}, expect: map[string][]string{"ubl": {"BR-DEC-05", "UBL-DT-01"}, "cii": {"BR-DEC-05"}}},
	}},
	// A credit note in BASIC (CII); the UBL is a plain credit note of
	// EN 16931.
	{name: "zugferd-basic-credit-note", cius: map[string]string{"cii": "ZUGFeRD 2.5.2 BASIC"}, key: vatKey("DE192837463", "GC-GS-2026-0117"), variants: []scenarioVariant{
		{name: "item-attribute", about: "an item attribute (BG-32), which BASIC leaves out",
			edits: []edit{{"<Name>Gartenschere, Bypass</Name>", "<Name>Gartenschere, Bypass</Name><Attribute><Name>Klingenlänge</Name><Value>22 mm</Value></Attribute>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "item-description", about: "an item description (BT-154), which BASIC leaves out",
			edits: []edit{{"<Name>Terrakotta-Topf 30 cm</Name>", "<Name>Terrakotta-Topf 30 cm</Name><Description>frostfest, mit Abzugsloch</Description>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "seller-contact", about: "a seller contact (BG-6), which BASIC leaves out",
			edits: []edit{{"<CountryCode>DE</CountryCode></PostalAddress>\n  </Seller>", "<CountryCode>DE</CountryCode></PostalAddress>\n    <Contact><ContactPoint>Kasse</ContactPoint><Telephone>+49 7261 4040</Telephone></Contact>\n  </Seller>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "account-name", about: "the name of the payment account (BT-85), which BASIC leaves out",
			edits: []edit{{"<AccountIdentifier>DE02600501010002034304</AccountIdentifier>", "<AccountIdentifier>DE02600501010002034304</AccountIdentifier><AccountName>Garten- und Landschaftsbau Kühne</AccountName>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "allowance-total", about: "the restocking fee missing from the sum of allowances (BT-107)",
			edits: []edit{{"<AllowanceTotal>5.00</AllowanceTotal>", "<AllowanceTotal>0.00</AllowanceTotal>"}}, expect: rulesFor("BR-CO-11", "BR-CO-13")},
	}},
	{name: "dutch-identifier-schemes", cius: zugferdEN16931, key: vatKey("NL812345678B01", "2026-NL-004417"), variants: []scenarioVariant{
		{name: "seller-identifier-scheme", about: "a seller identifier (BT-29) of a scheme of no list",
			edits: []edit{{`<Identifier schemeID="0088">8712345000011</Identifier>`, `<Identifier schemeID="0999">8712345000011</Identifier>`}}, expect: map[string][]string{"ubl": {"BR-CL-10"}, "cii": {"BR-CL-10", "FX-SCH-A-000579"}}},
		{name: "item-identifier-scheme", about: "an item standard identifier (BT-157) of a scheme of no list",
			edits: []edit{{`<StandardIdentifier schemeID="0160">8712345000035</StandardIdentifier>`, `<StandardIdentifier schemeID="0999">8712345000035</StandardIdentifier>`}}, expect: map[string][]string{"ubl": {"BR-CL-21"}, "cii": {"BR-CL-21", "FX-SCH-A-000626"}}},
		{name: "classification-scheme", about: "an item classification (BT-158) of a scheme of no list",
			edits: []edit{{`<ClassificationIdentifier schemeID="HS">851671</ClassificationIdentifier>`, `<ClassificationIdentifier schemeID="XX">851671</ClassificationIdentifier>`}}, expect: map[string][]string{"ubl": {"BR-CL-13"}, "cii": {"BR-CL-13", "FX-SCH-A-000297"}}},
		{name: "delivery-country", about: "a delivery address with a country code (BT-80) of no list",
			edits: []edit{{"<PostCode>3511 CE</PostCode><CountryCode>NL</CountryCode>", "<PostCode>3511 CE</PostCode><CountryCode>NX</CountryCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-14"}, "cii": {"BR-CL-14", "FX-SCH-A-000586"}}},
		{name: "seller-vat-check-digit", about: "a VAT identifier of the seller (BT-31) with a wrong check digit",
			edits: []edit{{"<VATIdentifier>NL812345678B01</VATIdentifier>", "<VATIdentifier>NL812345679B01</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	// Default interest is not subject to VAT (O): a seller that writes its
	// VAT identifier on its invoices gives only its tax number here, so the
	// server counts its debit notes under BT-32.
	{name: "debit-note-interest", cius: zugferdEN16931, key: taxKey("26/672/10394", "MZ-2026-0219"), variants: []scenarioVariant{
		{name: "buyer-vat", about: "not subject to VAT, but with the VAT identifier of the buyer (BT-48)",
			edits: []edit{{"<Name>Weingut Hofmann OHG</Name>", "<Name>Weingut Hofmann OHG</Name>\n    <VATIdentifier>DE147258365</VATIdentifier>"}}, expect: rulesFor("BR-O-02", "BR-O-04")},
		{name: "line-rate", about: "the interest not subject to VAT, but with a VAT rate of 0 %",
			edits: []edit{{"<VATInformation><VATCategoryCode>O</VATCategoryCode></VATInformation>", "<VATInformation><VATCategoryCode>O</VATCategoryCode><VATRate>0</VATRate></VATInformation>"}}, expect: rulesFor("BR-O-05")},
		{name: "charge-rate", about: "the dunning fee not subject to VAT, but with a VAT rate of 0 %",
			edits: []edit{{"<VATCategoryCode>O</VATCategoryCode><Reason>", "<VATCategoryCode>O</VATCategoryCode><VATRate>0</VATRate><Reason>"}}, expect: rulesFor("BR-O-07")},
		{name: "exemption", about: "not subject to VAT without exemption reason (BT-120) or code (BT-121)",
			edits: []edit{{"<ExemptionReason>Nicht steuerbarer Schadensersatz</ExemptionReason>", ""}}, expect: rulesFor("BR-O-10")},
		{name: "taxable", about: "a taxable amount (BT-116) that leaves out the dunning fee",
			edits: []edit{{"<TaxableAmount>168.91</TaxableAmount>", "<TaxableAmount>128.91</TaxableAmount>"}}, expect: rulesFor("BR-O-08")},
	}},
	// The Bankgiro number is no IBAN: the CII writes it as ProprietaryID,
	// after the account name.
	{name: "swedish-conference-exempt", cius: zugferdEN16931, key: vatKey("SE556677889901", "KG-260981"), variants: []scenarioVariant{
		{name: "exemption-code", about: "an exemption reason code (BT-121) of no list",
			edits: []edit{{"VATEX-EU-132-1I", "VATEX-EU-132-9Z"}}, expect: map[string][]string{"ubl": {"BR-CL-22"}, "cii": {"BR-CL-22", "FX-SCH-A-000589"}}},
		{name: "exempt-vat", about: "VAT in the breakdown of the exempt course (BT-117)",
			edits: []edit{{"<TaxableAmount>9800.00</TaxableAmount><VATAmount>0.00</VATAmount>", "<TaxableAmount>9800.00</TaxableAmount><VATAmount>2450.00</VATAmount>"}, {"<VATTotal>7450.60</VATTotal>", "<VATTotal>9900.60</VATTotal>"}, {"<TotalWithVAT>59210.60</TotalWithVAT>", "<TotalWithVAT>61660.60</TotalWithVAT>"}, {"<AmountDue>59210.60</AmountDue>", "<AmountDue>61660.60</AmountDue>"}}, expect: rulesFor("BR-CO-17", "BR-E-09")},
		{name: "seller-vat-suffix", about: "a Swedish VAT identifier (BT-31) without the suffix 01",
			edits: []edit{{"<VATIdentifier>SE556677889901</VATIdentifier>", "<VATIdentifier>SE5566778899</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-1")},
		{name: "rate-of-line", about: "the wine at 12 % in a breakdown that counts it at 25 %",
			edits: []edit{{"<NetPrice>310.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>25</VATRate>", "<NetPrice>310.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>12</VATRate>"}}, expect: rulesFor("BR-S-08")},
	}},
	{name: "xrechnung-final-construction", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE135792460", "SR-2026-0312"), variants: []scenarioVariant{
		{name: "paid-amount", about: "the payments of both partial invoices (BT-113) 9.00 higher, the amount due (BT-115) unchanged",
			edits: []edit{{"<PaidAmount>113645.00</PaidAmount>", "<PaidAmount>113654.00</PaidAmount>"}}, expect: rulesFor("BR-CO-16")},
		{name: "allowance-reason", about: "the allowance of the contract without reason (BT-97) or reason code (BT-98)",
			edits: []edit{{"<Reason>Nachlass laut Bauvertrag</Reason><ReasonCode>95</ReasonCode>", ""}}, expect: rulesFor("BR-33", "BR-CO-21")},
		{name: "buyer-reference", about: "an XRechnung without the Leitweg-ID as buyer reference (BT-10)",
			edits: []edit{{"<BuyerReference>08115000-HB-2026-017</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
		{name: "vat-total", about: "the VAT total (BT-110) without rounding to cents, 21431.8784",
			edits: []edit{{"<VATTotal>21431.88</VATTotal>", "<VATTotal>21431.8784</VATTotal>"}}, expect: map[string][]string{"ubl": {"BR-CO-14", "UBL-DT-01"}, "cii": {"BR-CO-14", "BR-DEC-13"}}},
	}},
	{name: "belgian-clearing", cius: zugferdEN16931, key: vatKey("BE0123456749", "VF/2026/11/0418"), variants: []scenarioVariant{
		{name: "payment-means-code", about: "a payment means code (BT-81) of no list instead of clearing",
			edits: []edit{{"<PaymentMeansCode>97</PaymentMeansCode>", "<PaymentMeansCode>100</PaymentMeansCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-16"}, "cii": {"BR-CL-16", "FX-SCH-A-000609"}}},
		{name: "charge-rate", about: "the delivery costs without VAT rate (BT-103)",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>21</VATRate><Reason>Leveringskosten</Reason>", "<VATCategoryCode>S</VATCategoryCode><Reason>Leveringskosten</Reason>"}}, expect: rulesFor("BR-S-07", "BR-S-08")},
		{name: "breakdown-missing", about: "no VAT breakdown for 6 %, its VAT left in the VAT total",
			edits: []edit{{"<VATBreakdown><TaxableAmount>250.50</TaxableAmount><VATAmount>15.03</VATAmount><VATCategoryCode>S</VATCategoryCode><VATRate>6</VATRate></VATBreakdown>", ""}}, expect: rulesFor("BR-CO-14")},
		{name: "line-allowance-reason", about: "the volume discount on the wine without reason (BT-139) or reason code (BT-140)",
			edits: []edit{{"<Reason>Volumekorting</Reason><ReasonCode>95</ReasonCode>", ""}}, expect: rulesFor("BR-42", "BR-CO-23")},
	}},
	{name: "export-credit-note-gbp", cius: zugferdEN16931, key: vatKey("DE258046918", "GS-UK-2026-0014"), variants: []scenarioVariant{
		{name: "buyer-country", about: "the buyer's country as UK, which is no ISO 3166 code",
			edits: []edit{{"<PostCode>LS1 4AB</PostCode><CountryCode>GB</CountryCode>", "<PostCode>LS1 4AB</PostCode><CountryCode>UK</CountryCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-14"}, "cii": {"BR-CL-14", "FX-SCH-A-000568"}}},
		{name: "seller-vat", about: "an export from a seller with only its tax number (BT-32), no VAT identifier (BT-31)",
			edits: []edit{{"<VATIdentifier>DE258046918</VATIdentifier>", ""}}, expect: rulesFor("BR-G-02", "BR-G-04")},
		{name: "charge-standard", about: "the return freight at 19 % (S) in a credit note without a breakdown for it",
			edits: []edit{{"<VATCategoryCode>G</VATCategoryCode><VATRate>0</VATRate><Reason>Return freight refunded</Reason>", "<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate><Reason>Return freight refunded</Reason>"}}, expect: rulesFor("BR-G-08", "BR-S-01")},
	}},
	// BASIC is a profile of CII only, see zugferd-basic-hotel.
	{name: "zugferd-basic-craftsman", cius: map[string]string{"cii": "ZUGFeRD 2.5.2 BASIC"}, key: taxKey("21/815/08150", "2026-0587"), variants: []scenarioVariant{
		{name: "item-attribute", about: "an item attribute (BG-32), which BASIC leaves out",
			edits: []edit{{"<Name>Thermostatventil</Name>", "<Name>Thermostatventil</Name><Attribute><Name>Anschluss</Name><Value>M30 x 1,5</Value></Attribute>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "seller-item-id", about: "the seller's item identifier (BT-155), which BASIC leaves out",
			edits: []edit{{"<Name>Thermostatventil</Name>", "<Name>Thermostatventil</Name><SellerIdentifier>TV-200</SellerIdentifier>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "account-name", about: "the name of the payment account (BT-85), which BASIC leaves out",
			edits: []edit{{"<AccountIdentifier>DE75512108001245126199</AccountIdentifier>", "<AccountIdentifier>DE75512108001245126199</AccountIdentifier><AccountName>Sanitär Hoffmann e.K.</AccountName>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "seller-tax-number", about: "a seller with neither tax number (BT-32) nor VAT identifier",
			edits: []edit{{"<TaxRegistrationIdentifier>21/815/08150</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-S-02", "BR-S-03")},
		{name: "allowance-total", about: "a sum of allowances (BT-107) that is not the goodwill allowance",
			edits: []edit{{"<AllowanceTotal>10.00</AllowanceTotal>", "<AllowanceTotal>12.00</AllowanceTotal>"}}, expect: rulesFor("BR-CO-11", "BR-CO-13")},
	}},
	{name: "austria-garden-centre", cius: zugferdEN16931, key: vatKey("ATU76543215", "RE-2026-11-0233"), variants: []scenarioVariant{
		{name: "vat-amount", about: "the VAT at 13 % (BT-117) 2.00 too high and the totals with it",
			edits: []edit{{"<VATAmount>18.42</VATAmount>", "<VATAmount>20.42</VATAmount>"}, {"<VATTotal>41.20</VATTotal>", "<VATTotal>43.20</VATTotal>"}, {"<TotalWithVAT>331.00</TotalWithVAT>", "<TotalWithVAT>333.00</TotalWithVAT>"}, {"<AmountDue>331.00</AmountDue>", "<AmountDue>333.00</AmountDue>"}}, expect: rulesFor("BR-CO-17", "BR-S-09")},
		{name: "charge-total", about: "a sum of charges (BT-108) that is not the delivery charge",
			edits: []edit{{"<ChargeTotal>9.90</ChargeTotal>", "<ChargeTotal>9.00</ChargeTotal>"}}, expect: rulesFor("BR-CO-12", "BR-CO-13")},
		{name: "seller-vat-check", about: "an Austrian VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>ATU76543215</VATIdentifier>", "<VATIdentifier>ATU76543216</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	// Five VAT categories in one invoice. CEN checks the VAT of a category
	// within one unit of the document currency (BR-S-09), so 502.26 instead
	// of 502.265 rounded half up breaks no rule, and outside Peppol nothing
	// checks that an allowance is its percentage of its base: neither is a
	// variant.
	{name: "trade-fair-five-categories", cius: zugferdEN16931, key: vatKey("DE555666771", "MB-2026-11-0412"), variants: []scenarioVariant{
		{name: "ic-exemption", about: "the intra-community supply without exemption reason or code",
			edits: []edit{{"<ExemptionReason>Steuerfreie innergemeinschaftliche Lieferung</ExemptionReason><ExemptionReasonCode>VATEX-EU-IC</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-IC-10")},
		{name: "buyer-vat", about: "the Austrian buyer without VAT identifier (BT-48)",
			edits: []edit{{"<VATIdentifier>ATU12345675</VATIdentifier>", ""}}, expect: rulesFor("BR-AE-02", "BR-AE-03", "BR-IC-02")},
		{name: "exempt-breakdown", about: "no breakdown for the exempt insurance (E)",
			edits: []edit{{"<VATBreakdown><TaxableAmount>310.00</TaxableAmount><VATAmount>0.00</VATAmount><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate><ExemptionReason>Steuerfrei nach § 4 Nr. 10 Buchst. a UStG</ExemptionReason></VATBreakdown>", ""}}, expect: rulesFor("BR-E-01")},
		{name: "export-rate", about: "the exported brochures at 19 %",
			edits: []edit{{"<VATInformation><VATCategoryCode>G</VATCategoryCode><VATRate>0</VATRate>", "<VATInformation><VATCategoryCode>G</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-G-05")},
		{name: "reverse-charge-vat", about: "VAT charged in the breakdown of the reverse charge",
			edits: []edit{{"<VATAmount>0.00</VATAmount><VATCategoryCode>AE</VATCategoryCode>", "<VATAmount>1485.88</VATAmount><VATCategoryCode>AE</VATCategoryCode>"}}, expect: rulesFor("BR-AE-09", "BR-CO-14", "BR-CO-17")},
		{name: "delivery-country", about: "the delivery address without country, which the intra-community supply needs",
			edits: []edit{{"<City>Wien</City><PostCode>1160</PostCode><CountryCode>AT</CountryCode>", "<City>Wien</City><PostCode>1160</PostCode>"}}, expect: map[string][]string{"ubl": {"BR-57", "BR-IC-12"}, "cii": {"BR-57", "BR-IC-12", "(structural)", "FX-SCH-A-000455"}}},
	}},
	// A credit note for three invoices. Cutting the VAT at 7 % off at the
	// cent (120.90) breaks no rule, see trade-fair-five-categories.
	{name: "xrechnung-collective-credit-note", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: taxKey("25/200/12345", "FL-GS-2026-0009"), variants: []scenarioVariant{
		// An empty number of the preceding invoice (BT-25) breaks BR-55 of
		// CEN only in CII, which tests for text; in UBL only the rule of
		// Peppol against empty elements breaks, so the verdict is reject.
		{name: "preceding-reference", about: "a preceding invoice (BG-3) with an issue date but an empty number (BT-25)",
			edits:  []edit{{"<PrecedingDocument><Reference>FL-2026-10-133</Reference>", "<PrecedingDocument><Reference></Reference>"}},
			expect: rulesFor("BR-55", "PEPPOL-EN16931-R008"), only: "cii"},
		{name: "preceding-reference", about: "a preceding invoice (BG-3) with an issue date but an empty number (BT-25)",
			edits:  []edit{{"<PrecedingDocument><Reference>FL-2026-10-133</Reference>", "<PrecedingDocument><Reference></Reference>"}},
			expect: rulesFor("PEPPOL-EN16931-R008"), only: "ubl", reject: true},
		{name: "invoicing-period", about: "an invoicing period (BG-14) that ends before it starts",
			edits: []edit{{"<BillingPeriod><StartDate>2026-08-01</StartDate><EndDate>2026-10-31</EndDate></BillingPeriod>\n  </Delivery>", "<BillingPeriod><StartDate>2026-10-31</StartDate><EndDate>2026-08-01</EndDate></BillingPeriod>\n  </Delivery>"}},
			// The lines now lie outside the period: rules of Peppol that
			// XRechnung takes over.
			expect: rulesFor("BR-29", "PEPPOL-EN16931-R110", "PEPPOL-EN16931-R111")},
		{name: "seller-tax-number", about: "a seller with neither tax number (BT-32) nor VAT identifier (BT-31)",
			edits: []edit{{"<TaxRegistrationIdentifier>25/200/12345</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-DE-16", "BR-S-02")},
		{name: "buyer-electronic-address", about: "an XRechnung without the electronic address of the buyer (BT-49)",
			edits: []edit{{`<ElectronicAddress schemeID="0204">03241000-SCHULE-07</ElectronicAddress>`, ""}}, expect: rulesFor("PEPPOL-EN16931-R010"), reject: true},
	}},
	// A corrected invoice (384) without the invoice it corrects breaks only
	// BR-DE-26, a warning of XRechnung: no variant.
	{name: "xrechnung-corrected-hotel-card", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE607080900", "HO-2026-1102-K"), variants: []scenarioVariant{
		{name: "card-and-transfer", about: "a card payment that also names an account for a credit transfer",
			edits: []edit{{"<PaymentCard>", "<CreditTransfer><AccountIdentifier>DE02100500000024290661</AccountIdentifier></CreditTransfer><PaymentCard>"}}, expect: rulesFor("BR-DE-24-b"), reject: true},
		{name: "transfer-with-card", about: "a SEPA credit transfer (58) with the data of a card instead of an account",
			edits: []edit{{"<PaymentMeansCode>48</PaymentMeansCode>", "<PaymentMeansCode>58</PaymentMeansCode>"}}, expect: map[string][]string{"ubl": {"BR-61", "BR-DE-23-a", "BR-DE-23-b"}, "cii": {"BR-DE-23-a", "BR-DE-23-b", "CII-SR-470"}}},
		{name: "direct-debit-without-mandate", about: "a SEPA direct debit (59) with the data of a card instead of a mandate",
			edits: []edit{{"<PaymentMeansCode>48</PaymentMeansCode>", "<PaymentMeansCode>59</PaymentMeansCode>"}}, expect: rulesFor("BR-DE-25-a", "BR-DE-25-b", "PEPPOL-EN16931-R061"), reject: true},
		{name: "attachment-mime", about: "an attachment as a ZIP archive, which EN 16931 does not allow",
			edits: []edit{{`mimeCode="image/png"`, `mimeCode="application/zip"`}}, expect: rulesFor("BR-CL-24")},
		{name: "paid-amount", about: "a card payment of the total of the first invoice, so the amount due is negative but given as zero",
			edits: []edit{{"<PaidAmount>6541.11</PaidAmount>", "<PaidAmount>7061.07</PaidAmount>"}}, expect: rulesFor("BR-CO-16")},
	}},
	{name: "xrechnung-canteen-corrected", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE293571041", "KB-2026-11-0417-K"), variants: []scenarioVariant{
		{name: "no-preceding", about: "a corrected invoice (384) that does not name the invoice it corrects (BG-3)",
			edits: []edit{{"<PrecedingDocument><Reference>KB-2026-11-0417</Reference><IssueDate>2026-11-21</IssueDate></PrecedingDocument>", ""}}, expect: rulesFor("BR-DE-26"), warn: true},
		{name: "debit-note", about: "the correction sent as a debit note (383), a type XRechnung does not list",
			edits: []edit{{"<DocumentTypeCode>384</DocumentTypeCode>", "<DocumentTypeCode>383</DocumentTypeCode>"}}, expect: rulesFor("BR-DE-17"), warn: true},
		{name: "telephone", about: "a telephone number of the seller's contact (BT-42) without digits",
			edits: []edit{{"<Telephone>+49 228 9930 1170</Telephone>", "<Telephone>Zentrale</Telephone>"}}, expect: rulesFor("BR-DE-27"), warn: true},
		{name: "line-charge", about: "the staff line's net amount (BT-131) without its line charge, the totals with it",
			edits: []edit{{"<NetAmount>1417.50</NetAmount>", "<NetAmount>1323.00</NetAmount>"}}, expect: rulesFor("BR-CO-10", "BR-S-08")},
		{name: "gross-price", about: "a gross price (BT-148) minus the price discount (BT-147) that is not the net price (BT-146)",
			edits: []edit{{"<PriceDiscount>1.10</PriceDiscount>", "<PriceDiscount>1.20</PriceDiscount>"}}, expect: rulesFor("PEPPOL-EN16931-R046"), reject: true},
		{name: "iban", about: "a SEPA credit transfer to an IBAN with a wrong check digit and a seller contact without digits",
			edits: []edit{{"<AccountIdentifier>DE02120300000000202051</AccountIdentifier>", "<AccountIdentifier>DE02120300000000202052</AccountIdentifier>"}, {"<Telephone>+49 228 9930 1170</Telephone>", "<Telephone>Zentrale</Telephone>"}}, expect: rulesFor("BR-DE-19", "BR-DE-27"), warn: true},
		{name: "email", about: "an e-mail address of the seller's contact (BT-43) with (at) instead of @",
			edits: []edit{{"<Email>abrechnung@kantine-rheinaue.example</Email>", "<Email>abrechnung(at)kantine-rheinaue.example</Email>"}}, expect: rulesFor("BR-DE-28"), warn: true},
	}},
	{name: "french-wholesale-cheque", cius: zugferdEN16931, key: vatKey("FR96418732053", "F2026-004871"), variants: []scenarioVariant{
		{name: "amount-due", about: "the amount due (BT-115) without the deposit paid with the order (BT-113)",
			edits: []edit{{"<AmountDue>759.68</AmountDue>", "<AmountDue>1059.68</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "allowance-rate", about: "the loyalty discount on the document without its VAT rate (BT-96)",
			edits: []edit{{"<VATRate>5.5</VATRate><Reason>Remise fidélité", "<Reason>Remise fidélité"}}, expect: rulesFor("BR-S-06", "BR-S-08")},
		{name: "press-taxable", about: "the newspaper at 2.1 % in the breakdown at the price of one copy too much (BT-116)",
			edits: []edit{{"<TaxableAmount>33.80</TaxableAmount>", "<TaxableAmount>35.10</TaxableAmount>"}}, expect: rulesFor("BR-S-08")},
		{name: "seller-vat-check", about: "a French VAT identifier (BT-31) whose key does not match the SIREN",
			edits: []edit{{"<VATIdentifier>FR96418732053</VATIdentifier>", "<VATIdentifier>FR69418732053</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	{name: "croatian-hotel-team-event", cius: zugferdEN16931, key: vatKey("HR58301749263", "412-2-1"), variants: []scenarioVariant{
		{name: "currency-hrk", about: "the invoice in kuna (HRK), which the code list of CEN no longer has since Croatia took the euro",
			edits:  []edit{{"<DocumentCurrencyCode>EUR</DocumentCurrencyCode>", "<DocumentCurrencyCode>HRK</DocumentCurrencyCode>"}},
			expect: map[string][]string{"ubl": {"BR-CL-03", "BR-CL-04"}, "cii": {"BR-CL-03", "BR-CL-04", "FX-SCH-A-000595", "FX-SCH-A-000606"}}},
		{name: "seller-vat-check", about: "an OIB in the seller's VAT identifier (BT-31) with a wrong check digit",
			edits: []edit{{"<VATIdentifier>HR58301749263</VATIdentifier>", "<VATIdentifier>HR58301749264</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "book-rate", about: "the guidebooks at 13 % in the line, the breakdown unchanged",
			edits: []edit{{"<VATRate>5</VATRate></VATInformation>", "<VATRate>13</VATRate></VATInformation>"}}, expect: rulesFor("BR-S-08")},
		{name: "period", about: "an invoicing period (BG-14) that ends before it starts",
			edits: []edit{{"<StartDate>2026-10-12</StartDate><EndDate>2026-10-15</EndDate>", "<StartDate>2026-10-15</StartDate><EndDate>2026-10-12</EndDate>"}}, expect: rulesFor("BR-29")},
		{name: "amount-due", about: "the amount due (BT-115) without the deposit paid on booking (BT-113)",
			edits: []edit{{"<AmountDue>4130.88</AmountDue>", "<AmountDue>5130.88</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
	}},
	{name: "romanian-mill-cereals-reverse-charge", cius: zugferdEN16931, key: vatKey("RO18472634", "MS-2026-001938"), variants: []scenarioVariant{
		{name: "buyer-vat", about: "the domestic reverse charge for the wheat without the buyer's VAT identifier (BT-48)",
			edits: []edit{{"<VATIdentifier>RO30519841</VATIdentifier>", ""}}, expect: rulesFor("BR-AE-02")},
		{name: "seller-vat-check", about: "a Romanian VAT identifier of the seller (BT-31) with a wrong check digit",
			edits: []edit{{"<VATIdentifier>RO18472634</VATIdentifier>", "<VATIdentifier>RO18472635</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "grain-vat", about: "VAT of 21 % on the wheat in the reverse charge breakdown (BT-117), the VAT total without it",
			edits: []edit{{"<VATAmount>0.00</VATAmount><VATCategoryCode>AE</VATCategoryCode>", "<VATAmount>781.20</VATAmount><VATCategoryCode>AE</VATCategoryCode>"}}, expect: rulesFor("BR-AE-09", "BR-CO-14", "BR-CO-17")},
		{name: "flour-rate", about: "the wholemeal flour at 21 % in the line, the breakdown unchanged",
			edits: []edit{{"<NetPrice>3.40</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>11</VATRate>", "<NetPrice>3.40</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>21</VATRate>"}}, expect: rulesFor("BR-S-08")},
	}},
	// xrechnung-collective-credit-note once more, written differently and
	// without XRechnung: the same key once normalised, see server/measure.
	{name: "resend-tax-number", cius: zugferdEN16931, key: taxKey("25 / 200 / 12345", "fl-gs-2026-0009")},
	// The VAT total in the accounting currency (BT-111) without its
	// currency (BT-6) has a currency of no list (BR-CL-03): the mappings
	// write the empty code.
	{name: "czech-eur-vat-in-czk", cius: zugferdEN16931, key: vatKey("CZ27082156", "2026110187"), variants: []scenarioVariant{
		{name: "accounting-currency", about: "the VAT total in koruna (BT-111) without the accounting currency (BT-6)",
			edits: []edit{{"<TaxCurrencyCode>CZK</TaxCurrencyCode>", ""}}, expect: rulesFor("BR-CL-03")},
		// In CII the two VAT totals in euros cannot be told apart: the one
		// meant in the accounting currency counts as a second VAT total.
		{name: "same-currency", about: "the accounting currency (BT-6) the same as the document currency",
			edits: []edit{{"<TaxCurrencyCode>CZK</TaxCurrencyCode>", "<TaxCurrencyCode>EUR</TaxCurrencyCode>"}}, expect: map[string][]string{"ubl": {"BR-CO-15"}, "cii": {"BR-53", "BR-CO-14", "BR-CO-15", "FX-SCH-A-000042", "FX-SCH-A-000192"}}},
		{name: "tax-point-code", about: "both the date of the taxable supply (BT-7) and a code for it (BT-8)",
			edits: []edit{{"<TaxPointDate>2026-11-16</TaxPointDate>", "<TaxPointDate>2026-11-16</TaxPointDate><TaxPointDateCode>3</TaxPointDateCode>"}}, expect: rulesFor("BR-CO-03")},
		{name: "zero-rated-rate", about: "the books in the category Z at 12 %",
			edits: []edit{{"<VATInformation><VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate>", "<VATInformation><VATCategoryCode>Z</VATCategoryCode><VATRate>12</VATRate>"}}, expect: rulesFor("BR-Z-05")},
		{name: "seller-vat-check", about: "a Czech VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>CZ27082156</VATIdentifier>", "<VATIdentifier>CZ27082157</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	// Goods to Northern Ireland are an intra-community supply (K) to a
	// buyer with an XI number. No rule ties K to the prefix of the buyer's
	// VAT identifier, so a GB number instead of XI is no variant.
	{name: "northern-ireland-goods", cius: zugferdEN16931, key: vatKey("DE441333223", "HT-2026-04471"), variants: []scenarioVariant{
		{name: "buyer-vat-check", about: "a VAT identifier of Northern Ireland with a wrong check number",
			edits: []edit{{"<VATIdentifier>XI384201763</VATIdentifier>", "<VATIdentifier>XI384201764</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "charge-rate", about: "the freight in the category K at 19 %",
			edits: []edit{{"<VATCategoryCode>K</VATCategoryCode><VATRate>0</VATRate><Reason>Freight", "<VATCategoryCode>K</VATCategoryCode><VATRate>19</VATRate><Reason>Freight"}}, expect: rulesFor("BR-IC-07")},
		{name: "no-buyer-vat", about: "the buyer without VAT identifier",
			edits: []edit{{"<VATIdentifier>XI384201763</VATIdentifier>", ""}}, expect: rulesFor("BR-IC-02", "BR-IC-04")},
	}},
	{name: "carpenter-instalments", cius: zugferdEN16931, key: vatKey("DE817263547", "TS-2026-0388"), variants: []scenarioVariant{
		{name: "rounding-sign", about: "the rounding amount (BT-114) with the wrong sign",
			edits: []edit{{"<RoundingAmount>-0.01</RoundingAmount>", "<RoundingAmount>0.01</RoundingAmount>"}}, expect: rulesFor("BR-CO-16")},
		{name: "instalments-missing", about: "an amount due (BT-115) that does not deduct the second instalment",
			edits: []edit{{"<PaidAmount>3500.00</PaidAmount>", "<PaidAmount>1500.00</PaidAmount>"}}, expect: rulesFor("BR-CO-16")},
		{name: "charge-reason", about: "a document level charge with neither reason (BT-104) nor reason code (BT-105)",
			edits: []edit{{"<Reason>Kleinmaterial und Befestigung</Reason><ReasonCode>ABK</ReasonCode>", ""}}, expect: rulesFor("BR-38", "BR-CO-22")},
		// CEN does not check a line net amount against quantity, price
		// and line allowances (Peppol does), only the sums it enters.
		{name: "line-net-amount", about: "the boards with the line net amount (BT-131) before the line allowance",
			edits: []edit{{"<NetAmount>2367.55</NetAmount>", "<NetAmount>2492.16</NetAmount>"}}, expect: rulesFor("BR-CO-10", "BR-S-08")},
		{name: "charge-reason-code", about: "a document level charge with a reason code of the allowances",
			edits: []edit{{"<ReasonCode>ABK</ReasonCode>", "<ReasonCode>95</ReasonCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-20"}, "cii": {"BR-CL-20", "FX-SCH-A-000604"}}},
	}},
	// The creditor identifier (BT-90) of a direct debit with a payee goes
	// to the payee in UBL (cac:PayeeParty with the scheme SEPA).
	{name: "xrechnung-heat-direct-debit-payee", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE334455664", "WV-2026-10-55102"), variants: []scenarioVariant{
		{name: "creditor-identifier", about: "a direct debit without the creditor identifier (BT-90) of the payee",
			edits: []edit{{"<CreditorIdentifier>DE47ZZZ00000123456</CreditorIdentifier>", ""}}, expect: rulesFor("BR-DE-30"), reject: true},
		{name: "debited-account", about: "a direct debit without the debited account (BT-91)",
			edits: []edit{{"<DebitedAccountIdentifier>DE23213522400000123456</DebitedAccountIdentifier>", ""}}, expect: rulesFor("BR-DE-31"), reject: true},
		{name: "delivery-post-code", about: "a delivery address without post code (BT-78)",
			edits: []edit{{"<City>Scharbeutz</City><PostCode>23684</PostCode>", "<City>Scharbeutz</City>"}}, expect: rulesFor("BR-DE-11"), reject: true},
		{name: "delivery-city", about: "a delivery address without city (BT-77)",
			edits: []edit{{"<City>Scharbeutz</City><PostCode>23684</PostCode>", "<PostCode>23684</PostCode>"}}, expect: rulesFor("BR-DE-10"), reject: true},
	}},
	{name: "wine-free-goods", cius: zugferdEN16931, key: vatKey("DE515253540", "WH-26-11-0731"), variants: []scenarioVariant{
		{name: "negative-price", about: "the sample bottles at a negative net price (BT-146)",
			edits: []edit{{"<NetPrice>0.00</NetPrice>", "<NetPrice>-1.00</NetPrice>"}}, expect: rulesFor("BR-27")},
		{name: "allowance-amount", about: "the discount in kind without amount (BT-136), given only as 100 % of its base",
			edits: []edit{{"<Allowance><Amount>58.80</Amount>", "<Allowance>"}}, expect: map[string][]string{"ubl": {"BR-41"}, "cii": {"BR-41", "(structural)", "FX-SCH-A-000544"}}},
		{name: "line-net-total", about: "a sum of the line net amounts (BT-106) that still counts the discount in kind",
			edits: []edit{{"<LineNetTotal>650.16</LineNetTotal>", "<LineNetTotal>708.96</LineNetTotal>"}}, expect: rulesFor("BR-CO-10", "BR-CO-13")},
	}},
	// A self-billed credit note (261) is a CreditNote in UBL, as every code
	// CEN allows only there (see TestUBLCreditNoteCodes). The exemption
	// code of another category (VATEX-EU-IC for AE) breaks no rule: no
	// variant.
	{name: "scrap-self-billed-credit-note", cius: zugferdEN16931, key: vatKey("DE626364652", "GS-SCHROTT-2026-1187"), variants: []scenarioVariant{
		{name: "exemption", about: "reverse charge without exemption reason or code",
			edits: []edit{{"<ExemptionReason>Steuerschuldnerschaft des Leistungsempfängers (§ 13b Abs. 2 Nr. 7 UStG)</ExemptionReason><ExemptionReasonCode>VATEX-EU-AE</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-AE-10")},
		{name: "seller-vat", about: "a seller without VAT identifier or tax number under reverse charge",
			edits: []edit{{"<VATIdentifier>DE626364652</VATIdentifier>", ""}}, expect: rulesFor("BR-AE-02")},
	}},
	{name: "commercial-rent-option", cius: zugferdEN16931, key: taxKey("143/215/50039", "M-2026-12-0042"), variants: []scenarioVariant{
		{name: "line-period-empty", about: "a line period (BG-26) with neither start nor end",
			edits: []edit{{"<BillingPeriod><StartDate>2026-12-01</StartDate></BillingPeriod>", "<BillingPeriod></BillingPeriod>"}}, expect: rulesFor("BR-CO-20")},
		{name: "invoicing-period-empty", about: "an invoicing period (BG-14) with neither start nor end",
			edits: []edit{{"<BillingPeriod><StartDate>2026-12-01</StartDate><EndDate>2026-12-31</EndDate></BillingPeriod>", "<BillingPeriod></BillingPeriod>"}}, expect: rulesFor("BR-CO-19")},
		{name: "seller-tax-number", about: "a landlord with neither tax number nor VAT identifier",
			edits: []edit{{"<TaxRegistrationIdentifier>143/215/50039</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-E-02", "BR-S-02")},
		{name: "seller-register", about: "a landlord with only its tax number, without the entry in the register (BT-30)",
			edits: []edit{{"<LegalRegistrationIdentifier>GsR 2318</LegalRegistrationIdentifier>", ""}}, expect: rulesFor("BR-CO-26")},
	}},
	{name: "xrechnung-austrian-consultant", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("ATU24680245", "2026-AT-0917"), variants: []scenarioVariant{
		{name: "seller-post-code", about: "an XRechnung without the post code of the seller (BT-38)",
			edits: []edit{{"<City>Wien</City><PostCode>1020</PostCode>", "<City>Wien</City>"}}, expect: rulesFor("BR-DE-4"), reject: true},
		{name: "seller-vat-check", about: "an Austrian VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>ATU24680245</VATIdentifier>", "<VATIdentifier>ATU24680246</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "allowance-category", about: "the framework discount at 19 % (S), for which there is no breakdown",
			edits: []edit{{"<VATCategoryCode>AE</VATCategoryCode><VATRate>0</VATRate><Reason>Rahmenvertragsrabatt</Reason>", "<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate><Reason>Rahmenvertragsrabatt</Reason>"}}, expect: rulesFor("BR-AE-08", "BR-S-01")},
	}},
	{name: "solar-installer-many-lines", cius: zugferdEN16931, key: vatKey("DE246813573", "SOL-2026-0733"), variants: []scenarioVariant{
		{name: "zero-rated-vat", about: "VAT in the breakdown of the zero rate (Z), not in the VAT total",
			edits: []edit{{"<VATAmount>0.00</VATAmount><VATCategoryCode>Z</VATCategoryCode>", "<VATAmount>100.00</VATAmount><VATCategoryCode>Z</VATCategoryCode>"}}, expect: rulesFor("BR-CO-14", "BR-CO-17", "BR-Z-09")},
		{name: "zero-rated-allowance-rate", about: "the package discount on the zero rated lines with a VAT rate of 7 %",
			edits: []edit{{"<VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate><Reason>Paketrabatt", "<VATCategoryCode>Z</VATCategoryCode><VATRate>7</VATRate><Reason>Paketrabatt"}}, expect: rulesFor("BR-Z-06")},
		{name: "zero-rated-breakdown", about: "zero rated lines without a breakdown of the zero rate",
			edits: []edit{{"<VATBreakdown><TaxableAmount>14836.52</TaxableAmount><VATAmount>0.00</VATAmount><VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate></VATBreakdown>", ""}}, expect: rulesFor("BR-Z-01")},
		{name: "allowance-total", about: "an allowance total (BT-107) without the voucher of 50.00",
			edits: []edit{{"<AllowanceTotal>352.79</AllowanceTotal>", "<AllowanceTotal>302.79</AllowanceTotal>"}}, expect: rulesFor("BR-CO-11", "BR-CO-13")},
		{name: "rounding", about: "a rounding amount (BT-114) one cent off the amount due",
			edits: []edit{{"<RoundingAmount>-0.28</RoundingAmount>", "<RoundingAmount>-0.29</RoundingAmount>"}}, expect: rulesFor("BR-CO-16")},
		{name: "second-account", about: "the second of two accounts for the credit transfer without its IBAN (BT-84)",
			edits: []edit{{"<AccountIdentifier>DE12500105170648489890</AccountIdentifier>", ""}}, expect: map[string][]string{"ubl": {"BR-50"}, "cii": {"BR-50", "BR-61", "CII-SR-470"}}},
		{name: "external-reference", about: "the external installation report without its reference (BT-122)",
			edits: []edit{{"<Reference>IP-2026-118</Reference>", ""}}, expect: map[string][]string{"ubl": {"BR-52"}, "cii": {"BR-52", "FX-SCH-A-000563"}}},
		{name: "attachment-filename", about: "the embedded data sheet without its file name",
			edits: []edit{{` filename="datenblatt-wechselrichter.pdf"`, ""}}, expect: map[string][]string{"ubl": {"UBL-DT-07"}, "cii": {"(structural)", "CII-DT-106", "FX-SCH-A-000286"}}},
		{name: "charge-total", about: "a charge total (BT-108) with the digits of the freight turned round",
			edits: []edit{{"<ChargeTotal>79.00</ChargeTotal>", "<ChargeTotal>97.00</ChargeTotal>"}}, expect: rulesFor("BR-CO-12", "BR-CO-13")},
		{name: "freight-rate", about: "the freight in the standard rate (S) with a VAT rate of 0",
			edits: []edit{{"<Amount>79.00</Amount><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>", "<Amount>79.00</Amount><VATCategoryCode>S</VATCategoryCode><VATRate>0</VATRate>"}}, expect: rulesFor("BR-S-07", "BR-S-08")},
		{name: "negative-price", about: "the inverter with a negative net price (BT-146)",
			edits: []edit{{"<NetPrice>1849.00</NetPrice>", "<NetPrice>-1849.00</NetPrice>"}}, expect: rulesFor("BR-27")},
		{name: "exempt-breakdown", about: "an exempt line without the breakdown of the category E",
			edits: []edit{{"<VATBreakdown><TaxableAmount>149.00</TaxableAmount><VATAmount>0.00</VATAmount><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate><ExemptionReason>Steuerfrei nach § 4 Nr. 10 Buchst. a UStG</ExemptionReason></VATBreakdown>", ""}}, expect: rulesFor("BR-E-01")},
		// Without due date (BT-9) and payment terms (BT-20) the amount due
		// breaks BR-CO-25, which CEN does not report (see cenLaxer): no
		// variant.
	}},
	{name: "solar-credit-note", cius: zugferdEN16931, key: vatKey("DE246813573", "SOL-GS-2026-0041"), variants: []scenarioVariant{
		{name: "zero-rated-base", about: "the breakdown of the zero rate without the share of the package discount",
			edits: []edit{{"<TaxableAmount>353.59</TaxableAmount>", "<TaxableAmount>360.81</TaxableAmount>"}}, expect: rulesFor("BR-Z-08")},
		{name: "allowance-rate", about: "the share of the package discount at the zero rate with no VAT rate",
			edits: []edit{{"<VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate><Reason>Anteil", "<VATCategoryCode>Z</VATCategoryCode><Reason>Anteil"}}, expect: rulesFor("BR-Z-06")},
	}},
	{name: "xrechnung-university-lab-supplies", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE135724680", "LV-2026-48213"), variants: []scenarioVariant{
		{name: "seller-contact-point", about: "an XRechnung without the contact point of the seller (BT-41)",
			edits: []edit{{"<ContactPoint>Vertrieb Hochschulen</ContactPoint>", ""}}, expect: rulesFor("BR-DE-5"), reject: true},
		{name: "seller-contact", about: "an XRechnung without the contact of the seller (BG-6)",
			edits: []edit{{"<Contact><ContactPoint>Vertrieb Hochschulen</ContactPoint><Telephone>+49 7851 99 3300</Telephone><Email>hochschulen@laborversand-or.example</Email></Contact>", ""}}, expect: rulesFor("BR-DE-2"), reject: true},
		{name: "buyer-city", about: "an XRechnung without the city of the buyer (BT-52)",
			edits: []edit{{"<Line1>Universitätsring 1</Line1><City>Freiburg im Breisgau</City>", "<Line1>Universitätsring 1</Line1>"}}, expect: rulesFor("BR-DE-8"), reject: true},
		{name: "breakdown-rate", about: "the breakdown of the reduced rate without its VAT rate (BT-119)",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate></VATBreakdown>", "<VATCategoryCode>S</VATCategoryCode></VATBreakdown>"}}, expect: rulesFor("BR-48", "BR-CO-17", "BR-DE-14", "BR-S-09")},
		// A type code XRechnung does not list (BR-DE-17) is a warning only:
		// no variant.
		{name: "card-besides-transfer", about: "a SEPA credit transfer with a payment card (BG-18) besides the account",
			edits: []edit{{"</CreditTransfer>", "</CreditTransfer><PaymentCard><PrimaryAccountNumber>4711</PrimaryAccountNumber><HolderName>Universität am Oberrhein</HolderName></PaymentCard>"}}, expect: rulesFor("BR-DE-23-b"), reject: true},
		{name: "direct-debit-code", about: "the code of a SEPA direct debit (59) with the account of a credit transfer and no mandate",
			edits: []edit{{"<PaymentMeansCode>58</PaymentMeansCode>", "<PaymentMeansCode>59</PaymentMeansCode>"}}, expect: rulesFor("BR-DE-25-a", "BR-DE-25-b", "PEPPOL-EN16931-R061"), reject: true},
	}},
	{name: "xrechnung-cleaning-skonto-tiers", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: taxKey("35/118/40921", "GW-2026-11-0118"), variants: []scenarioVariant{
		{name: "skonto-percent", about: "the second tier of the cash discount with a percentage without decimals",
			edits: []edit{{"#PROZENT=2.00#", "#PROZENT=2#"}}, expect: rulesFor("BR-DE-18"), reject: true},
		{name: "skonto-basis", about: "a base amount of the cash discount with a comma as decimal separator",
			edits: []edit{{"#PROZENT=2.00#", "#PROZENT=2.00#BASISBETRAG=3590,62#"}}, expect: rulesFor("BR-DE-18"), reject: true},
		{name: "no-tax-number", about: "a seller at 19 % with neither VAT identifier nor tax number",
			edits: []edit{{"<TaxRegistrationIdentifier>35/118/40921</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-DE-16", "BR-S-02")},
		{name: "credit-line-amount", about: "the credit line with a positive net amount (BT-131) though its quantity is negative",
			edits: []edit{{"<NetAmount>-92.35</NetAmount>", "<NetAmount>92.35</NetAmount>"}}, expect: rulesFor("BR-CO-10", "BR-S-08")},
		{name: "line-period-end", about: "the special cleaning with a period that ends after the invoicing period (BG-14)",
			edits: []edit{{"<StartDate>2026-11-20</StartDate><EndDate>2026-11-21</EndDate>", "<StartDate>2026-11-29</StartDate><EndDate>2026-12-02</EndDate>"}}, expect: rulesFor("PEPPOL-EN16931-R111"), reject: true},
	}},
	{name: "export-norway-hydraulics", cius: zugferdEN16931, key: vatKey("DE294817367", "HX-2026-11-0207"), variants: []scenarioVariant{
		{name: "allowance-rate", about: "the loyalty allowance in G at the Norwegian rate of 25 %",
			edits: []edit{{"<VATCategoryCode>G</VATCategoryCode><VATRate>0</VATRate><Reason>Treuerabatt", "<VATCategoryCode>G</VATCategoryCode><VATRate>25</VATRate><Reason>Treuerabatt"}}, expect: rulesFor("BR-G-06")},
		{name: "no-breakdown", about: "an export without any VAT breakdown (BG-23)",
			edits: []edit{{"<VATBreakdown><TaxableAmount>7683.52</TaxableAmount><VATAmount>0.00</VATAmount><VATCategoryCode>G</VATCategoryCode><VATRate>0</VATRate><ExemptionReason>Steuerfreie Ausfuhrlieferung nach § 4 Nr. 1 Buchst. a UStG</ExemptionReason><ExemptionReasonCode>VATEX-EU-G</ExemptionReasonCode></VATBreakdown>", ""}}, expect: map[string][]string{"ubl": {"BR-CO-18", "BR-G-01"}, "cii": {"BR-CO-18", "BR-G-01", "(structural)", "FX-SCH-A-000173"}}},
		{name: "seller-vat", about: "an export from a seller without VAT identifier (BT-31), only a register number",
			edits: []edit{{"<VATIdentifier>DE294817367</VATIdentifier>", ""}}, expect: rulesFor("BR-G-02", "BR-G-03", "BR-G-04")},
		// UBL-DT-01 limits every amount of UBL to two decimals as well.
		{name: "allowance-decimals", about: "the document level allowance (BT-92) written with three decimals",
			edits: []edit{{"<Amount>149.51</Amount>", "<Amount>149.510</Amount>"}}, expect: map[string][]string{"ubl": {"BR-DEC-01", "UBL-DT-01"}, "cii": {"BR-DEC-01"}}},
		{name: "allowance-base-decimals", about: "the base amount of the document level allowance (BT-93) with three decimals",
			edits: []edit{{"<Amount>149.51</Amount><BaseAmount>7475.65</BaseAmount>", "<Amount>149.51</Amount><BaseAmount>7475.650</BaseAmount>"}}, expect: map[string][]string{"ubl": {"BR-DEC-02", "UBL-DT-01"}, "cii": {"BR-DEC-02"}}},
		{name: "charge-base-decimals", about: "the base amount of the insurance charge (BT-100) with three decimals",
			edits: []edit{{"<Amount>37.38</Amount><BaseAmount>7475.65</BaseAmount>", "<Amount>37.38</Amount><BaseAmount>7475.650</BaseAmount>"}}, expect: map[string][]string{"ubl": {"BR-DEC-06", "UBL-DT-01"}, "cii": {"BR-DEC-06"}}},
		{name: "allowance-total-decimals", about: "the sum of allowances (BT-107) with three decimals",
			edits: []edit{{"<AllowanceTotal>149.51</AllowanceTotal>", "<AllowanceTotal>149.510</AllowanceTotal>"}}, expect: map[string][]string{"ubl": {"BR-DEC-10", "UBL-DT-01"}, "cii": {"BR-DEC-10"}}},
		{name: "charge-total-decimals", about: "the sum of charges (BT-108) with three decimals",
			edits: []edit{{"<ChargeTotal>357.38</ChargeTotal>", "<ChargeTotal>357.380</ChargeTotal>"}}, expect: map[string][]string{"ubl": {"BR-DEC-11", "UBL-DT-01"}, "cii": {"BR-DEC-11"}}},
		{name: "line-allowance-base-decimals", about: "the base amount of the line allowance (BT-137) with three decimals",
			edits: []edit{{"<BaseAmount>5472.00</BaseAmount>", "<BaseAmount>5472.000</BaseAmount>"}}, expect: map[string][]string{"ubl": {"BR-DEC-25", "UBL-DT-01"}, "cii": {"BR-DEC-25"}}},
		{name: "line-charge-decimals", about: "the cutting charge of the hoses (BT-141) with three decimals",
			edits: []edit{{"<Amount>39.20</Amount>", "<Amount>39.200</Amount>"}}, expect: map[string][]string{"ubl": {"BR-DEC-27", "UBL-DT-01"}, "cii": {"BR-DEC-27"}}},
		{name: "line-charge-base-decimals", about: "the base amount of the cutting charge (BT-142) with three decimals",
			edits: []edit{{"<BaseAmount>1960.00</BaseAmount>", "<BaseAmount>1960.000</BaseAmount>"}}, expect: map[string][]string{"ubl": {"BR-DEC-28", "UBL-DT-01"}, "cii": {"BR-DEC-28"}}},
		{name: "note-subject", about: "a note with a subject code (BT-21) of no list",
			edits: []edit{{"<SubjectCode>AAI</SubjectCode>", "<SubjectCode>EXP</SubjectCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-08"}, "cii": {"BR-CL-08", "FX-SCH-A-000553"}}},
	}},
	// The club has only a tax number (BT-32): the server counts it by that.
	{name: "club-membership-fees", cius: zugferdEN16931, key: taxKey("232/141/08815", "BSG-2027-004"), variants: []scenarioVariant{
		{name: "allowance-rate", about: "the group allowance not subject to VAT with a VAT rate of 0 %",
			edits: []edit{{"<VATCategoryCode>O</VATCategoryCode><Reason>Gruppenrabatt", "<VATCategoryCode>O</VATCategoryCode><VATRate>0</VATRate><Reason>Gruppenrabatt"}}, expect: rulesFor("BR-O-06")},
		{name: "seller-vat", about: "not subject to VAT, but a seller with VAT identifier besides the tax number",
			edits: []edit{{"<TaxRegistrationIdentifier>232/141/08815</TaxRegistrationIdentifier>", "<VATIdentifier>DE294817367</VATIdentifier><TaxRegistrationIdentifier>232/141/08815</TaxRegistrationIdentifier>"}}, expect: rulesFor("BR-O-02", "BR-O-03", "BR-O-04")},
		{name: "breakdown-vat", about: "VAT of 19 % in the breakdown of a category not subject to VAT, the VAT total (BT-110) unchanged",
			edits: []edit{{"<TaxableAmount>1749.00</TaxableAmount><VATAmount>0.00</VATAmount>", "<TaxableAmount>1749.00</TaxableAmount><VATAmount>332.31</VATAmount>"}}, expect: rulesFor("BR-CO-14", "BR-CO-17", "BR-O-09")},
		{name: "no-breakdown", about: "no VAT breakdown (BG-23) for the fees not subject to VAT",
			edits: []edit{{"<VATBreakdown><TaxableAmount>1749.00</TaxableAmount><VATAmount>0.00</VATAmount><VATCategoryCode>O</VATCategoryCode><ExemptionReason>Nicht steuerbar, Mitgliedsbeiträge im ideellen Bereich</ExemptionReason><ExemptionReasonCode>VATEX-EU-O</ExemptionReasonCode></VATBreakdown>", ""}}, // The CII Schematron of CEN checks BR-O-01 only from the breakdown
			// to the lines, so without breakdown it never fires.
			expect: map[string][]string{"ubl": {"BR-CO-18", "BR-O-01"}, "cii": {"BR-CO-18", "(structural)", "FX-SCH-A-000173"}}},
		{name: "charge-amount", about: "the admission fees as a charge without amount (BT-99)",
			edits: []edit{{"<DocumentCharge><Amount>75.00</Amount>", "<DocumentCharge>"}}, expect: map[string][]string{"ubl": {"BR-36", "BR-CO-12", "BR-O-08"}, "cii": {"BR-36", "BR-CO-12", "BR-O-08", "(structural)", "FX-SCH-A-000478"}}},
		{name: "seller-name", about: "a seller without name (BT-27)",
			edits: []edit{{"<Name>TSV Lindenau 1898 e. V.</Name>", ""}}, expect: map[string][]string{"ubl": {"BR-06"}, "cii": {"BR-06", "FX-SCH-A-000409"}}},
		{name: "buyer-address", about: "a buyer without postal address (BG-8)",
			edits: []edit{{"<PostalAddress><Line1>Naumburger Straße 44</Line1><City>Leipzig</City><PostCode>04229</PostCode><CountryCode>DE</CountryCode></PostalAddress>", ""}}, expect: map[string][]string{"ubl": {"BR-10"}, "cii": {"BR-10", "BR-11", "FX-SCH-A-000419"}}},
	}},
	{name: "xrechnung-occupational-physician", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: taxKey("203/250/61147", "AM-2026-1031"), variants: []scenarioVariant{
		{name: "allowance-rate", about: "the framework allowance on the exempt services with a VAT rate of 7 %",
			edits: []edit{{"<VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate><Reason>Nachlass", "<VATCategoryCode>E</VATCategoryCode><VATRate>7</VATRate><Reason>Nachlass"}}, expect: rulesFor("BR-E-06")},
		{name: "charge-rate", about: "the exempt travel charge with a VAT rate of 19 %",
			edits: []edit{{"<VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate><Reason>Anfahrt", "<VATCategoryCode>E</VATCategoryCode><VATRate>19</VATRate><Reason>Anfahrt"}}, expect: rulesFor("BR-E-07")},
		{name: "no-tax-number", about: "a seller with neither tax number (BT-32) nor VAT identifier",
			edits: []edit{{"<TaxRegistrationIdentifier>203/250/61147</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-E-02", "BR-E-03", "BR-E-04", "BR-S-02", "BR-S-04", "BR-DE-16")},
		{name: "standard-exemption", about: "the breakdown at 19 % with an exemption reason (BT-120)",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate></VATBreakdown>", "<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate><ExemptionReason>Gutachten ohne therapeutisches Ziel</ExemptionReason></VATBreakdown>"}}, expect: rulesFor("BR-S-10")},
		{name: "standard-line-rate", about: "the expert opinions as standard rated with a VAT rate of 0 %",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate></VATInformation>", "<VATCategoryCode>S</VATCategoryCode><VATRate>0</VATRate></VATInformation>"}}, expect: rulesFor("BR-S-05", "BR-S-08")},
		{name: "seller-address-scheme", about: "an electronic address of the seller (BT-34) without scheme",
			edits: []edit{{`<ElectronicAddress schemeID="EM">abrechnung`, `<ElectronicAddress>abrechnung`}}, expect: rulesFor("BR-62")},
		{name: "charge-category", about: "the writing fee without VAT category (BT-102)",
			edits: []edit{{"<Amount>25.00</Amount><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>", "<Amount>25.00</Amount><VATRate>19</VATRate>"}}, expect: rulesFor("BR-37", "BR-S-08")},
		{name: "breakdown-taxable", about: "the breakdown at 19 % without taxable amount (BT-116)",
			edits: []edit{{"<TaxableAmount>505.00</TaxableAmount>", ""}}, expect: rulesFor("BR-45", "BR-CO-17", "BR-S-08", "BR-S-09")},
		{name: "breakdown-category", about: "the breakdown at 19 % without VAT category (BT-118)",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate></VATBreakdown>", "<VATRate>19</VATRate></VATBreakdown>"}}, expect: rulesFor("BR-47", "BR-S-01")},
	}},
	{name: "intra-community-brewery-tanks", cius: zugferdEN16931, key: vatKey("DE173640529", "BT-2026-0614"), variants: []scenarioVariant{
		{name: "allowance-rate", about: "the trade fair allowance in K at the Danish rate of 25 %",
			edits: []edit{{"<VATCategoryCode>K</VATCategoryCode><VATRate>0</VATRate><Reason>Messerabatt", "<VATCategoryCode>K</VATCategoryCode><VATRate>25</VATRate><Reason>Messerabatt"}}, expect: rulesFor("BR-IC-06")},
		{name: "travel-rate", about: "the travel costs under reverse charge with a VAT rate of 19 %",
			edits: []edit{{"<VATCategoryCode>AE</VATCategoryCode><VATRate>0</VATRate><Reason>Reisekosten", "<VATCategoryCode>AE</VATCategoryCode><VATRate>19</VATRate><Reason>Reisekosten"}}, expect: rulesFor("BR-AE-07")},
		{name: "seller-vat", about: "a seller without VAT identifier (BT-31), only a register number",
			edits: []edit{{"<VATIdentifier>DE173640529</VATIdentifier>", ""}}, expect: rulesFor("BR-AE-02", "BR-AE-04", "BR-IC-02", "BR-IC-03", "BR-IC-04")},
		{name: "no-ic-breakdown", about: "no breakdown of the category K",
			edits: []edit{{"<VATBreakdown><TaxableAmount>21002.90</TaxableAmount><VATAmount>0.00</VATAmount><VATCategoryCode>K</VATCategoryCode><VATRate>0</VATRate><ExemptionReason>Steuerfreie innergemeinschaftliche Lieferung</ExemptionReason><ExemptionReasonCode>VATEX-EU-IC</ExemptionReasonCode></VATBreakdown>", ""}}, expect: rulesFor("BR-IC-01")},
		// UBL-DT-01 limits every amount of UBL to two decimals as well.
		{name: "total-decimals", about: "the total without VAT (BT-109) with three decimals",
			edits: []edit{{"<TotalWithoutVAT>23607.90</TotalWithoutVAT>", "<TotalWithoutVAT>23607.900</TotalWithoutVAT>"}}, expect: map[string][]string{"ubl": {"BR-DEC-12", "UBL-DT-01"}, "cii": {"BR-DEC-12"}}},
		{name: "total-with-vat-decimals", about: "the total with VAT (BT-112) with three decimals",
			edits: []edit{{"<TotalWithVAT>23607.90</TotalWithVAT>", "<TotalWithVAT>23607.900</TotalWithVAT>"}}, expect: map[string][]string{"ubl": {"BR-DEC-14", "UBL-DT-01"}, "cii": {"BR-DEC-14"}}},
		{name: "taxable-decimals", about: "the taxable amount of K (BT-116) with three decimals",
			edits: []edit{{"<TaxableAmount>21002.90</TaxableAmount>", "<TaxableAmount>21002.900</TaxableAmount>"}}, expect: map[string][]string{"ubl": {"BR-DEC-19", "UBL-DT-01"}, "cii": {"BR-DEC-19"}}},
		{name: "vat-amount-decimals", about: "the VAT amount of AE (BT-117) with three decimals",
			edits: []edit{{"<TaxableAmount>2605.00</TaxableAmount><VATAmount>0.00</VATAmount>", "<TaxableAmount>2605.00</TaxableAmount><VATAmount>0.000</VATAmount>"}}, expect: map[string][]string{"ubl": {"BR-DEC-20", "UBL-DT-01"}, "cii": {"BR-DEC-20"}}},
		{name: "line-allowance-decimals", about: "the line allowance (BT-136) with three decimals",
			edits: []edit{{"<Amount>507.00</Amount>", "<Amount>507.000</Amount>"}}, expect: map[string][]string{"ubl": {"BR-DEC-24", "UBL-DT-01"}, "cii": {"BR-DEC-24"}}},
		{name: "no-ae-breakdown", about: "no breakdown of the category AE",
			edits: []edit{{"<VATBreakdown><TaxableAmount>2605.00</TaxableAmount><VATAmount>0.00</VATAmount><VATCategoryCode>AE</VATCategoryCode><VATRate>0</VATRate><ExemptionReason>Steuerschuldnerschaft des Leistungsempfängers</ExemptionReason><ExemptionReasonCode>VATEX-EU-AE</ExemptionReasonCode></VATBreakdown>", ""}}, expect: rulesFor("BR-AE-01")},
	}},
	{name: "balcony-solar-cash", cius: zugferdEN16931, key: vatKey("DE265358974", "K3-2026-118734"), variants: []scenarioVariant{
		{name: "delivery-rate", about: "the delivery in Z with a VAT rate of 19 %",
			edits: []edit{{"<VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate><Reason>Lieferung", "<VATCategoryCode>Z</VATCategoryCode><VATRate>19</VATRate><Reason>Lieferung"}}, expect: rulesFor("BR-Z-07")},
		{name: "seller-vat", about: "a seller without VAT identifier (BT-31), only a register number",
			edits: []edit{{"<VATIdentifier>DE265358974</VATIdentifier>", ""}}, expect: rulesFor("BR-S-02", "BR-Z-02", "BR-Z-03", "BR-Z-04")},
		{name: "rounding-decimals", about: "the rounding amount (BT-114) with three decimals",
			edits: []edit{{"<RoundingAmount>0.02</RoundingAmount>", "<RoundingAmount>0.020</RoundingAmount>"}}, expect: map[string][]string{"ubl": {"BR-DEC-17", "UBL-DT-01"}, "cii": {"BR-DEC-17"}}},
		{name: "buyer-name", about: "a buyer without name (BT-44)",
			edits: []edit{{"<Name>Jonas Feldmann</Name>", ""}}, expect: map[string][]string{"ubl": {"BR-07"}, "cii": {"BR-07", "FX-SCH-A-000030"}}},
		{name: "seller-address", about: "a seller without postal address (BG-5)",
			edits: []edit{{"<PostalAddress><Line1>Sonnhaldenstraße 7</Line1><City>Freiburg im Breisgau</City><PostCode>79104</PostCode><CountryCode>DE</CountryCode></PostalAddress>", ""}}, expect: map[string][]string{"ubl": {"BR-08"}, "cii": {"BR-08", "BR-09", "FX-SCH-A-000032"}}},
		{name: "payment-means", about: "payment instructions (BG-16) with a payment means text (BT-82), but no code (BT-81)",
			// The mappings keep the element of the code for its text: an
			// empty code is a code of no list.
			edits: []edit{{"<PaymentMeansCode>10</PaymentMeansCode>", ""}}, expect: rulesFor("BR-CL-16")},
		// The mappings write the element of the code for any payment
		// instructions, so BR-49 cannot be broken from a BillingDocument:
		// no variant.
		{name: "total-without-vat", about: "totals without the total without VAT (BT-109)",
			edits: []edit{{"<TotalWithoutVAT>570.18</TotalWithoutVAT>", ""}}, expect: map[string][]string{"ubl": {"BR-13", "BR-CO-13", "BR-CO-15"}, "cii": {"BR-13", "BR-CO-13", "BR-CO-15", "(structural)", "FX-SCH-A-000041"}}},
		{name: "total-with-vat", about: "totals without the total with VAT (BT-112)",
			edits: []edit{{"<TotalWithVAT>578.23</TotalWithVAT>", ""}}, expect: map[string][]string{"ubl": {"BR-14", "BR-CO-15", "BR-CO-16"}, "cii": {"BR-14", "BR-CO-15", "BR-CO-16", "(structural)", "FX-SCH-A-000043"}}},
		// A line without quantity keeps an empty quantity element in UBL,
		// which CEN does not report and only the UBL schema would (see
		// EN16931_UBL_SCHEMA_DIR): no variant.
		{name: "line-net-amount", about: "a line without net amount (BT-131)",
			edits: []edit{{"<NetAmount>69.80</NetAmount>", ""}}, expect: map[string][]string{"ubl": {"BR-24", "BR-CO-10", "BR-Z-08"}, "cii": {"BR-24", "BR-CO-10", "BR-Z-08", "(structural)", "FX-SCH-A-000279"}}},
		{name: "tax-point-code", about: "a tax point date code (BT-8) of no list",
			edits: []edit{{"<DocumentCurrencyCode>EUR</DocumentCurrencyCode>", "<DocumentCurrencyCode>EUR</DocumentCurrencyCode><TaxPointDateCode>7</TaxPointDateCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-06"}, "cii": {"BR-CL-06", "FX-SCH-A-000588"}}},
	}},
	// Issued after 14 November 2026, the invoice is checked by CEN 1.3.17,
	// which names the rules of IGIC BR-IG instead of BR-AF. Its CII
	// Schematron checks the category L under the ids of IPSI (BR-IP), and
	// the copy of CEN in the Schematron of ZUGFeRD still says BR-AF, so CII
	// reports both. Both still want an IGIC rate above zero in a line
	// (BR-AF-05, BR-IP-05), so the scenario has no line at 0 %.
	{name: "canary-restaurant-supplies", cius: zugferdEN16931, key: vatKey("ESB38541272", "TF-A-2026-01874"), variants: []scenarioVariant{
		{name: "line-rate", about: "the olive oil with a negative IGIC rate",
			edits: []edit{{"<VATCategoryCode>L</VATCategoryCode><VATRate>3</VATRate></VATInformation>\n    <ItemInformation><Name>Aceite", "<VATCategoryCode>L</VATCategoryCode><VATRate>-3</VATRate></VATInformation>\n    <ItemInformation><Name>Aceite"}}, expect: map[string][]string{"ubl": {"BR-IG-05", "BR-IG-08"}, "cii": {"BR-AF-05", "BR-IP-05"}}},
		{name: "allowance-rate", about: "the promotional allowance with a negative IGIC rate",
			edits: []edit{{"<VATRate>7</VATRate><Reason>Descuento", "<VATRate>-7</VATRate><Reason>Descuento"}}, expect: map[string][]string{"ubl": {"BR-IG-06", "BR-IG-08"}, "cii": {"BR-AF-06", "BR-IP-06"}}},
		{name: "charge-rate", about: "the delivery charge with a negative IGIC rate",
			edits: []edit{{"<VATRate>7</VATRate><Reason>Transporte", "<VATRate>-7</VATRate><Reason>Transporte"}}, expect: map[string][]string{"ubl": {"BR-IG-07", "BR-IG-08"}, "cii": {"BR-AF-07", "BR-IP-07"}}},
		{name: "seller-vat", about: "IGIC from a seller without VAT identifier (BT-31), only a register entry",
			edits: []edit{{"<VATIdentifier>ESB38541272</VATIdentifier>", ""}}, expect: map[string][]string{"ubl": {"BR-IG-02", "BR-IG-03", "BR-IG-04"}, "cii": {"BR-AF-02", "BR-AF-03", "BR-AF-04", "BR-IP-02", "BR-IP-03", "BR-IP-04"}}},
		{name: "breakdown-vat", about: "the IGIC at 7 % in the breakdown (BT-117) 9.00 too high, the totals following it",
			edits: []edit{{"<VATAmount>167.16</VATAmount>", "<VATAmount>176.16</VATAmount>"}, {"<VATTotal>173.89</VATTotal>", "<VATTotal>182.89</VATTotal>"}, {"<TotalWithVAT>2786.29</TotalWithVAT>", "<TotalWithVAT>2795.29</TotalWithVAT>"}, {"<AmountDue>2786.29</AmountDue>", "<AmountDue>2795.29</AmountDue>"}}, // In CII only the Schematron of ZUGFeRD reports BR-CO-17 and no
			// Schematron BR-AF-09 (see canary-islands).
			expect: rulesFor("BR-CO-17", "BR-IG-09"), only: "ubl"},
		{name: "breakdown-exemption", about: "the IGIC breakdown at 3 % with an exemption reason (BT-120)",
			edits: []edit{{"<VATCategoryCode>L</VATCategoryCode><VATRate>3</VATRate></VATBreakdown>", "<VATCategoryCode>L</VATCategoryCode><VATRate>3</VATRate><ExemptionReason>Tipo reducido</ExemptionReason></VATBreakdown>"}}, expect: map[string][]string{"ubl": {"BR-IG-10"}, "cii": {"BR-AF-10", "BR-IP-10"}}},
		{name: "line-identifier", about: "a line without identifier (BT-126)",
			edits: []edit{{"<LineIdentifier>3</LineIdentifier>", ""}}, expect: map[string][]string{"ubl": {"BR-21"}, "cii": {"BR-21", "(structural)", "FX-SCH-A-000266"}}},
		{name: "net-price", about: "a line without net price (BT-146)",
			edits: []edit{{"<PriceDetails><NetPrice>6.85</NetPrice></PriceDetails>", ""}}, expect: map[string][]string{"ubl": {"BR-26", "BR-27"}, "cii": {"BR-26", "BR-27", "(structural)", "FX-SCH-A-000268"}}},
		{name: "line-net-total", about: "totals without the sum of the line net amounts (BT-106)",
			edits: []edit{{"<LineNetTotal>2574.40</LineNetTotal>", ""}}, expect: map[string][]string{"ubl": {"BR-12", "BR-CO-10", "BR-CO-13"}, "cii": {"BR-12", "BR-CO-10", "BR-CO-13", "(structural)", "FX-SCH-A-000189"}}},
		{name: "amount-due", about: "totals without the amount due (BT-115)",
			edits: []edit{{"<AmountDue>2786.29</AmountDue>", ""}}, expect: map[string][]string{"ubl": {"BR-15", "BR-CO-16"}, "cii": {"BR-15", "BR-CO-16", "(structural)", "FX-SCH-A-000044"}}},
		{name: "allowance-amount", about: "a document level allowance without amount (BT-92)",
			edits: []edit{{"<Amount>47.00</Amount>", ""}}, expect: map[string][]string{"ubl": {"BR-31", "BR-CO-11", "BR-IG-08"}, "cii": {"BR-31", "BR-CO-11", "(structural)", "FX-SCH-A-000184"}}},
		{name: "igic-breakdown", about: "the breakdowns of IGIC given as the category S",
			edits: []edit{{"<VATCategoryCode>L</VATCategoryCode><VATRate>7</VATRate></VATBreakdown>", "<VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate></VATBreakdown>"}, {"<VATCategoryCode>L</VATCategoryCode><VATRate>3</VATRate></VATBreakdown>", "<VATCategoryCode>S</VATCategoryCode><VATRate>3</VATRate></VATBreakdown>"}},
			// The CII Schematron of CEN checks BR-IG-01 (as BR-IP-01) and
			// BR-S-01 only from the breakdown to the lines, so it misses
			// the lines in L without a breakdown of L.
			expect: map[string][]string{"ubl": {"BR-IG-01", "BR-S-01", "BR-S-08"}, "cii": {"BR-S-08"}}},
	}},
	{name: "melilla-air-conditioning", cius: zugferdEN16931, key: vatKey("ESB52917366", "ML-2026-0391"), variants: []scenarioVariant{
		{name: "allowance-rate", about: "the discount on the units with a negative IPSI rate",
			edits: []edit{{"<VATRate>10</VATRate><Reason>Descuento", "<VATRate>-10</VATRate><Reason>Descuento"}}, expect: map[string][]string{"ubl": {"BR-AG-06", "BR-AG-08"}, "cii": {"BR-AG-06"}}},
		{name: "charge-rate", about: "the travel charge with a negative IPSI rate",
			edits: []edit{{"<VATRate>4</VATRate><Reason>Desplazamiento", "<VATRate>-4</VATRate><Reason>Desplazamiento"}}, expect: map[string][]string{"ubl": {"BR-AG-07", "BR-AG-08"}, "cii": {"BR-AG-07"}}},
		{name: "seller-vat", about: "IPSI from a seller without VAT identifier (BT-31), only a register entry",
			edits: []edit{{"<VATIdentifier>ESB52917366</VATIdentifier>", ""}}, expect: rulesFor("BR-AG-02", "BR-AG-03", "BR-AG-04")},
		{name: "breakdown-vat", about: "the IPSI at 10 % in the breakdown (BT-117) 10.00 too high, the totals following it",
			edits: []edit{{"<VATAmount>176.70</VATAmount>", "<VATAmount>186.70</VATAmount>"}, {"<VATTotal>196.14</VATTotal>", "<VATTotal>206.14</VATTotal>"}, {"<TotalWithVAT>2449.14</TotalWithVAT>", "<TotalWithVAT>2459.14</TotalWithVAT>"}, {"<AmountDue>2449.14</AmountDue>", "<AmountDue>2459.14</AmountDue>"}}, // In CII only the Schematron of ZUGFeRD reports BR-CO-17 and no
			// Schematron BR-AG-09 (see canary-islands).
			expect: rulesFor("BR-AG-09", "BR-CO-17"), only: "ubl"},
		{name: "breakdown-exemption", about: "the IPSI breakdown at 4 % with an exemption reason (BT-120)",
			edits: []edit{{"<VATCategoryCode>M</VATCategoryCode><VATRate>4</VATRate></VATBreakdown>", "<VATCategoryCode>M</VATCategoryCode><VATRate>4</VATRate><ExemptionReason>Tipo reducido</ExemptionReason></VATBreakdown>"}}, expect: rulesFor("BR-AG-10")},
		{name: "no-breakdown", about: "no VAT breakdown (BG-23) at all, the VAT total (BT-110) unchanged",
			edits: []edit{{"<VATBreakdown><TaxableAmount>1767.00</TaxableAmount><VATAmount>176.70</VATAmount><VATCategoryCode>M</VATCategoryCode><VATRate>10</VATRate></VATBreakdown>", ""}, {"<VATBreakdown><TaxableAmount>486.00</TaxableAmount><VATAmount>19.44</VATAmount><VATCategoryCode>M</VATCategoryCode><VATRate>4</VATRate></VATBreakdown>", ""}}, // The CII Schematron of CEN checks BR-AG-01 only from the
			// breakdown to the lines (see club-membership-fees).
			expect: map[string][]string{"ubl": {"BR-AG-01", "BR-CO-18"}, "cii": {"BR-CO-14", "BR-CO-18", "(structural)", "FX-SCH-A-000173"}}},
	}},
	// The extension of XRechnung for the Clean Vehicles Directive (CVD)
	// classifies a vehicle by the scheme CVD, which is not in UNTDID 7143,
	// so CEN reports BR-CL-13 for it: this scenario stays without it.
	{name: "xrechnung-electric-bus-tender", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE294817367", "EB-2026-00071"), variants: []scenarioVariant{
		{name: "external-location", about: "an external document (BT-124) whose URL has no scheme",
			edits: []edit{{"<ExternalLocation>https://elektrobus-sued.example/", "<ExternalLocation>elektrobus-sued.example/"}}, expect: rulesFor("BR-TMP-2"), reject: true},
		{name: "classification-scheme", about: "the bus classified by the scheme CVD of the Clean Vehicles Directive, which UNTDID 7143 does not list",
			edits: []edit{{"<SellerIdentifier>EB12-2026</SellerIdentifier>", `<SellerIdentifier>EB12-2026</SellerIdentifier><ClassificationIdentifier schemeID="CVD">M3</ClassificationIdentifier>`}}, expect: rulesFor("BR-CL-13")},
	}},
	// Seven VAT breakdowns in one invoice, with allowances and charges on
	// lines and on the document and a VAT amount rounded half up.
	{name: "forwarder-seven-categories", cius: zugferdEN16931, key: vatKey("DE246813573", "HL-2026-10-0912"), variants: []scenarioVariant{
		{name: "zero-rated-reason", about: "the zero rated breakdown (Z) with an exemption reason",
			edits: []edit{{"<VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate></VATBreakdown>", "<VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate><ExemptionReason>Nullsatz</ExemptionReason></VATBreakdown>"}}, expect: rulesFor("BR-Z-10")},
		{name: "charge-rate", about: "the document level charge in S at a VAT rate of 0, so it also falls out of the breakdown at 19 %",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate><Reason>Verwaltungspauschale", "<VATCategoryCode>S</VATCategoryCode><VATRate>0</VATRate><Reason>Verwaltungspauschale"}}, expect: rulesFor("BR-S-07", "BR-S-08")},
		{name: "seller-tax-number-only", about: "the seller with its tax number (BT-32) only, which the intra-community supply and the export do not allow (reverse charge does)",
			edits: []edit{{"<VATIdentifier>DE246813573</VATIdentifier>", ""}}, expect: rulesFor("BR-G-02", "BR-IC-02")},
		{name: "category-code", about: "the handbook in a VAT category of UNCL 5305 that EN 16931 does not allow (H)",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate></VATInformation>", "<VATCategoryCode>H</VATCategoryCode><VATRate>7</VATRate></VATInformation>"}, {"<VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate></VATBreakdown>", "<VATCategoryCode>H</VATCategoryCode><VATRate>7</VATRate></VATBreakdown>"}}, // In CII the code of the breakdown is reported as BR-CL-18 as
			// well, and FeRD checks both codes against its own list.
			expect: map[string][]string{"ubl": {"BR-CL-17", "BR-CL-18"}, "cii": {"BR-CL-18", "FX-SCH-A-000587", "FX-SCH-A-000619"}}},
	}},
	// Deposits and returned empties as lines with negative quantities, and
	// a direct debit of what the cash payment left.
	{name: "beverage-wholesale-empties", cius: zugferdEN16931, key: vatKey("DE415926530", "GH-2026-11-03318"), variants: []scenarioVariant{
		{name: "deposit-rate", about: "the deposit on milk bottles at 19 % instead of the 7 % of the milk, with the breakdown unchanged",
			edits: []edit{{"<VATRate>7</VATRate></VATInformation>\n    <ItemInformation><Name>Pfand Milchflasche", "<VATRate>19</VATRate></VATInformation>\n    <ItemInformation><Name>Pfand Milchflasche"}}, expect: rulesFor("BR-S-08")},
		{name: "bonus-reason", about: "the loyalty bonus at 19 % without reason (BT-97) or reason code (BT-98)",
			edits: []edit{{"<VATRate>19</VATRate><Reason>Treuebonus</Reason><ReasonCode>102</ReasonCode>", "<VATRate>19</VATRate>"}}, expect: rulesFor("BR-33", "BR-CO-21")},
		{name: "cash-not-deducted", about: "the cash paid to the driver (BT-113) not deducted from the amount due (BT-115)",
			edits: []edit{{"<AmountDue>398.08</AmountDue>", "<AmountDue>498.08</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
	}},
	// A partial construction invoice (875) by the positions of a bill of
	// quantities, of a seller with only a tax number.
	{name: "xrechnung-plumber-partial-875", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: taxKey("103/5071/2284", "SH-AR-2026-0457-2"), variants: []scenarioVariant{
		{name: "seller-no-tax-id", about: "the seller with neither tax number (BT-32) nor VAT identifier (BT-31), so the server could not count it",
			edits: []edit{{"<TaxRegistrationIdentifier>103/5071/2284</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-DE-16", "BR-S-02", "BR-S-03")},
		// EN 16931 requires the file name (BT-125-2) only by the rules of
		// the syntax binding.
		{name: "attachment-filename", about: "an embedded attachment (BT-125) without file name",
			edits: []edit{{` filename="aufmass-0457-2.csv"`, ""}}, expect: map[string][]string{"ubl": {"UBL-DT-07"}, "cii": {"CII-DT-106"}}},
		{name: "seller-email", about: "the seller contact (BG-6) without email address (BT-43)",
			edits: []edit{{"<Email>buero@sanitaer-hoffmann.example</Email>", ""}}, expect: rulesFor("BR-DE-7"), reject: true},
	}},
	// The margin scheme for second-hand goods besides lines in S.
	{name: "used-van-margin-scheme", cius: zugferdEN16931, key: vatKey("DE271828456", "AH-26-04417"), variants: []scenarioVariant{
		{name: "margin-code", about: "the margin scheme with an exemption reason code of no list (VATEX-EU-25A)",
			edits: []edit{{"<ExemptionReasonCode>VATEX-EU-F</ExemptionReasonCode>", "<ExemptionReasonCode>VATEX-EU-25A</ExemptionReasonCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-22"}, "cii": {"BR-CL-22", "FX-SCH-A-000589"}}},
		{name: "standard-reason", about: "the breakdown at 19 % with the exemption reason of the margin scheme",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate></VATBreakdown>", "<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate><ExemptionReason>Gebrauchtgegenstände/Sonderregelung</ExemptionReason></VATBreakdown>"}}, expect: rulesFor("BR-S-10")},
		{name: "margin-vat", about: "VAT shown on the van in the margin scheme, 19 % of the price in its breakdown and in the totals",
			edits: []edit{{"<VATAmount>0.00</VATAmount><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate>", "<VATAmount>3515.00</VATAmount><VATCategoryCode>E</VATCategoryCode><VATRate>19</VATRate>"},
				{"<VATTotal>194.21</VATTotal>", "<VATTotal>3709.21</VATTotal>"}, {"<TotalWithVAT>19716.35</TotalWithVAT>", "<TotalWithVAT>23231.35</TotalWithVAT>"}, {"<AmountDue>14216.35</AmountDue>", "<AmountDue>17731.35</AmountDue>"}},
			// CEN has no rule for the rate of an exempt breakdown: with a
			// VAT amount of 0.00 it reports only BR-CO-17.
			expect: rulesFor("BR-E-09")},
	}},
	// A credit note under the margin scheme for travel agents.
	{name: "travel-agency-credit-note", cius: zugferdEN16931, key: vatKey("DE577215669", "NL-GS-2026-0031"), variants: []scenarioVariant{
		{name: "tax-point-twice", about: "the tax point both as a date (BT-7) and as a code (BT-8)",
			edits: []edit{{"<TaxPointDate>2026-09-10</TaxPointDate>", "<TaxPointDate>2026-09-10</TaxPointDate><TaxPointDateCode>3</TaxPointDateCode>"}}, expect: rulesFor("BR-CO-03")},
		{name: "buyer-vat-prefix", about: "the VAT identifier of the buyer (BT-48) without its country prefix",
			edits: []edit{{"<VATIdentifier>DE314159262</VATIdentifier>", "<VATIdentifier>314159262</VATIdentifier>"}}, expect: rulesFor("BR-CO-09")},
		{name: "note-subject", about: "a note with a subject code (BT-21) of no list",
			edits: []edit{{"<SubjectCode>AAI</SubjectCode>", "<SubjectCode>MRG</SubjectCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-08"}, "cii": {"BR-CL-08", "FX-SCH-A-000553"}}},
	}},
	// Rates billed in advance with periods per line, paid by standing
	// order.
	{name: "leasing-standing-order", cius: zugferdEN16931, key: vatKey("DE662607013", "LV-2027-Q1-00418"), variants: []scenarioVariant{
		{name: "period-reversed", about: "an invoicing period of the document (BG-14) that ends before it starts",
			edits: []edit{{"<Delivery>\n    <BillingPeriod><StartDate>2027-01-01</StartDate><EndDate>2027-03-31</EndDate>", "<Delivery>\n    <BillingPeriod><StartDate>2027-03-31</StartDate><EndDate>2027-01-01</EndDate>"}}, expect: rulesFor("BR-29")},
		{name: "line-period-empty", about: "a line period (BG-26) with neither start nor end date",
			edits: []edit{{"<BillingPeriod><StartDate>2026-01-01</StartDate><EndDate>2026-12-31</EndDate></BillingPeriod>", "<BillingPeriod></BillingPeriod>"}}, expect: rulesFor("BR-CO-20")},
		{name: "insurance-reason", about: "the exempt insurance without exemption reason or code",
			edits: []edit{{"<ExemptionReason>Steuerfrei nach § 4 Nr. 10 Buchst. a UStG</ExemptionReason>", ""}}, expect: rulesFor("BR-E-10")},
	}},
	// Danish kroner with the VAT accounting currency euro.
	{name: "wind-parts-dkk", cius: zugferdEN16931, key: vatKey("DE938271606", "WT-2026-DK-0093"), variants: []scenarioVariant{
		{name: "accounting-currency-same", about: "the VAT accounting currency (BT-6) the same as the document currency",
			edits: []edit{{"<TaxCurrencyCode>EUR</TaxCurrencyCode>", "<TaxCurrencyCode>DKK</TaxCurrencyCode>"}},
			// UBL then holds two VAT totals in the same currency, so CEN
			// adds both up; CII no longer tells BT-111 from BT-110.
			expect: map[string][]string{"ubl": {"BR-CO-15"}, "cii": {"BR-53", "FX-SCH-A-000042", "FX-SCH-A-000192"}}},
		{name: "freight-standard", about: "the freight charged at 19 % (S) without a breakdown for it",
			edits: []edit{{"<VATCategoryCode>K</VATCategoryCode><VATRate>0</VATRate><Reason>Freight", "<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate><Reason>Freight"}}, expect: rulesFor("BR-IC-08", "BR-S-01")},
	}},
	// Prices per 100 litres from a gross price less a price discount,
	// checked by the rules of Peppol that XRechnung takes over.
	{name: "xrechnung-heating-oil-gross-prices", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE207531866", "HO-2026-11-3381"), variants: []scenarioVariant{
		{name: "gross-price", about: "a gross price (BT-148) the price discount (BT-147) does not lead to the net price (BT-146)",
			edits: []edit{{"<PriceDiscount>1.00</PriceDiscount><GrossPrice>9.90</GrossPrice>", "<PriceDiscount>1.00</PriceDiscount><GrossPrice>9.99</GrossPrice>"}}, expect: rulesFor("PEPPOL-EN16931-R046"), reject: true},
		{name: "base-quantity-zero", about: "a price base quantity (BT-149) of 0",
			edits: []edit{{"<PriceDetails><NetPrice>145.14</NetPrice></PriceDetails>", "<PriceDetails><NetPrice>145.14</NetPrice><BaseQuantity>0</BaseQuantity><BaseQuantityUnitCode>C62</BaseQuantityUnitCode></PriceDetails>"}}, expect: rulesFor("PEPPOL-EN16931-R121"), reject: true},
		{name: "base-quantity-unit", about: "a price per 100 litres with the base quantity in cubic metres (BT-150)",
			edits: []edit{{"<NetAmount>5320.48</NetAmount>\n    <PurchaseOrderLineReference>1</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>109.25</NetPrice><PriceDiscount>9.65</PriceDiscount><GrossPrice>118.90</GrossPrice><BaseQuantity>100</BaseQuantity><BaseQuantityUnitCode>LTR</BaseQuantityUnitCode>", "<NetAmount>5320.48</NetAmount>\n    <PurchaseOrderLineReference>1</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>109.25</NetPrice><PriceDiscount>9.65</PriceDiscount><GrossPrice>118.90</GrossPrice><BaseQuantity>100</BaseQuantity><BaseQuantityUnitCode>MTQ</BaseQuantityUnitCode>"}}, expect: rulesFor("PEPPOL-EN16931-R130"), reject: true},
		{name: "accounting-currency-same", about: "the VAT accounting currency (BT-6) the same as the document currency",
			edits: []edit{{"<DocumentCurrencyCode>EUR</DocumentCurrencyCode>", "<DocumentCurrencyCode>EUR</DocumentCurrencyCode>\n  <TaxCurrencyCode>EUR</TaxCurrencyCode>"}, {"<VATTotal>1594.91</VATTotal>", "<VATTotal>1594.91</VATTotal>\n    <VATTotalInAccountingCurrency>1594.91</VATTotalInAccountingCurrency>"}},
			// UBL then holds two VAT totals in the same currency, so CEN
			// adds both up; CII no longer tells BT-111 from BT-110 and holds
			// two VAT totals with a breakdown for Peppol.
			expect: map[string][]string{"ubl": {"BR-CO-15", "PEPPOL-EN16931-R005"}, "cii": {"BR-53", "BR-CO-15", "PEPPOL-EN16931-R005", "PEPPOL-EN16931-R053", "PEPPOL-EN16931-R054"}}},
	}},
	// A deposit paid by card before a brake service, the rest by credit
	// transfer, with a fleet discount in percent on the document.
	{name: "car-repair-fleet-deposit", cius: zugferdEN16931, key: vatKey("DE318472059", "WS-26-11-0742"), variants: []scenarioVariant{
		{name: "allowance-rate-zero", about: "the fleet discount in S at a VAT rate of 0 %",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate><Reason>Flottenrabatt</Reason>", "<VATCategoryCode>S</VATCategoryCode><VATRate>0</VATRate><Reason>Flottenrabatt</Reason>"}}, expect: rulesFor("BR-S-06", "BR-S-08")},
		{name: "line-charge-amount", about: "the charge for the disposal of old parts without amount (BT-141)",
			edits: []edit{{"<Charge><Amount>12.50</Amount>", "<Charge>"}}, expect: map[string][]string{"ubl": {"BR-43"}, "cii": {"BR-43", "(structural)", "FX-SCH-A-000547"}}},
		{name: "breakdown-vat-amount", about: "the breakdown without its VAT amount (BT-117)",
			edits: []edit{{"<VATAmount>105.43</VATAmount>", ""}}, expect: map[string][]string{"ubl": {"BR-46", "BR-CO-14", "BR-CO-17", "BR-S-09"}, "cii": {"BR-46", "BR-CO-14", "BR-CO-17", "BR-S-09", "FX-SCH-A-000176"}}},
		{name: "document-number", about: "no document number (BT-1), so the server could not count it either",
			edits: []edit{{"<DocumentNumber>WS-26-11-0742</DocumentNumber>", ""}}, expect: map[string][]string{"ubl": {"BR-02"}, "cii": {"BR-02", "(structural)", "FX-SCH-A-000019"}}},
		{name: "issue-date", about: "no issue date (BT-2)",
			edits: []edit{{"<IssueDate>2026-11-24</IssueDate>", ""}}, expect: map[string][]string{"ubl": {"BR-03"}, "cii": {"BR-03", "(structural)"}}},
		{name: "total-less-deposit", about: "the deposit (BT-113) deducted from the total with VAT (BT-112) as well",
			edits: []edit{{"<TotalWithVAT>660.31</TotalWithVAT>", "<TotalWithVAT>460.31</TotalWithVAT>"}, {"<AmountDue>460.31</AmountDue>", "<AmountDue>260.31</AmountDue>"}}, expect: rulesFor("BR-CO-15")},
	}},
	// A factored credit note (396), settled with the factoring bank as
	// payee by clearing against the corrected invoice.
	{name: "factored-credit-note-packaging", cius: zugferdEN16931, key: vatKey("DE293847107", "WP-GS-2026-00117"), variants: []scenarioVariant{
		{name: "type-code", about: "no document type code (BT-3)",
			edits: []edit{{"<DocumentTypeCode>396</DocumentTypeCode>", ""}}, expect: map[string][]string{"ubl": {"BR-04"}, "cii": {"BR-04", "(structural)", "CII-SR-014", "FX-SCH-A-000020"}}},
		{name: "currency", about: "no document currency (BT-5)",
			edits: []edit{{"<DocumentCurrencyCode>EUR</DocumentCurrencyCode>", ""}}, expect: map[string][]string{"ubl": {"BR-05", "BR-CL-03"}, "cii": {"BR-05", "BR-CL-03", "(structural)", "FX-SCH-A-000038"}}},
		{name: "no-lines", about: "a credit note without lines (BG-25)",
			// The lines are commented out.
			edits: []edit{{"  <Line>\n    <LineIdentifier>1</LineIdentifier>", "  <!-- <Line>\n    <LineIdentifier>1</LineIdentifier>"}, {"</Line>\n</BillingDocument>", "</Line> -->\n</BillingDocument>"}},
			// Without lines the breakdown of S has no line to stand for; the
			// CII Schematron of CEN checks BR-S-01 from the lines only.
			expect: map[string][]string{"ubl": {"BR-16", "BR-CO-10", "BR-S-01", "BR-S-08"}, "cii": {"BR-16", "BR-CO-10", "BR-S-08", "(structural)", "FX-SCH-A-000265"}}},
	}},
	// An XRechnung in US dollars with the VAT total in euro, whose
	// variants break the rules of Peppol on allowances in percent and on
	// the VAT accounting currency.
	{name: "xrechnung-usd-test-bench", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE264019373", "IB-2026-0388"), variants: []scenarioVariant{
		{name: "allowance-base", about: "the framework discount in percent without its base amount (BT-93)",
			edits: []edit{{"<BaseAmount>14218.60</BaseAmount>", ""}}, expect: rulesFor("PEPPOL-EN16931-R041"), reject: true},
		{name: "allowance-percentage", about: "the line allowance with a base amount (BT-137) but without its percentage (BT-138)",
			edits: []edit{{"<BaseAmount>4100.00</BaseAmount><Percentage>10</Percentage>", "<BaseAmount>4100.00</BaseAmount>"}}, expect: rulesFor("PEPPOL-EN16931-R042"), reject: true},
		{name: "accounting-vat-negative", about: "the VAT total in euro (BT-111) negative, that in US dollars positive",
			edits: []edit{{"<VATTotalInAccountingCurrency>2423.01</VATTotalInAccountingCurrency>", "<VATTotalInAccountingCurrency>-2423.01</VATTotalInAccountingCurrency>"}}, expect: rulesFor("PEPPOL-EN16931-R055"), reject: true},
	}},
	// A weekly invoice in BASIC collected by SEPA direct debit.
	{name: "zugferd-basic-bakery-direct-debit", cius: map[string]string{"cii": "ZUGFeRD 2.5.2 BASIC"}, key: vatKey("DE246813573", "KF-W47-2026-031"), variants: []scenarioVariant{
		{name: "order-line-reference", about: "a referenced purchase order line (BT-132), which BASIC leaves out",
			edits: []edit{{"<NetAmount>319.20</NetAmount>", "<NetAmount>319.20</NetAmount><PurchaseOrderLineReference>10</PurchaseOrderLineReference>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "buyer-accounting-line", about: "the buyer accounting reference of a line (BT-133), which BASIC leaves out",
			edits: []edit{{"<NetAmount>319.20</NetAmount>", "<NetAmount>319.20</NetAmount><BuyerAccountingReference>4100</BuyerAccountingReference>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "charge-negative", about: "the delivery charge (BT-99) with a negative amount, the totals unchanged",
			edits: []edit{{"<DocumentCharge><Amount>30.00</Amount>", "<DocumentCharge><Amount>-30.00</Amount>"}}, expect: rulesFor("BR-CO-12", "BR-S-08")},
	}},
	// car-repair-fleet-deposit sent again with a tax number besides the
	// VAT identifier and the number in lower case: one document for the
	// server.
	{name: "resend-car-repair", cius: zugferdEN16931, key: vatKey("DE318472059", "ws-26-11-0742")},
	{name: "polish-coffee-credit-note", cius: zugferdEN16931, key: vatKey("PL5252481622", "KOR/2026/11/0093"), variants: []scenarioVariant{
		{name: "biscuits-rate", about: "the returned biscuits at 23 %, the breakdown unchanged",
			edits: []edit{{"<VATRate>8</VATRate></VATInformation>", "<VATRate>23</VATRate></VATInformation>"}}, expect: rulesFor("BR-S-08")},
		{name: "preceding-reference", about: "the corrected invoice (BG-3) without its number (BT-25)",
			edits: []edit{{"<Reference>FV/2026/10/1187</Reference>", ""}},
			// FeRD asks for the number in CII, XRechnung (see
			// xrechnung-final-it-migration) does not.
			expect: map[string][]string{"ubl": {"BR-55", "UBL-SR-07"}, "cii": {"BR-55", "FX-SCH-A-000415"}}},
		{name: "seller-vat-check", about: "a Polish VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>PL5252481622</VATIdentifier>", "<VATIdentifier>PL5252481623</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	// Issued before 15 November 2026: the BR-CO-09 of CEN 1.3.17 lists
	// no EL, so it rejects every Greek VAT identifier.
	{name: "greek-wholesaler-el-prefix", cius: zugferdEN16931, key: vatKey("EL800715345", "ΤΔΑ-Α-2026-3187"), variants: []scenarioVariant{
		{name: "detergent-rate", about: "the detergent at the 13 % of the food, the breakdown unchanged",
			edits: []edit{{"<VATRate>24</VATRate></VATInformation>\n    <ItemInformation><Name>Απορρυπαντικό", "<VATRate>13</VATRate></VATInformation>\n    <ItemInformation><Name>Απορρυπαντικό"}}, expect: rulesFor("BR-S-08")},
		{name: "delivery-total", about: "a charge total (BT-108) without the delivery charge",
			edits: []edit{{"<ChargeTotal>15.00</ChargeTotal>", "<ChargeTotal>0.00</ChargeTotal>"}}, expect: rulesFor("BR-CO-12", "BR-CO-13")},
	}},
	// Greek letters in lower case: the server upper-cases them.
	{name: "resend-greek-wholesaler", cius: zugferdEN16931, key: vatKey("EL 800 715 345", "τδα-α-2026-3187")},
	// The UID with the suffix MWST is the key, as written; the server
	// removes its dots, hyphens and spaces.
	{name: "swiss-mountain-hotel-qr-bill", cius: zugferdEN16931, key: vatKey("CHE-109.322.551 MWST", "BH-27-00094"), variants: []scenarioVariant{
		{name: "rounding-up", about: "the amount due rounded up to the next five centimes with the rounding amount (BT-114) of rounding down",
			edits: []edit{{"<AmountDue>7126.10</AmountDue>", "<AmountDue>7126.15</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "rooms-rate", about: "the rooms at the standard rate of 8.1 %, the breakdown unchanged",
			edits: []edit{{"<VATRate>3.8</VATRate></VATInformation>", "<VATRate>8.1</VATRate></VATInformation>"}}, expect: rulesFor("BR-S-08")},
		{name: "seller-vat-prefix", about: "the VAT identifier of the seller written UID CHE-…, so without country prefix",
			edits: []edit{{"<VATIdentifier>CHE-109.322.551 MWST</VATIdentifier>", "<VATIdentifier>UID CHE-109.322.551</VATIdentifier>"}},
			// MWST CHE-… would pass: MW is a country code (Malawi).
			expect: rulesFor("BR-CO-09")},
		{name: "qr-iban", about: "a QR-bill credit transfer without account identifier (BT-84)",
			edits: []edit{{"<AccountIdentifier>CH4431999123000889012</AccountIdentifier>", ""}}, expect: map[string][]string{"ubl": {"BR-50"}, "cii": {"BR-50", "BR-61", "CII-SR-470"}}},
	}},
	{name: "lisbon-hotel-conference-card", cius: zugferdEN16931, key: vatKey("PT509182739", "FT 2026/1847"), variants: []scenarioVariant{
		{name: "tourist-tax-reason", about: "the tourist tax as exempt without exemption reason or code",
			edits: []edit{{"<ExemptionReason>Taxa turística municipal, não sujeita a IVA</ExemptionReason>", ""}}, expect: rulesFor("BR-E-10")},
		{name: "coffee-rate", about: "the coffee breaks at the 6 % of the rooms, the breakdown unchanged",
			edits: []edit{{"<VATRate>13</VATRate></VATInformation>\n    <ItemInformation><Name>Pausa para café", "<VATRate>6</VATRate></VATInformation>\n    <ItemInformation><Name>Pausa para café"}}, expect: rulesFor("BR-S-08")},
		{name: "deposit-not-deducted", about: "the deposit (BT-113) not deducted from the amount paid by card (BT-115)",
			edits: []edit{{"<AmountDue>9444.28</AmountDue>", "<AmountDue>12444.28</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "seller-vat-check", about: "a Portuguese VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>PT509182739</VATIdentifier>", "<VATIdentifier>PT509182738</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	{name: "luxembourg-stationer-three-rates", cius: zugferdEN16931, key: vatKey("LU24061750", "F-2026-12-00418"), variants: []scenarioVariant{
		{name: "brochure-rate", about: "the brochures at the standard rate of 17 %, the breakdown unchanged",
			edits: []edit{{"<VATRate>14</VATRate></VATInformation>", "<VATRate>17</VATRate></VATInformation>"}}, expect: rulesFor("BR-S-08")},
		{name: "loyalty-rate", about: "the loyalty allowance in the category S without VAT rate (BT-96)",
			edits: []edit{{"<VATRate>17</VATRate><Reason>Remise client", "<Reason>Remise client"}}, expect: rulesFor("BR-S-06", "BR-S-08")},
		{name: "return-not-deducted", about: "a sum of the line net amounts (BT-106) without the returned toner",
			edits: []edit{{"<LineNetTotal>2287.68</LineNetTotal>", "<LineNetTotal>2467.48</LineNetTotal>"}}, expect: rulesFor("BR-CO-10", "BR-CO-13")},
		{name: "seller-vat-check", about: "a Luxembourg VAT identifier of the seller with wrong check digits",
			edits: []edit{{"<VATIdentifier>LU24061750</VATIdentifier>", "<VATIdentifier>LU24061751</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	{name: "resend-hungarian-printer", cius: zugferdEN16931, key: vatKey("HU 2468-0242", "dn-2026/004318")},
	// A final invoice after two partial invoices; CII D16B holds only one
	// preceding invoice (BG-3), so the first is named in the note.
	{name: "xrechnung-final-it-migration", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE408172636", "NL-SR-2026-0187"), variants: []scenarioVariant{
		{name: "preceding-reference", about: "the partial invoice as preceding invoice without its number (BT-25)",
			edits: []edit{{"<Reference>NL-AR-2026-0144</Reference>", ""}}, expect: map[string][]string{"ubl": {"BR-55", "UBL-SR-07"}, "cii": {"BR-55"}}},
		{name: "attachment-mime", about: "the spreadsheet of hours attached as a ZIP archive",
			edits: []edit{{"mimeCode=\"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet\" filename=\"stundennachweis-aa-03.xlsx\"", "mimeCode=\"application/zip\" filename=\"stundennachweis-aa-03.zip\""}}, expect: rulesFor("BR-CL-24")},
		{name: "attachment-filename", about: "the spreadsheet attached under the file name of the acceptance report",
			edits: []edit{{"filename=\"stundennachweis-aa-03.xlsx\"", "filename=\"abnahmeprotokoll.pdf\""}}, expect: rulesFor("BR-DE-22"), reject: true},
		{name: "paid-gross", about: "the partial invoices deducted net (33,600.00) instead of with their VAT",
			edits: []edit{{"<PaidAmount>39984.00</PaidAmount>", "<PaidAmount>33600.00</PaidAmount>"}}, expect: rulesFor("BR-CO-16")},
	}},
	{name: "hungary-eur-vat-in-huf", cius: zugferdEN16931, key: vatKey("HU24680242", "DN-2026/004318"), variants: []scenarioVariant{
		{name: "tax-currency-code", about: "an accounting currency (BT-6) of no list",
			edits: []edit{{"<TaxCurrencyCode>HUF</TaxCurrencyCode>", "<TaxCurrencyCode>HUX</TaxCurrencyCode>"}},
			// The VAT total in it carries the code as its currency (BR-CL-03).
			expect: map[string][]string{"ubl": {"BR-CL-03", "BR-CL-05"}, "cii": {"BR-CL-03", "BR-CL-05", "FX-SCH-A-000607", "FX-SCH-A-000610"}}},
		{name: "vat-in-huf", about: "the accounting currency (BT-6) without the VAT total in forints (BT-111)",
			edits: []edit{{"<VATTotalInAccountingCurrency>285061</VATTotalInAccountingCurrency>", ""}},
			// As in export-foreign-currency, CEN's CII rules add BR-DEC-15.
			expect: map[string][]string{"ubl": {"BR-53"}, "cii": {"BR-53", "BR-DEC-15"}}},
		{name: "book-rate", about: "the second print run of books at 27 %, the breakdown unchanged",
			edits: []edit{{"<VATRate>5</VATRate></VATInformation>\n    <ItemInformation><Name>Könyv nyomtatása: \"Kerti", "<VATRate>27</VATRate></VATInformation>\n    <ItemInformation><Name>Könyv nyomtatása: \"Kerti"}}, expect: rulesFor("BR-S-08")},
		{name: "seller-vat-check", about: "a Hungarian VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>HU24680242</VATIdentifier>", "<VATIdentifier>HU24680243</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	// Finland: two VAT rates with a decimal, 13.5 % and 25.5 %, and a
	// taxable amount whose VAT ends in a half cent.
	{name: "finland-wholesale-decimal-rates", cius: zugferdEN16931, key: vatKey("FI24681357", "PT-2026-46-01187"), variants: []scenarioVariant{
		// CEN accepts a VAT amount in the breakdown that differs from the
		// rounded product by less than 1 (168.04 rounded half to even
		// passes); 1.00 is the first difference it reports.
		{name: "vat-one-euro", about: "the VAT at 25.5 % of 659.00 (168.045) as 167.05, the totals with it",
			edits: []edit{{"<VATAmount>168.05</VATAmount>", "<VATAmount>167.05</VATAmount>"}, {"<VATTotal>307.43</VATTotal>", "<VATTotal>306.43</VATTotal>"}, {"<TotalWithVAT>1998.88</TotalWithVAT>", "<TotalWithVAT>1997.88</TotalWithVAT>"}, {"<AmountDue>1998.88</AmountDue>", "<AmountDue>1997.88</AmountDue>"}},
			// BR-CO-17 of the UBL Schematron also stops at a difference of 1,
			// that of CII allows exactly 1 (<= instead of <).
			expect: map[string][]string{"ubl": {"BR-CO-17", "BR-S-09"}, "cii": {"BR-S-09"}}},
		{name: "food-rate-2025", about: "the trout at the food rate of 14 % of 2025, the breakdown unchanged",
			edits: []edit{{"<VATRate>13.5</VATRate></VATInformation>\n    <ItemInformation><Name>Kirjolohifilee", "<VATRate>14</VATRate></VATInformation>\n    <ItemInformation><Name>Kirjolohifilee"}}, expect: rulesFor("BR-S-08")},
		{name: "delivery-rate", about: "the delivery charge in the category S without VAT rate (BT-103)",
			edits: []edit{{"<VATRate>25.5</VATRate><Reason>Toimitusmaksu", "<Reason>Toimitusmaksu"}}, expect: rulesFor("BR-S-07", "BR-S-08")},
		{name: "seller-vat-check", about: "a Finnish VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>FI24681357</VATIdentifier>", "<VATIdentifier>FI24681358</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	// Slovenia: a decimal rate of 9.5 % with a VAT amount that ends in a
	// half cent, an exempt tourist tax and a buyer without VAT identifier.
	{name: "slovenian-school-camp-week", cius: zugferdEN16931, key: vatKey("SI58932178", "2026-AC-00318"), variants: []scenarioVariant{
		{name: "seller-vat-check", about: "a Slovenian VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>SI58932178</VATIdentifier>", "<VATIdentifier>SI58932179</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "rental-rate", about: "the rental of bikes at the 9.5 % of the chairlift, the breakdown unchanged",
			edits: []edit{{"<VATRate>22</VATRate></VATInformation>\n    <ItemInformation><Name>Izposoja", "<VATRate>9.5</VATRate></VATInformation>\n    <ItemInformation><Name>Izposoja"}}, expect: rulesFor("BR-S-08")},
		{name: "tourist-tax-reason", about: "the tourist tax as exempt without exemption reason or code",
			edits: []edit{{"<ExemptionReason>Turistična taksa, oproščeno DDV</ExemptionReason>", ""}}, expect: rulesFor("BR-E-10")},
		{name: "line-allowance-reason", about: "the group discount on the half board without reason (BT-139) or reason code (BT-140)",
			edits: []edit{{"<Reason>Skupinski popust</Reason><ReasonCode>95</ReasonCode>", ""}}, expect: rulesFor("BR-42", "BR-CO-23")},
		{name: "allowance-total", about: "an allowance total (BT-107) without the free places of the teachers",
			edits: []edit{{"<AllowanceTotal>460.00</AllowanceTotal>", "<AllowanceTotal>0.00</AllowanceTotal>"}}, expect: rulesFor("BR-CO-11", "BR-CO-13")},
	}},
	// A credit note in euros for an invoice in leva: Bulgaria took the
	// euro on 1 January 2026. Issued in February 2026, before the profiles
	// of ZUGFeRD 2.5.2 apply (1 September 2026), so no CIUS checks it.
	{name: "bulgarian-printer-credit-note-euro", key: vatKey("BG204187364", "0000000412"), variants: []scenarioVariant{
		{name: "preceding-reference", about: "the invoice in leva as preceding invoice without its number (BT-25)",
			edits: []edit{{"<Reference>0000004127</Reference>", ""}},
			// Without the CIUS, CII does not get the FX-SCH-A-000415 of
			// polish-coffee-credit-note.
			expect: map[string][]string{"ubl": {"BR-55", "UBL-SR-07"}, "cii": {"BR-55"}}},
		{name: "seller-vat-check", about: "a Bulgarian VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>BG204187364</VATIdentifier>", "<VATIdentifier>BG204187365</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "buyer-vat-check", about: "a Bulgarian VAT identifier of the buyer with a wrong check digit",
			edits: []edit{{"<VATIdentifier>BG131042596</VATIdentifier>", "<VATIdentifier>BG131042597</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "book-rate", about: "the returned books at the 20 % of the brochures, the breakdown unchanged",
			edits: []edit{{"<VATRate>9</VATRate></VATInformation>", "<VATRate>20</VATRate></VATInformation>"}}, expect: rulesFor("BR-S-08")},
	}},
	{name: "latvian-dairy-direct-debit", cius: zugferdEN16931, key: vatKey("LV40003628718", "PPK-26-004417"), variants: []scenarioVariant{
		{name: "seller-vat-check", about: "a Latvian VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>LV40003628718</VATIdentifier>", "<VATIdentifier>LV40003628719</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "berry-rate", about: "the lingonberries at the 21 % of the dairy products, the breakdown unchanged",
			edits: []edit{{"<VATRate>5</VATRate></VATInformation>\n    <ItemInformation><Name>Svaigas brūklenes", "<VATRate>21</VATRate></VATInformation>\n    <ItemInformation><Name>Svaigas brūklenes"}}, expect: rulesFor("BR-S-08")},
		{name: "bonus-rate", about: "the volume bonus on the reduced rate in the category S without VAT rate (BT-96)",
			edits: []edit{{"<VATRate>5</VATRate><Reason>Apjoma bonuss", "<Reason>Apjoma bonuss"}}, expect: rulesFor("BR-S-06", "BR-S-08")},
		{name: "vat-reduced", about: "the VAT at 5 % (34.08) as 35.08, the totals with it",
			edits:  []edit{{"<VATAmount>34.08</VATAmount>", "<VATAmount>35.08</VATAmount>"}, {"<VATTotal>411.31</VATTotal>", "<VATTotal>412.31</VATTotal>"}, {"<TotalWithVAT>2889.26</TotalWithVAT>", "<TotalWithVAT>2890.26</TotalWithVAT>"}, {"<AmountDue>2889.26</AmountDue>", "<AmountDue>2890.26</AmountDue>"}},
			expect: map[string][]string{"ubl": {"BR-CO-17", "BR-S-09"}, "cii": {"BR-S-09"}}},
	}},
	// Services from Slovakia to a German authority: the reverse charge in
	// an XRechnung, with a foreign seller.
	{name: "xrechnung-slovak-software-reverse-charge", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("SK2027458763", "FA-2026-00941"), variants: []scenarioVariant{
		{name: "seller-vat-check", about: "a Slovak VAT identifier of the seller that is not divisible by 11",
			edits: []edit{{"<VATIdentifier>SK2027458763</VATIdentifier>", "<VATIdentifier>SK2027458764</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "buyer-vat", about: "the reverse charge without the VAT identifier of the buyer (BT-48)",
			edits: []edit{{"<VATIdentifier>DE817420962</VATIdentifier>", ""}},
			// BR-AE-04 for the travel costs as a document charge.
			expect: rulesFor("BR-AE-02", "BR-AE-04")},
		{name: "exemption-reason", about: "the reverse charge without exemption reason or code",
			edits: []edit{{"<ExemptionReason>Steuerschuldnerschaft des Leistungsempfängers</ExemptionReason><ExemptionReasonCode>VATEX-EU-AE</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-AE-10")},
		{name: "buyer-reference", about: "an XRechnung without buyer reference (BT-10)",
			edits: []edit{{"<BuyerReference>04-1188-GEO-2026</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
		{name: "seller-telephone", about: "an XRechnung without the telephone of the seller contact (BT-42)",
			edits: []edit{{"<Telephone>+421 2 5810 4410</Telephone>", ""}}, expect: rulesFor("BR-DE-6"), reject: true},
	}},
	// Zero-rated services for a vessel in international traffic beside two
	// standard rates, paid by bank card (48).
	{name: "cyprus-ship-agency-port-call", cius: zugferdEN16931, key: vatKey("CY10418273Z", "LMS-PC-26-0719"), variants: []scenarioVariant{
		{name: "seller-vat-check", about: "a Cypriot VAT identifier of the seller with a wrong check letter",
			edits: []edit{{"<VATIdentifier>CY10418273Z</VATIdentifier>", "<VATIdentifier>CY10418273A</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "hotel-rate", about: "the crew hotel at 19 % in the line, the breakdown unchanged",
			edits: []edit{{"<VATRate>9</VATRate></VATInformation>", "<VATRate>19</VATRate></VATInformation>"}}, expect: rulesFor("BR-S-08")},
		{name: "zero-taxable", about: "the zero-rated taxable amount (BT-116) before the discount on the agency fee",
			edits: []edit{{"<TaxableAmount>4925.00</TaxableAmount>", "<TaxableAmount>5020.00</TaxableAmount>"}}, expect: rulesFor("BR-Z-08")},
	}},
	// Prices per 100 pieces (BT-149) and a gross price with its discount
	// (BT-148, BT-147), a payment on account and an invoice number with
	// spaces.
	{name: "lithuanian-medical-wholesale-base-quantity", cius: zugferdEN16931, key: vatKey("LT215438711", "KMD 2026 Nr. 018442"), variants: []scenarioVariant{
		{name: "seller-vat-check", about: "a Lithuanian VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>LT215438711</VATIdentifier>", "<VATIdentifier>LT215438712</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "insulin-rate", about: "the insulin pens at 21 % in the line, the breakdown unchanged",
			edits: []edit{{"<VATRate>5</VATRate></VATInformation>\n    <ItemInformation><Name>Insulino", "<VATRate>21</VATRate></VATInformation>\n    <ItemInformation><Name>Insulino"}}, expect: rulesFor("BR-S-08")},
		{name: "charge-total", about: "a charge total (BT-108) without the cold chain",
			edits: []edit{{"<ChargeTotal>25.00</ChargeTotal>", "<ChargeTotal>0.00</ChargeTotal>"}}, expect: rulesFor("BR-CO-12", "BR-CO-13")},
		{name: "payment-on-account", about: "the payment on account (BT-113) not deducted from the amount due (BT-115)",
			edits: []edit{{"<AmountDue>1976.83</AmountDue>", "<AmountDue>2976.83</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
	}},
	// lithuanian-medical-wholesale-base-quantity once more, the
	// identifier and the number written differently: the same key once
	// normalised, see server/measure.
	{name: "resend-lithuanian-medical", cius: zugferdEN16931, key: vatKey("LT 215-438-711", "kmd 2026 nr. 018442")},
	// The same with the spaces taken out of the number: another key.
	{name: "lithuanian-medical-number-compacted", cius: zugferdEN16931, key: vatKey("LT215438711", "KMD2026Nr.018442")},
	// A final invoice for an intra-community supply that deducts the
	// advance payment invoice it names (BG-3).
	{name: "estonian-log-house-final-invoice", cius: zugferdEN16931, key: vatKey("EE102487314", "PM-2026-0147"), variants: []scenarioVariant{
		{name: "seller-vat-check", about: "an Estonian VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>EE102487314</VATIdentifier>", "<VATIdentifier>EE102487315</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "buyer-vat-check", about: "a Finnish VAT identifier of the buyer with a wrong check digit",
			edits: []edit{{"<VATIdentifier>FI27594187</VATIdentifier>", "<VATIdentifier>FI27594188</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "window-rate", about: "the windows with the Estonian rate of 24 % in K",
			edits: []edit{{"<VATRate>0</VATRate></VATInformation>\n    <ItemInformation><Name>Puitaken", "<VATRate>24</VATRate></VATInformation>\n    <ItemInformation><Name>Puitaken"}}, expect: rulesFor("BR-IC-05")},
		{name: "exemption", about: "the intra-community supply without exemption reason or code",
			edits: []edit{{"<ExemptionReason>Ühendusesisene kaubatarne</ExemptionReason><ExemptionReasonCode>VATEX-EU-IC</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-IC-10")},
		{name: "advance-not-deducted", about: "the amount due (BT-115) without the advance payment (BT-113) deducted",
			edits: []edit{{"<AmountDue>33447.50</AmountDue>", "<AmountDue>45447.50</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
	}},
	// Exempt tuition with a document allowance in E beside three
	// standard rates.
	{name: "maltese-language-school-exempt", cius: zugferdEN16931, key: vatKey("MT20461742", "INV/SJ/26/2294"), variants: []scenarioVariant{
		{name: "seller-vat-check", about: "a Maltese VAT identifier of the seller with wrong check digits",
			edits: []edit{{"<VATIdentifier>MT20461742</VATIdentifier>", "<VATIdentifier>MT20461743</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "tuition-rate", about: "the tuition exempt with a VAT rate of 18 % in the line",
			edits: []edit{{"<VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate></VATInformation>", "<VATCategoryCode>E</VATCategoryCode><VATRate>18</VATRate></VATInformation>"}}, expect: rulesFor("BR-E-05")},
		{name: "exempt-taxable", about: "the exempt taxable amount (BT-116) before the corporate discount",
			edits: []edit{{"<TaxableAmount>2166.00</TaxableAmount>", "<TaxableAmount>2280.00</TaxableAmount>"}}, expect: rulesFor("BR-E-08")},
		{name: "book-rate", about: "the course books at the 7 % of the residence, the breakdown unchanged",
			edits: []edit{{"<VATRate>5</VATRate></VATInformation>", "<VATRate>7</VATRate></VATInformation>"}}, expect: rulesFor("BR-S-08")},
	}},
	// An export invoiced in yen, a currency without minor unit, with
	// allowances and a charge in percent on line and document level.
	{name: "japan-optics-export-jpy", cius: zugferdEN16931, key: vatKey("DE293176049", "WO-JP-2026-0063"), variants: []scenarioVariant{
		{name: "seller-vat-check", about: "a German VAT identifier of the seller with a wrong check digit",
			edits: []edit{{"<VATIdentifier>DE293176049</VATIdentifier>", "<VATIdentifier>DE293176048</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "exemption", about: "the export without exemption reason or code",
			edits: []edit{{"<ExemptionReason>Steuerfreie Ausfuhrlieferung nach § 4 Nr. 1 Buchst. a UStG</ExemptionReason><ExemptionReasonCode>VATEX-EU-G</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-G-10")},
		{name: "camera-rate", about: "the cameras in G with the Japanese consumption tax of 10 %",
			edits: []edit{{"<VATRate>0</VATRate></VATInformation>\n    <ItemInformation><Name>Measuring camera", "<VATRate>10</VATRate></VATInformation>\n    <ItemInformation><Name>Measuring camera"}}, expect: rulesFor("BR-G-05")},
		{name: "yen-fraction", about: "the filters at a net amount (BT-131) with three decimals",
			edits: []edit{{"<NetAmount>8100.00</NetAmount>", "<NetAmount>8100.000</NetAmount>"}}, expect: map[string][]string{"ubl": {"BR-DEC-23", "UBL-DT-01"}, "cii": {"BR-DEC-23"}}},
	}},
	// A credit note of a small business counted by its tax number (BT-32).
	{name: "small-business-pottery-credit-note", cius: zugferdEN16931, key: taxKey("33/140/07215", "GS-2026-007"), variants: []scenarioVariant{
		{name: "preceding-reference", about: "a preceding invoice (BG-3) with its date but without its number (BT-25)",
			edits: []edit{{"<Reference>2026-088</Reference>", ""}}, expect: map[string][]string{"ubl": {"BR-55", "UBL-SR-07"}, "cii": {"BR-55", "FX-SCH-A-000415"}}},
		{name: "exemption", about: "the credit note of a small business without exemption reason",
			edits: []edit{{"<ExemptionReason>Kleinunternehmer gemäß § 19 UStG</ExemptionReason>", ""}}, expect: rulesFor("BR-E-10")},
		{name: "exempt-taxable", about: "the exempt taxable amount (BT-116) without the postage",
			edits: []edit{{"<TaxableAmount>98.40</TaxableAmount>", "<TaxableAmount>91.50</TaxableAmount>"}}, expect: rulesFor("BR-E-08")},
	}},
	// An XRechnung prepayment invoice (386) with an embedded and a linked
	// supporting document. XRechnung only warns of the type (BR-DE-17),
	// so it stays valid.
	{name: "xrechnung-prepayment-microscope", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE274182904", "FMI-AZ-2026-0219"), variants: []scenarioVariant{
		{name: "seller-address", about: "an XRechnung without the electronic address of the seller (BT-34)",
			edits: []edit{{`<ElectronicAddress schemeID="EM">rechnung@feinmess.example</ElectronicAddress>`, ""}}, expect: rulesFor("PEPPOL-EN16931-R020"), reject: true},
		{name: "buyer-address", about: "an XRechnung without the electronic address of the buyer (BT-49)",
			edits: []edit{{`<ElectronicAddress schemeID="0204">06411000-HBS-PHYS-37</ElectronicAddress>`, ""}}, expect: rulesFor("PEPPOL-EN16931-R010"), reject: true},
		{name: "iban", about: "a SEPA credit transfer without the IBAN (BT-84)",
			edits: []edit{{"<AccountIdentifier>DE75512108001245126199</AccountIdentifier>", ""}}, expect: map[string][]string{"ubl": {"BR-50", "PEPPOL-EN16931-R008"}, "cii": {"BR-50", "BR-61", "CII-SR-470"}}},
		// BR-S-09 allows a difference below one unit of the currency: a
		// cent off passes, exactly one euro off does not.
		{name: "vat-one-euro-low", about: "the VAT of 19 % (BT-117) exactly one euro too low, the totals with it",
			edits: []edit{{"<VATAmount>11354.40</VATAmount>", "<VATAmount>11353.40</VATAmount>"}, {"<VATTotal>11354.40</VATTotal>", "<VATTotal>11353.40</VATTotal>"}, {"<TotalWithVAT>71114.40</TotalWithVAT>", "<TotalWithVAT>71113.40</TotalWithVAT>"}, {"<AmountDue>71114.40</AmountDue>", "<AmountDue>71113.40</AmountDue>"}},
			// CII allows exactly one unit in BR-CO-17 as well, UBL does not.
			expect: map[string][]string{"ubl": {"BR-CO-17", "BR-S-09"}, "cii": {"BR-S-09"}}},
		{name: "external-location", about: "the offer linked by a drive path instead of an absolute URL (BT-124), an error since the Summer 2026 Bugfix of XRechnung",
			edits: []edit{{"https://feinmess.example/angebote/ANG-2026-0871.pdf", `Laufwerk G:\Angebote\ANG-2026-0871.pdf`}}, expect: rulesFor("BR-TMP-2"), reject: true},
	}},
	// small-business-pottery-credit-note with a VAT identifier besides
	// the tax number: counted by BT-31, so as another document.
	{name: "resend-pottery-vat-id", cius: zugferdEN16931, key: vatKey("DE294058178", "GS-2026-007")},
	// A return as a line with a negative quantity and a positive price, a
	// line free of charge and a gross price with its discount.
	{name: "cargo-bike-fleet-return", cius: zugferdEN16931, key: vatKey("DE318652079", "ZR-2026-11-1184"), variants: []scenarioVariant{
		{name: "return-price-negative", about: "the returned battery as one piece at a negative net price (BT-146)",
			edits: []edit{{"<Quantity>-1</Quantity>", "<Quantity>1</Quantity>"}, {"<NetPrice>689.00</NetPrice>", "<NetPrice>-689.00</NetPrice>"}}, expect: rulesFor("BR-27")},
		{name: "gross-price-negative", about: "the cargo bikes at a negative gross price (BT-148)",
			edits: []edit{{"<GrossPrice>4890.00</GrossPrice>", "<GrossPrice>-4890.00</GrossPrice>"}}, expect: rulesFor("BR-28")},
		{name: "return-not-deducted", about: "a sum of the line net amounts (BT-106) that adds the returned battery instead of deducting it",
			edits: []edit{{"<LineNetTotal>12988.00</LineNetTotal>", "<LineNetTotal>14366.00</LineNetTotal>"}}, expect: rulesFor("BR-CO-10", "BR-CO-13")},
		{name: "fleet-allowance-rate", about: "the fleet allowance in S without VAT rate (BT-96)",
			edits: []edit{{"<VATRate>19</VATRate><Reason>Flottenrabatt", "<Reason>Flottenrabatt"}}, expect: rulesFor("BR-S-06", "BR-S-08")},
	}},
	// A credit note in BASIC: the UBL is a plain credit note of EN 16931.
	{name: "zugferd-basic-florist-credit-note", cius: map[string]string{"cii": "ZUGFeRD 2.5.2 BASIC"}, key: vatKey("DE260931458", "BG-GS-2026-0031"), variants: []scenarioVariant{
		{name: "item-attribute", about: "an item attribute (BG-32), which BASIC leaves out",
			edits: []edit{{"<Name>Rosen Avalanche, 60 cm, welk geliefert</Name>", "<Name>Rosen Avalanche, 60 cm, welk geliefert</Name><Attribute><Name>Farbe</Name><Value>weiß</Value></Attribute>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "item-description", about: "an item description (BT-154), which BASIC leaves out",
			edits: []edit{{"<Name>Glasvase Zylinder 30 cm, Bruch</Name>", "<Name>Glasvase Zylinder 30 cm, Bruch</Name><Description>Beim Aufbau des Banketts zerbrochen</Description>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "vat-one-euro-high", about: "the VAT of 19 % (BT-117) one euro too high, the totals with it",
			edits:  []edit{{"<VATAmount>4.90</VATAmount>", "<VATAmount>5.90</VATAmount>"}, {"<VATTotal>8.96</VATTotal>", "<VATTotal>9.96</VATTotal>"}, {"<TotalWithVAT>92.76</TotalWithVAT>", "<TotalWithVAT>93.76</TotalWithVAT>"}, {"<AmountDue>92.76</AmountDue>", "<AmountDue>93.76</AmountDue>"}},
			expect: map[string][]string{"ubl": {"BR-CO-17", "BR-S-09"}, "cii": {"BR-S-09"}}},
		{name: "account-name", about: "the name of the refund account (BT-85), which BASIC leaves out",
			edits: []edit{{"<AccountIdentifier>DE39240501100065117342</AccountIdentifier>", "<AccountIdentifier>DE39240501100065117342</AccountIdentifier><AccountName>Hotel Elbufer GmbH</AccountName>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
	}},
	// Line and document allowances and charges on two rates, a line
	// allowance that rounds half up, a deposit deducted (BT-113) and the
	// rest collected by SEPA direct debit.
	{name: "wedding-caterer-deposit-direct-debit", cius: zugferdEN16931, key: vatKey("DE293716041", "FK-2026-0614"), variants: []scenarioVariant{
		{name: "line-allowance-not-deducted", about: "the buffet line (BT-131) without its allowance deducted, the sums kept",
			edits: []edit{{"<NetAmount>3108.87</NetAmount>", "<NetAmount>3272.50</NetAmount>"}}, expect: rulesFor("BR-CO-10", "BR-S-08")},
		{name: "deposit-not-deducted", about: "an amount due (BT-115) that deducts only 1400.00 of the deposit of 1500.00",
			edits: []edit{{"<AmountDue>4668.93</AmountDue>", "<AmountDue>4768.93</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "allowance-reason", about: "the regular customer allowance without reason and reason code",
			edits: []edit{{"<Reason>Stammkundenrabatt</Reason><ReasonCode>95</ReasonCode>", ""}}, expect: rulesFor("BR-33", "BR-CO-21")},
		{name: "line-charge-reason", about: "the night surcharge of the staff line without reason",
			edits: []edit{{"<Reason>Nachtzuschlag ab 23 Uhr</Reason>", ""}}, expect: rulesFor("BR-44", "BR-CO-24")},
		{name: "allowance-on-wrong-rate", about: "the regular customer allowance put on 19 %, the breakdown kept",
			edits: []edit{{"<VATRate>7</VATRate><Reason>Stammkundenrabatt", "<VATRate>19</VATRate><Reason>Stammkundenrabatt"}}, expect: rulesFor("BR-S-08")},
	}},
	// S and E in one invoice of a seller with only its tax number: counted
	// by BT-32.
	{name: "physio-practice-tax-number-exempt-mixed", cius: zugferdEN16931, key: taxKey("19/283/40517", "PT-26-1107"), variants: []scenarioVariant{
		{name: "exemption", about: "the exempt therapy without exemption reason",
			edits: []edit{{"<ExemptionReason>Steuerfreie Heilbehandlung nach § 4 Nr. 14 Buchst. a UStG</ExemptionReason>", ""}}, expect: rulesFor("BR-E-10")},
		{name: "seller-tax-number", about: "a seller without tax number, VAT identifier or tax representative",
			edits: []edit{{"<TaxRegistrationIdentifier>19/283/40517</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-E-02", "BR-S-02", "BR-S-04")},
		{name: "charge-exempt", about: "the travel charge put on E, the breakdown kept",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate><Reason>Anfahrt", "<VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate><Reason>Anfahrt"}}, expect: rulesFor("BR-E-08", "BR-S-08")},
	}},
	// Many lines with allowances and charges on lines and document and
	// amounts that round half up, paid by card.
	{name: "bike-workshop-fleet-card", cius: zugferdEN16931, key: vatKey("DE481516239", "SW-2026-11-0412"), variants: []scenarioVariant{
		{name: "second-card", about: "a second card (BG-18) in the payment instructions",
			edits: []edit{{"</PaymentCard>", "</PaymentCard><PaymentCard><PrimaryAccountNumber>0815</PrimaryAccountNumber><HolderName>J. Petersen</HolderName></PaymentCard>"}},
			// UBL-SR-54 and CII-SR-495 say what BR-66 says; BR-66 does not
			// fire, as it counts the payment instructions; CII allows one
			// card per payment means in its schema too.
			expect: map[string][]string{"ubl": {"UBL-SR-54"}, "cii": {"(structural)", "CII-SR-495"}}},
		{name: "payment-means-code", about: "a card payment with an empty payment means code (BT-81)",
			edits: []edit{{"<PaymentMeansCode>48</PaymentMeansCode>", "<PaymentMeansCode></PaymentMeansCode>"}},
			// The element is there, so BR-49 holds; R008 of FeRD is a warning.
			expect: rulesFor("BR-CL-16")},
		{name: "express-charge-rate", about: "the express charge at 7 % like the manuals, the breakdown unchanged",
			edits: []edit{{"<VATRate>19</VATRate><Reason>Expresszuschlag", "<VATRate>7</VATRate><Reason>Expresszuschlag"}}, expect: rulesFor("BR-S-08")},
		{name: "allowance-rounded-down", about: "the regular customer allowance cut off to 0.99 instead of rounded to 1.00, the totals kept",
			edits: []edit{{"<DocumentAllowance><Amount>1.00</Amount>", "<DocumentAllowance><Amount>0.99</Amount>"}},
			// BR-S-08 of CEN for UBL allows the taxable amount to differ by
			// less than one unit, the one for CII does not.
			expect: map[string][]string{"ubl": {"BR-CO-11"}, "cii": {"BR-CO-11", "BR-S-08"}}},
	}},
	// A credit note for two invoices (two BG-3; the CII of CEN allows one
	// ram:InvoiceReferencedDocument, ZUGFeRD more) in a currency other
	// than the accounting currency.
	{name: "toy-wholesale-credit-note-usd-two-invoices", cius: zugferdEN16931, key: vatKey("DE527183644", "GS-USD-2026-0142"), variants: []scenarioVariant{
		{name: "accounting-vat-total", about: "the accounting currency (BT-6) without the VAT total in it (BT-111)",
			edits: []edit{{"<VATTotalInAccountingCurrency>196.00</VATTotalInAccountingCurrency>", ""}},
			// BR-DEC-15 of CEN for CII wants a total in the accounting
			// currency with two decimals as soon as there is one in any
			// currency, so it fails too.
			expect: map[string][]string{"ubl": {"BR-53"}, "cii": {"BR-53", "BR-DEC-15"}}},
		{name: "second-preceding-number", about: "the second preceding invoice with its date but without number (BT-25)",
			edits:  []edit{{"<Reference>RE-USD-2026-1044</Reference>", ""}},
			expect: map[string][]string{"ubl": {"BR-55", "UBL-SR-07"}, "cii": {"BR-55", "FX-SCH-A-000415"}}},
		{name: "refund-account", about: "a refund by SEPA credit transfer without the account (BT-84)",
			edits:  []edit{{"<AccountIdentifier>DE50760501010007364829</AccountIdentifier>", ""}},
			expect: map[string][]string{"ubl": {"BR-50"}, "cii": {"BR-50", "BR-61", "CII-SR-470"}}},
	}},
	// Three supporting documents: two embedded, one external. EN 16931
	// does not check a charge against its base and percentage, so a base
	// of the expenses that includes the copies (5 % of 20977.10 is not
	// 1040.00) is no variant.
	{name: "architect-final-fee-attachments", cius: zugferdEN16931, key: vatKey("DE618033981", "HI-2026-0219"), variants: []scenarioVariant{
		{name: "attachment-filename", about: "the embedded photo without file name",
			edits:  []edit{{` filename="aufmass-giebel.png"`, ""}},
			expect: map[string][]string{"ubl": {"UBL-DT-07"}, "cii": {"(structural)", "CII-DT-106", "FX-SCH-A-000286"}}},
		{name: "attachment-reference", about: "the external plans without the identifier of the supporting document (BT-122)",
			edits:  []edit{{"<Reference>PLANSATZ-A-2026-11</Reference>", ""}},
			expect: map[string][]string{"ubl": {"BR-52"}, "cii": {"BR-52", "FX-SCH-A-000563"}}},
	}},
	// An XRechnung whose only service dates are the periods of its lines.
	{name: "xrechnung-music-school-line-periods", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: taxKey("60/231/14408", "KW-2026-11-0087"), variants: []scenarioVariant{
		{name: "line-period", about: "the sheet music without period, so no line, no period and no delivery date of the document date the service",
			edits: []edit{{"<BillingPeriod><StartDate>2026-11-03</StartDate><EndDate>2026-11-03</EndDate></BillingPeriod>", ""}}, expect: rulesFor("BR-DE-TMP-32"), warn: true},
		{name: "creditor-identifier", about: "a direct debit without the creditor identifier (BT-90)",
			edits: []edit{{"<CreditorIdentifier>DE90ZZZ0000412345</CreditorIdentifier>", ""}}, expect: rulesFor("BR-DE-30"), reject: true},
		{name: "exempt-rate", about: "the orchestra exempt (E) with a VAT rate of 7 %",
			edits: []edit{{"<VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate></VATInformation>\n    <ItemInformation><Name>Leitung", "<VATCategoryCode>E</VATCategoryCode><VATRate>7</VATRate></VATInformation>\n    <ItemInformation><Name>Leitung"}}, expect: rulesFor("BR-E-05")},
	}},
	// XRechnung releases by issue date: the same rules of KoSIT change
	// from one release to the next, and the issue date (BT-2) selects
	// the release.
	{name: "xrechnung-2024-translation-agency", cius: map[string]string{"ubl": "XRechnung 3.0.2", "cii": "XRechnung 3.0.2"}, key: vatKey("DE407182632", "LN-2024-1187"), variants: []scenarioVariant{
		{name: "seller-address-warning", about: "no electronic address of the seller (BT-34), a warning in CII before 20 November 2024",
			edits: []edit{{`<ElectronicAddress schemeID="EM">rechnung@lingua-nord.example</ElectronicAddress>`, ""}}, expect: rulesFor("PEPPOL-EN16931-R020"), only: "cii", warn: true},
		{name: "seller-address", about: "no electronic address of the seller (BT-34), an error in UBL already",
			edits: []edit{{`<ElectronicAddress schemeID="EM">rechnung@lingua-nord.example</ElectronicAddress>`, ""}}, expect: rulesFor("PEPPOL-EN16931-R020"), only: "ubl", reject: true},
		{name: "buyer-reference", about: "no buyer reference (BT-10), though the Leitweg-ID is the buyer's electronic address",
			edits: []edit{{"<BuyerReference>02000000-LSB-UEB-24</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
		// The rules of Peppol were warnings in CII until 2.2.0, and
		// PEPPOL-EN16931-R120 came to CII only with 2.6.0.
		{name: "line-allowance-amount", about: "the line allowance 0.05 short of 10 % of its base, the line net amount unchanged",
			edits: []edit{{"<Amount>55.25</Amount>", "<Amount>55.20</Amount>"}}, expect: rulesFor("PEPPOL-EN16931-R040", "PEPPOL-EN16931-R120"), only: "ubl", reject: true},
		{name: "line-allowance-amount-warning", about: "the line allowance 0.05 short of 10 % of its base, the line net amount unchanged",
			edits: []edit{{"<Amount>55.25</Amount>", "<Amount>55.20</Amount>"}}, expect: rulesFor("PEPPOL-EN16931-R040"), only: "cii", warn: true},
	}},
	{name: "xrechnung-2025-print-credit-note", cius: map[string]string{"ubl": "XRechnung 3.0.2 HF Fall 24", "cii": "XRechnung 3.0.2 HF Fall 24"}, key: taxKey("143/552/81077", "GS-2025-0007"), variants: []scenarioVariant{
		{name: "seller-address", about: "no electronic address of the seller (BT-34), an error in CII too from 20 November 2024",
			edits: []edit{{`<ElectronicAddress schemeID="EM">buchhaltung@isarbogen-druck.example</ElectronicAddress>`, ""}}, expect: rulesFor("PEPPOL-EN16931-R020"), reject: true},
		{name: "payment-instructions", about: "no payment instructions (BG-16) for the refund",
			edits: []edit{{"<PaymentMeansCode>58</PaymentMeansCode>\n    <RemittanceInformation>GS-2025-0007</RemittanceInformation>\n    <CreditTransfer><AccountIdentifier>DE76430609670098765432</AccountIdentifier><AccountName>Stadtkasse München</AccountName></CreditTransfer>", ""}, {"<PaymentInstructions>\n    \n  </PaymentInstructions>\n", ""}}, expect: rulesFor("BR-DE-1"), reject: true},
	}},
	{name: "xrechnung-2025-surveyor-attachment", cius: map[string]string{"ubl": "XRechnung 3.0.2 HF Spring 25", "cii": "XRechnung 3.0.2 HF Spring 25"}, key: vatKey("DE529301479", "VB-2025-0213"), variants: []scenarioVariant{
		{name: "attachment-url", about: "the report at a URL without scheme (BT-124), a warning in this release",
			edits: []edit{{"<ExternalLocation>https://albkante-vermessung.example/", "<ExternalLocation>albkante-vermessung.example/"}}, expect: rulesFor("BR-TMP-2"), warn: true},
		{name: "prepaid-amount", about: "an advance payment of 1,100.00 the amount due (BT-115) does not account for",
			edits: []edit{{"<PaidAmount>1000.00</PaidAmount>", "<PaidAmount>1100.00</PaidAmount>"}}, expect: rulesFor("BR-CO-16")},
	}},
	{name: "xrechnung-2026-carsharing-direct-debit", cius: map[string]string{"ubl": "XRechnung 3.0.2 Winter 2025/26 Bugfix", "cii": "XRechnung 3.0.2 Winter 2025/26 Bugfix"}, key: vatKey("DE618420759", "SM-2026-02-04471"), variants: []scenarioVariant{
		{name: "no-period", about: "no invoicing period, delivery date or line period",
			edits: []edit{{"<Delivery>\n    <BillingPeriod><StartDate>2026-02-01</StartDate><EndDate>2026-02-28</EndDate></BillingPeriod>\n  </Delivery>\n", ""}}, expect: rulesFor("BR-DE-TMP-32"), warn: true},
		{name: "attachment-url", about: "the log at a URL without scheme (BT-124), still a warning in this release",
			edits: []edit{{"<ExternalLocation>https://stadtmobil-leine.example/", "<ExternalLocation>stadtmobil-leine.example/"}}, expect: rulesFor("BR-TMP-2"), warn: true},
		{name: "mandate", about: "a direct debit without the mandate reference (BT-89)",
			edits: []edit{{"<MandateReference>SML-FK-0019</MandateReference>", ""}}, expect: rulesFor("PEPPOL-EN16931-R061"), reject: true},
	}},
	// Releases of CEN by issue date: up to 1.3.16 the CII stylesheet
	// knows the withdrawn country AN instead of SS, 1.3.17 aligned it with
	// UBL.
	{name: "medical-export-nairobi-cen-1316", key: vatKey("DE730519286", "EX-2026-0611"), variants: []scenarioVariant{
		{name: "delivery-country-ss", about: "the delivery to Juba, South Sudan (SS), which the CII of CEN 1.3.16 does not know",
			edits: []edit{{"<City>Mombasa</City><PostCode>80100</PostCode><CountryCode>KE</CountryCode>", "<City>Juba</City><CountryCode>SS</CountryCode>"}}, expect: rulesFor("BR-CL-14"), only: "cii"},
		{name: "buyer-country-an", about: "the buyer in Willemstad, Netherlands Antilles (AN), which the UBL of CEN 1.3.16 does not know",
			edits: []edit{{"<City>Nairobi</City><PostCode>00100</PostCode><CountryCode>KE</CountryCode>", "<City>Willemstad</City><CountryCode>AN</CountryCode>"}}, expect: rulesFor("BR-CL-14"), only: "ubl"},
	}},
	{name: "medical-export-juba-cen-1317", cius: zugferdEN16931, key: vatKey("DE730519286", "EX-2026-1187"), variants: []scenarioVariant{
		{name: "delivery-country-an", about: "the delivery to Willemstad, Netherlands Antilles (AN), which CEN 1.3.17 knows in neither syntax",
			edits: []edit{{"<Line1>Juba Teaching Hospital, Lager 3</Line1><City>Juba</City><CountryCode>SS</CountryCode>", "<Line1>Juba Teaching Hospital, Lager 3</Line1><City>Willemstad</City><CountryCode>AN</CountryCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-14"}, "cii": {"BR-CL-14", "FX-SCH-A-000586"}}},
	}},
	// The Spanish exemption codes (VATEX-ES-n) came with CEN 1.3.17.
	{name: "madrid-dental-clinic-cen-1316", key: vatKey("ESB86412079", "CDR-2026-0938"), variants: []scenarioVariant{
		{name: "exemption-code-es", about: "the exemption coded VATEX-ES-IVA20, which CEN 1.3.16 does not know yet",
			edits: []edit{{"<ExemptionReasonCode>VATEX-EU-132-1E<", "<ExemptionReasonCode>VATEX-ES-IVA20<"}}, expect: rulesFor("BR-CL-22")},
	}},
	{name: "madrid-dental-clinic-vatex-es-cen-1317", key: vatKey("ESB86412079", "CDR-2026-1041"), variants: []scenarioVariant{
		{name: "exemption-code", about: "the exemption coded VATEX-ES-IVA99, a code of no list",
			edits: []edit{{"<ExemptionReasonCode>VATEX-ES-IVA20<", "<ExemptionReasonCode>VATEX-ES-IVA99<"}}, expect: rulesFor("BR-CL-22")},
		{name: "exemption-reason", about: "the exempt breakdown with neither exemption reason nor code",
			edits: []edit{{"<ExemptionReason>Exenta, art. 20.Uno.3º LIVA</ExemptionReason><ExemptionReasonCode>VATEX-ES-IVA20</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-E-10")},
	}},
	{name: "xrechnung-2026-hospital-laundry-instalment", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE314528677", "TW-2026-11-0418"), variants: []scenarioVariant{
		{name: "business-process", about: "an XRechnung without business process (BT-23)",
			edits:  []edit{{"<BusinessProcess>urn:fdc:peppol.eu:2017:poacc:billing:01:1.0</BusinessProcess>", ""}},
			expect: rulesFor("PEPPOL-EN16931-R001"), reject: true},
		{name: "base-quantity-price", about: "the work wear at 64.60 per 100 pieces, the line net amount (BT-131) still at 64.50",
			edits: []edit{{"<NetPrice>64.50</NetPrice>", "<NetPrice>64.60</NetPrice>"}},
			// PEPPOL-EN16931-R120 is a warning in XRechnung.
			expect: rulesFor("PEPPOL-EN16931-R120"), warn: true},
		{name: "charge-percentage", about: "the energy surcharge at 2.6 % of its base, its amount still at 2.5 %",
			edits:  []edit{{"<Percentage>2.5</Percentage>", "<Percentage>2.6</Percentage>"}},
			expect: rulesFor("PEPPOL-EN16931-R040"), reject: true},
		{name: "paid-amount", about: "an instalment (BT-113) the amount due (BT-115) does not account for",
			edits:  []edit{{"<PaidAmount>9000.00</PaidAmount>", "<PaidAmount>9500.00</PaidAmount>"}},
			expect: rulesFor("BR-CO-16")},
	}},
	{name: "ceuta-ship-chandler-credit-note-81", cius: zugferdEN16931, key: vatKey("ESB51023877", "SNE-AB-26/0093"), variants: []scenarioVariant{
		{name: "ipsi-line-rate", about: "the returned gloves at 3 %, for which the credit note has no breakdown",
			edits: []edit{{"<VATCategoryCode>M</VATCategoryCode><VATRate>10</VATRate></VATInformation>\n    <ItemInformation><Name>Guantes", "<VATCategoryCode>M</VATCategoryCode><VATRate>3</VATRate></VATInformation>\n    <ItemInformation><Name>Guantes"}},
			// EN 16931 has no rule that a rate of M in a line has a breakdown
			// of its own: only the taxable amount at 10 % no longer adds up.
			// The CII Schematron of CEN never reports BR-IP-08 (see
			// canary-islands), so in CII the credit note passes.
			expect: rulesFor("BR-IP-08"), only: "ubl"},
	}},
	// Outside XRechnung no rule asks a direct debit for its mandate
	// reference (BT-89), see xrechnung-direct-debit.
	{name: "water-utility-metered-services-82", cius: zugferdEN16931, key: vatKey("DE281063496", "WA-2026-0417733"), variants: []scenarioVariant{
		{name: "settlement-period", about: "a settlement period (BG-14) that ends before it starts",
			edits:  []edit{{"<StartDate>2025-12-01</StartDate><EndDate>2026-11-30</EndDate></BillingPeriod>\n    <Address>", "<StartDate>2026-11-30</StartDate><EndDate>2025-12-01</EndDate></BillingPeriod>\n    <Address>"}},
			expect: rulesFor("BR-29")},
		{name: "standpipe-period", about: "the standpipe's line period (BG-26) ending before it starts",
			edits:  []edit{{"<StartDate>2026-04-07</StartDate><EndDate>2026-04-27</EndDate>", "<StartDate>2026-04-27</StartDate><EndDate>2026-04-07</EndDate>"}},
			expect: rulesFor("BR-30")},
	}},
	{name: "xrechnung-2026-school-roof-partial-final-876", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE273849154", "DH-2026-0311-SR"), variants: []scenarioVariant{
		{name: "type-code", about: "the type code 82 (a metered services invoice), which EN 16931 allows and XRechnung does not",
			edits:  []edit{{"<DocumentTypeCode>876</DocumentTypeCode>", "<DocumentTypeCode>82</DocumentTypeCode>"}},
			expect: rulesFor("BR-DE-17"), warn: true},
		{name: "allowance-base", about: "the discount of 3 % without its base amount (BT-93)",
			edits:  []edit{{"<BaseAmount>79407.60</BaseAmount>", ""}},
			expect: rulesFor("PEPPOL-EN16931-R041"), reject: true},
	}},
	// CEN 1.3.16 names the IGIC rules BR-AF (1.3.17 BR-IG, see
	// canary-restaurant-supplies).
	{name: "lanzarote-car-hire-corrective-igic-cen-1316", cius: zugferdEN16931, key: vatKey("ESB35618404", "RCL-2026-0907-R"), variants: []scenarioVariant{
		{name: "igic-breakdown", about: "the two breakdowns of IGIC given as the category S",
			edits:  []edit{{"<VATCategoryCode>L</VATCategoryCode><VATRate>7</VATRate></VATBreakdown>", "<VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate></VATBreakdown>"}, {"<VATCategoryCode>L</VATCategoryCode><VATRate>15</VATRate></VATBreakdown>", "<VATCategoryCode>S</VATCategoryCode><VATRate>15</VATRate></VATBreakdown>"}},
			expect: map[string][]string{"ubl": {"BR-AF-01", "BR-S-01", "BR-S-08"}, "cii": {"BR-S-08"}}},
		{name: "igic-vat", about: "the IGIC at 7 % in the breakdown (BT-117) 9.00 too high, the totals following it",
			edits: []edit{{"<VATAmount>130.35</VATAmount>", "<VATAmount>139.35</VATAmount>"}, {"<VATTotal>248.07</VATTotal>", "<VATTotal>257.07</VATTotal>"}, {"<TotalWithVAT>3321.10</TotalWithVAT>", "<TotalWithVAT>3330.10</TotalWithVAT>"}, {"<AmountDue>3321.10</AmountDue>", "<AmountDue>3330.10</AmountDue>"}},
			// In CII only the Schematron of ZUGFeRD reports BR-CO-17, and none
			// BR-AF-09 (see canary-islands).
			expect: rulesFor("BR-AF-09", "BR-CO-17"), only: "ubl"},
		{name: "exemption-reason", about: "the exempt insurance with neither exemption reason nor code",
			edits:  []edit{{"<ExemptionReason>Exento, art. 10.Uno.16º Ley 20/1991</ExemptionReason>", ""}},
			expect: rulesFor("BR-E-10")},
		{name: "preceding-invoice", about: "the corrected invoice named without its number (BT-25), only its date",
			edits:  []edit{{"<Reference>RCL-2026-0907</Reference>", ""}},
			expect: map[string][]string{"ubl": {"BR-55", "UBL-SR-07"}, "cii": {"BR-55", "FX-SCH-A-000415"}}},
	}},
	// CEN 1.3.17 names the IPSI rules BR-IP (1.3.16 BR-AG, see
	// melilla-air-conditioning).
	{name: "ceuta-ship-chandler-ipsi-cen-1317", cius: zugferdEN16931, key: vatKey("ESB51023877", "SNE-26/1187"), variants: []scenarioVariant{
		{name: "ipsi-breakdown", about: "the three breakdowns of IPSI given as the category S",
			edits:  []edit{{"<VATCategoryCode>M</VATCategoryCode><VATRate>10</VATRate></VATBreakdown>", "<VATCategoryCode>S</VATCategoryCode><VATRate>10</VATRate></VATBreakdown>"}, {"<VATCategoryCode>M</VATCategoryCode><VATRate>3</VATRate></VATBreakdown>", "<VATCategoryCode>S</VATCategoryCode><VATRate>3</VATRate></VATBreakdown>"}, {"<VATCategoryCode>M</VATCategoryCode><VATRate>0.5</VATRate></VATBreakdown>", "<VATCategoryCode>S</VATCategoryCode><VATRate>0.5</VATRate></VATBreakdown>"}},
			expect: map[string][]string{"ubl": {"BR-IP-01", "BR-S-01", "BR-S-08"}, "cii": {"BR-S-08"}}},
		{name: "ipsi-taxable", about: "the breakdown at 3 % without the port access charge, its VAT and the totals following it",
			edits: []edit{{"<TaxableAmount>619.07</TaxableAmount><VATAmount>18.57</VATAmount>", "<TaxableAmount>594.07</TaxableAmount><VATAmount>17.82</VATAmount>"}, {"<VATTotal>105.61</VATTotal>", "<VATTotal>104.86</VATTotal>"}, {"<TotalWithVAT>1691.99</TotalWithVAT>", "<TotalWithVAT>1691.24</TotalWithVAT>"}, {"<AmountDue>1191.99</AmountDue>", "<AmountDue>1191.24</AmountDue>"}},
			// The CII Schematron of CEN never reports BR-IP-08 (see
			// canary-islands).
			expect: rulesFor("BR-IP-08"), only: "ubl"},
		{name: "ipsi-vat", about: "the IPSI at 10 % in the breakdown (BT-117) 9.00 too high, the totals following it",
			edits: []edit{{"<VATAmount>86.53</VATAmount>", "<VATAmount>95.53</VATAmount>"}, {"<VATTotal>105.61</VATTotal>", "<VATTotal>114.61</VATTotal>"}, {"<TotalWithVAT>1691.99</TotalWithVAT>", "<TotalWithVAT>1700.99</TotalWithVAT>"}, {"<AmountDue>1191.99</AmountDue>", "<AmountDue>1200.99</AmountDue>"}},
			// CEN allows a VAT amount to be off by up to 1.00, so 0.10 would
			// pass. In CII only the Schematron of ZUGFeRD reports BR-CO-17,
			// and none BR-IP-09 (see canary-restaurant-supplies).
			expect: rulesFor("BR-CO-17", "BR-IP-09"), only: "ubl"},
		{name: "ipsi-vat-ferd", about: "the IPSI at 10 % in the breakdown (BT-117) 9.00 too high, the totals following it, which only ZUGFeRD finds in CII",
			edits:  []edit{{"<VATAmount>86.53</VATAmount>", "<VATAmount>95.53</VATAmount>"}, {"<VATTotal>105.61</VATTotal>", "<VATTotal>114.61</VATTotal>"}, {"<TotalWithVAT>1691.99</TotalWithVAT>", "<TotalWithVAT>1700.99</TotalWithVAT>"}, {"<AmountDue>1191.99</AmountDue>", "<AmountDue>1200.99</AmountDue>"}},
			expect: rulesFor("BR-CO-17"), only: "cii", reject: true},
		{name: "ipsi-seller-vat", about: "IPSI from a seller without VAT identifier (BT-31), only a register entry",
			edits: []edit{{"<VATIdentifier>ESB51023877</VATIdentifier>", ""}},
			// The CII Schematron of CEN 1.3.17 checks the category M under
			// the ids of IGIC (BR-IG), the copy of CEN in ZUGFeRD under the
			// old ids (BR-AG): the mirror of canary-restaurant-supplies.
			expect: map[string][]string{"ubl": {"BR-IP-02", "BR-IP-03", "BR-IP-04"}, "cii": {"BR-AG-02", "BR-AG-03", "BR-AG-04", "BR-IG-02", "BR-IG-03", "BR-IG-04"}}},
	}},
	// A collective invoice with VAT due on payment (BT-8 432), allowances
	// and charges on lines and the document, a return as a negative line,
	// a VAT amount rounded half up and a partial payment (BT-113).
	{name: "pharmacy-wholesale-payment-date-vat", cius: zugferdEN16931, key: vatKey("DE271828180", "PGW-2026-11-30117"), variants: []scenarioVariant{
		{name: "allowance-total", about: "a sum of allowances (BT-107) without the bonus at 7 %",
			edits: []edit{{"<AllowanceTotal>31.58</AllowanceTotal>", "<AllowanceTotal>24.34</AllowanceTotal>"}}, expect: rulesFor("BR-CO-11", "BR-CO-13")},
		{name: "return-sign", about: "the return as a positive line net amount (BT-131), the sum of lines (BT-106) and the breakdown unchanged",
			edits: []edit{{"<NetAmount>-94.40</NetAmount>", "<NetAmount>94.40</NetAmount>"}}, expect: rulesFor("BR-CO-10", "BR-S-08")},
		{name: "partial-payment", about: "an amount due (BT-115) that ignores the partial payment (BT-113)",
			edits: []edit{{"<AmountDue>1304.62</AmountDue>", "<AmountDue>1804.62</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "tax-point-date", about: "a tax point date (BT-7) besides the code for VAT due on payment (BT-8)",
			edits: []edit{{"<TaxPointDateCode>432</TaxPointDateCode>", "<TaxPointDate>2026-11-30</TaxPointDate><TaxPointDateCode>432</TaxPointDateCode>"}}, expect: rulesFor("BR-CO-03")},
		{name: "classification-scheme", about: "the substance classified by its ATC code under a scheme ATC, which UNTDID 7143 does not list",
			edits: []edit{{`<ClassificationIdentifier schemeID="HS">28170000</ClassificationIdentifier>`, `<ClassificationIdentifier schemeID="ATC">D02AB</ClassificationIdentifier>`}},
			// FeRD allows only the codes of UNTDID 7143 as well.
			expect: map[string][]string{"ubl": {"BR-CL-13"}, "cii": {"BR-CL-13", "FX-SCH-A-000297"}}},
		{name: "breakdown-rounded-down", about: "the VAT at 19 % in the breakdown (BT-117) rounded down to 227.52: CEN tolerates the rounding (BR-CO-17), not the sum differing from the VAT total (BT-110)",
			edits: []edit{{"<VATAmount>227.53</VATAmount>", "<VATAmount>227.52</VATAmount>"}}, expect: rulesFor("BR-CO-14")},
	}},
	// The invoice of pharmacy-wholesale-payment-date-vat cancelled by a
	// credit note under its own number: the same key, so one document.
	{name: "pharmacy-wholesale-cancellation-same-number", cius: zugferdEN16931, key: vatKey("DE271828180", "PGW-2026-11-30117")},
	// An XRechnung credit note with one preceding invoice, exempt and taxed
	// lines, an allowance in E and an embedded CSV beside a linked document.
	{name: "xrechnung-2026-adult-education-credit-note", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE161803398", "BL-GS-2026-0031"), variants: []scenarioVariant{
		{name: "exemption-reason", about: "the exempt course days without exemption reason (BT-120) or code (BT-121)",
			edits: []edit{{"<ExemptionReason>Steuerfrei nach § 4 Nr. 21 Buchst. a Doppelbuchst. bb UStG</ExemptionReason>", ""}}, expect: rulesFor("BR-E-10")},
		{name: "exempt-rate", about: "an exempt course day with a VAT rate of 7 %",
			edits: []edit{{"<NetPrice>1240.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate>", "<NetPrice>1240.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>7</VATRate>"}}, expect: rulesFor("BR-E-05")},
		{name: "allowance-category", about: "the framework discount in S at 19 % instead of E, the breakdown unchanged",
			edits: []edit{{"<VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate><Reason>Rahmenvertragsrabatt", "<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate><Reason>Rahmenvertragsrabatt"}}, expect: rulesFor("BR-E-08", "BR-S-08")},
		{name: "attachment-mime", about: "the list of participants embedded as text/plain, which EN 16931 does not allow",
			edits: []edit{{`mimeCode="text/csv"`, `mimeCode="text/plain"`}}, expect: rulesFor("BR-CL-24")},
		{name: "attachment-filename", about: "the cancellation notice embedded under the file name of the list of participants",
			edits: []edit{{"<ExternalLocation>https://bildungswerk-leinetal.example/firmen/RV-FB18-2026-004/ausfall-2026-10.pdf</ExternalLocation>", `<Attachment mimeCode="text/csv" filename="teilnehmende-ausfall.csv">QXVzZmFsbDsyMDI2LTEwLTEyCg==</Attachment>`}}, expect: rulesFor("BR-DE-22"), reject: true},
		{name: "buyer-reference", about: "no buyer reference (BT-10), the Leitweg-ID only as electronic address",
			edits: []edit{{"<BuyerReference>03241001-PERS-FB18</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
	}},
	// A freight invoice (780) with one line per tour, percentages on lines
	// and on the document and a negative line.
	{name: "road-haulier-freight-invoice-780", cius: zugferdEN16931, key: vatKey("DE141421358", "FR-2026-11-0784"), variants: []scenarioVariant{
		{name: "charge-total", about: "a sum of charges (BT-108) without the diesel floater",
			edits: []edit{{"<ChargeTotal>378.49</ChargeTotal>", "<ChargeTotal>0.00</ChargeTotal>"}}, expect: rulesFor("BR-CO-12", "BR-CO-13")},
		{name: "allowance-reason", about: "the goodwill allowance without reason (BT-97) or reason code (BT-98)",
			edits: []edit{{"<Reason>Kulanz verspätete Zustellung 12.11.2026</Reason>", ""}}, expect: rulesFor("BR-33", "BR-CO-21")},
		{name: "object-scheme", about: "a waybill number under a scheme (BT-128-1) of no list",
			edits: []edit{{`<ObjectIdentifier schemeID="AAM">TO-26-11-0352</ObjectIdentifier>`, `<ObjectIdentifier schemeID="WAY">TO-26-11-0352</ObjectIdentifier>`}},
			// CEN names BT-18 in its message, FeRD checks the list too.
			expect: map[string][]string{"ubl": {"BR-CL-07"}, "cii": {"BR-CL-07", "FX-SCH-A-000617"}}},
		{name: "type-code", about: "a type code (BT-3) that UNTDID 1001 does not list for invoices or credit notes",
			edits:  []edit{{"<DocumentTypeCode>780</DocumentTypeCode>", "<DocumentTypeCode>781</DocumentTypeCode>"}},
			expect: map[string][]string{"ubl": {"BR-CL-01"}, "cii": {"BR-CL-01", "FX-SCH-A-000555"}}},
	}},
	// An insurer's invoice (575): exempt premiums and the insurance tax,
	// which is no VAT, as a charge in E; keyed by the tax number.
	{name: "insurer-fleet-premium-575", cius: zugferdEN16931, key: taxKey("60/231/40877", "BR-2027-KF-0061174"), variants: []scenarioVariant{
		{name: "insurance-tax-rate", about: "the insurance tax as a charge in E at a VAT rate of 19 %",
			edits: []edit{{"<VATRate>0</VATRate><Reason>Versicherungsteuer", "<VATRate>19</VATRate><Reason>Versicherungsteuer"}}, expect: rulesFor("BR-E-07")},
		{name: "insurance-tax-as-vat", about: "the insurance tax given as VAT total (BT-110) as well, the breakdown without VAT",
			edits: []edit{{"<VATTotal>0.00</VATTotal>", "<VATTotal>1570.80</VATTotal>"}},
			// The CII Schematron of CEN lets BR-CO-15 pass when the
			// grand total (BT-112) equals the total without VAT (BT-109),
			// whatever the VAT total.
			expect: map[string][]string{"ubl": {"BR-CO-14", "BR-CO-15"}, "cii": {"BR-CO-14"}}},
		{name: "seller-tax-number", about: "an exempt insurer without its tax number (BT-32) or a VAT identifier",
			edits: []edit{{"<TaxRegistrationIdentifier>60/231/40877</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-E-02", "BR-E-04")},
	}},
	// An intra-community supply of seed priced per 100 kg (base quantity),
	// with allowances and charges on lines and the document, all in K, paid
	// by a credit transfer (30) with a BIC.
	{name: "seed-cooperative-intra-community-netherlands", cius: zugferdEN16931, key: vatKey("DE264319077", "SG-2026-11-0457"), variants: []scenarioVariant{
		{name: "line-rate", about: "the barley in K at a VAT rate of 19 %, the breakdown unchanged",
			edits: []edit{{"<NetPrice>88.40</NetPrice><BaseQuantity>100</BaseQuantity><BaseQuantityUnitCode>KGM</BaseQuantityUnitCode></PriceDetails>\n    <VATInformation><VATCategoryCode>K</VATCategoryCode><VATRate>0</VATRate>", "<NetPrice>88.40</NetPrice><BaseQuantity>100</BaseQuantity><BaseQuantityUnitCode>KGM</BaseQuantityUnitCode></PriceDetails>\n    <VATInformation><VATCategoryCode>K</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-IC-05")},
		// The code of an export (VATEX-EU-G) in K is no finding of CEN:
		// no rule ties the exemption reason code to the category.
		{name: "exemption-reason", about: "the intra-community supply without exemption reason (BT-120) or code (BT-121)",
			edits: []edit{{"<ExemptionReason>Steuerfreie innergemeinschaftliche Lieferung nach § 4 Nr. 1 Buchst. b UStG</ExemptionReason><ExemptionReasonCode>VATEX-EU-IC</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-IC-10")},
		{name: "buyer-vat", about: "the Dutch farm without its VAT identifier (BT-48)",
			edits: []edit{{"<VATIdentifier>NL812345678B01</VATIdentifier>", ""}}, expect: rulesFor("BR-IC-02", "BR-IC-03", "BR-IC-04")},
	}},
	// An XRechnung with two accounts to pay to (BG-17 twice), line
	// periods for subscriptions, a price of four decimals and an embedded
	// and a linked attachment.
	{name: "xrechnung-2026-library-supplier-two-accounts", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE527193461", "BS-RE-2026-11-2093"), variants: []scenarioVariant{
		{name: "second-account", about: "the second account without its IBAN (BT-84), only the account name",
			edits: []edit{{"<AccountIdentifier>DE62370400440532013001</AccountIdentifier>", ""}},
			// The mappings write the account without identifier as an empty
			// element, which Peppol forbids in UBL (XRechnung takes the rule
			// over); the CII Schematron counts it as an account without IBAN.
			expect: map[string][]string{"ubl": {"BR-50", "PEPPOL-EN16931-R008"}, "cii": {"BR-50", "BR-61", "CII-SR-470"}}},
		{name: "charge-rate", about: "the shipping charged at 7 % instead of 19 %, the breakdown unchanged",
			edits: []edit{{"<VATRate>19</VATRate><Reason>Versand</Reason>", "<VATRate>7</VATRate><Reason>Versand</Reason>"}}, expect: rulesFor("BR-S-08")},
		{name: "seller-telephone", about: "the seller's contact without telephone (BT-42)",
			edits: []edit{{"<Telephone>+49 221 4980 3310</Telephone>", ""}}, expect: rulesFor("BR-DE-6"), reject: true},
	}},
	// A seller with only a tax number (BT-32) and a buyer with a VAT
	// identifier: counted by the seller's tax number.
	{name: "translator-tax-number-copyright-licence", cius: zugferdEN16931, key: taxKey("21/609/44718", "UE-2026-031"), variants: []scenarioVariant{
		{name: "no-seller-identifier", about: "the translator without tax number (BT-32), so without any VAT identifier of the seller",
			edits: []edit{{"<TaxRegistrationIdentifier>21/609/44718</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-S-02")},
		{name: "buyer-vat-prefix", about: "the publisher's VAT identifier without the country prefix",
			edits: []edit{{"<VATIdentifier>DE318572046</VATIdentifier>", "<VATIdentifier>318572046</VATIdentifier>"}}, expect: rulesFor("BR-CO-09")},
	}},
	// The same seller, a number that differs only by its hyphen: another
	// document for the server.
	{name: "translator-number-without-hyphen", cius: zugferdEN16931, key: taxKey("21/609/44718", "UE2026-031")},
	// Dental work at 7 % besides goods at 19 %, a percentage allowance and
	// a charge on the document, collected by SEPA direct debit.
	{name: "dental-lab-prostheses-direct-debit", cius: zugferdEN16931, key: vatKey("DE409277168", "DL-2026-11-0815"), variants: []scenarioVariant{
		// EN 16931 asks for neither the mandate reference (BT-89) nor the
		// creditor identifier (BT-90) of a direct debit, only Peppol and
		// XRechnung do, so leaving them out here is no finding.
		{name: "allowance-total", about: "a sum of allowances (BT-107) without the practice discount",
			edits: []edit{{"<AllowanceTotal>27.92</AllowanceTotal>", "<AllowanceTotal>0.00</AllowanceTotal>"}}, expect: rulesFor("BR-CO-11", "BR-CO-13")},
		{name: "payment-means", about: "a payment means code (BT-81) 590, which UNTDID 4461 does not list",
			edits:  []edit{{"<PaymentMeansCode>59</PaymentMeansCode>", "<PaymentMeansCode>590</PaymentMeansCode>"}},
			expect: map[string][]string{"ubl": {"BR-CL-16"}, "cii": {"BR-CL-16", "FX-SCH-A-000609"}}},
		{name: "unit-code", about: "the alloy in a unit GRAMM, which UN/ECE Recommendation 20 does not list",
			edits:  []edit{{"<UnitCode>GRM</UnitCode>", "<UnitCode>GRAMM</UnitCode>"}},
			expect: map[string][]string{"ubl": {"BR-CL-23"}, "cii": {"BR-CL-23", "FX-SCH-A-000613"}}},
	}},
	// Norway, outside the EU: Norwegian kroner, the rates 15 %, 25 % and
	// 12 %, VAT identifiers with the suffix MVA (BR-INVOCHECK-1 knows only
	// the EU states) and a domestic credit transfer to an account number
	// that is no IBAN.
	{name: "norwegian-seafood-nok-three-rates", cius: zugferdEN16931, key: vatKey("NO914778271MVA", "LS-2026-11-0738"), variants: []scenarioVariant{
		{name: "breakdown-rate", about: "the breakdown of the fishing trip at 11 % while its line is at 12 %",
			edits: []edit{{"<VATRate>12</VATRate></VATBreakdown>", "<VATRate>11</VATRate></VATBreakdown>"}}, expect: rulesFor("BR-CO-17", "BR-S-08", "BR-S-09")},
		{name: "line-allowance-reason", about: "the volume discount on the skrei with neither reason (BT-139) nor reason code (BT-140)",
			edits: []edit{{"<Reason>Volumrabatt over 400 kg</Reason><ReasonCode>95</ReasonCode>", ""}}, expect: rulesFor("BR-42", "BR-CO-23")},
	}},
	// Forints paid in cash, the amount due rounded to 5 forints (BT-114).
	{name: "hungarian-bakery-huf-cash-rounding", cius: zugferdEN16931, key: vatKey("HU13762548", "SZP-2026/01893"), variants: []scenarioVariant{
		{name: "rounding", about: "the amount due rounded to 5 forints without the rounding amount (BT-114)",
			edits: []edit{{"<RoundingAmount>-1.89</RoundingAmount>", ""}}, expect: rulesFor("BR-CO-16")},
		{name: "seller-vat-check-digit", about: "the bakery's VAT identifier with a wrong check digit",
			edits: []edit{{"<VATIdentifier>HU13762548</VATIdentifier>", "<VATIdentifier>HU13762549</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	// A hire invoice (387) with document and line periods, a line charge,
	// a line allowance, an advance deducted and a SEPA direct debit.
	{name: "scaffolding-hire-387-direct-debit", cius: zugferdEN16931, key: vatKey("DE456123788", "GV-MR-2026-1104"), variants: []scenarioVariant{
		{name: "line-period", about: "the hire of the scaffold for a period that ends before it starts",
			edits: []edit{{"<NetAmount>2432.00</NetAmount>\n    <BillingPeriod><StartDate>2026-10-05</StartDate><EndDate>2026-11-01</EndDate>", "<NetAmount>2432.00</NetAmount>\n    <BillingPeriod><StartDate>2026-11-01</StartDate><EndDate>2026-10-05</EndDate>"}}, expect: rulesFor("BR-30")},
		{name: "line-charge-reason", about: "the surcharge for the slope with neither reason (BT-144) nor reason code (BT-145)",
			edits: []edit{{"<Reason>Erschwerniszuschlag Hanglage</Reason>", ""}}, expect: rulesFor("BR-44", "BR-CO-24")},
		{name: "paid-amount", about: "an advance of 3500.00 the amount due does not account for",
			edits: []edit{{"<PaidAmount>3000.00</PaidAmount>", "<PaidAmount>3500.00</PaidAmount>"}}, expect: rulesFor("BR-CO-16")},
	}},
	// A factored invoice (393): the factoring bank is the payee (BG-10).
	{name: "austrian-costume-maker-factored-393", cius: zugferdEN16931, key: vatKey("ATU58392171", "WT-2026-0612"), variants: []scenarioVariant{
		{name: "type-code", about: "a document type 3930, which UNTDID 1001 does not list",
			edits:  []edit{{"<DocumentTypeCode>393</DocumentTypeCode>", "<DocumentTypeCode>3930</DocumentTypeCode>"}},
			expect: map[string][]string{"ubl": {"BR-CL-01"}, "cii": {"BR-CL-01", "FX-SCH-A-000555"}}},
		{name: "allowance-reason", about: "the trade fair discount with neither reason (BT-97) nor reason code (BT-98)",
			edits: []edit{{"<Reason>Messerabatt Herbstmesse</Reason><ReasonCode>95</ReasonCode>", ""}}, expect: rulesFor("BR-33", "BR-CO-21")},
	}},
	// Standard rate and the domestic reverse charge for scrap (AE) in one
	// invoice in Czech crowns, an allowance in AE and a tax point date.
	{name: "czech-scrap-dealer-czk-domestic-reverse-charge", cius: zugferdEN16931, key: vatKey("CZ45193622", "2026110417"), variants: []scenarioVariant{
		{name: "allowance-category", about: "the deduction for impurities at 21 % instead of in the reverse charge, the breakdown unchanged",
			edits: []edit{{"<VATCategoryCode>AE</VATCategoryCode><VATRate>0</VATRate><Reason>", "<VATCategoryCode>S</VATCategoryCode><VATRate>21</VATRate><Reason>"}}, expect: rulesFor("BR-AE-08", "BR-S-08")},
		{name: "buyer-vat-check-digit", about: "the steelworks' VAT identifier with a wrong check digit",
			edits: []edit{{"<VATIdentifier>CZ62830147</VATIdentifier>", "<VATIdentifier>CZ62830148</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "tax-point-code", about: "a tax point date code (BT-8) besides the tax point date (BT-7)",
			edits: []edit{{"<TaxPointDate>2026-11-27</TaxPointDate>", "<TaxPointDate>2026-11-27</TaxPointDate><TaxPointDateCode>35</TaxPointDateCode>"}}, expect: rulesFor("BR-CO-03")},
	}},
	// The hire invoice sent again with the tax number only: keyed by
	// BT-32 instead of BT-31, so another document for the server.
	{name: "resend-scaffolding-tax-number-only", cius: zugferdEN16931, key: taxKey("249/118/30715", "GV-MR-2026-1104")},
	// The Norwegian invoice sent again, the VAT identifier with spaces and
	// dots, the number in lower case: the same document.
	{name: "resend-norwegian-seafood", cius: zugferdEN16931, key: vatKey("NO 914.778.271 MVA", "ls-2026-11-0738")},
	// A lease invoice (394) with an exempt insurance besides the rents,
	// collected by direct debit (49).
	{name: "forklift-lease-394-insurance-exempt", cius: zugferdEN16931, key: vatKey("DE273184599", "HK-MV-2026-12-0318"), variants: []scenarioVariant{
		{name: "insurance-zero-rated", about: "the insurance as zero rated (Z) on its line, still exempt (E) in the breakdown",
			edits: []edit{{"<VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate></VATInformation>", "<VATInformation><VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate></VATInformation>"}},
			// CEN reports BR-E-01 (an E breakdown without E line) in CII only.
			expect: map[string][]string{"ubl": {"BR-E-08", "BR-Z-01"}, "cii": {"BR-E-01", "BR-E-08", "BR-Z-01"}}},
		{name: "insurance-taxed", about: "the insurance at 19 % on its line, still exempt in the breakdown",
			edits: []edit{{"<VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate></VATInformation>", "<VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>19</VATRate></VATInformation>"}}, expect: rulesFor("BR-E-05")},
	}},
	// Its corrected invoice (384) in XRechnung, collected by SEPA direct
	// debit: the variants pin which payment groups XRechnung allows per
	// payment means (BR-DE-23 to BR-DE-25).
	{name: "xrechnung-2026-forklift-lease-corrected-384", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE273184599", "HK-MV-2026-11-0291-K"), variants: []scenarioVariant{
		{name: "no-mandate-group", about: "a SEPA direct debit (59) without the direct debit group (BG-19)",
			edits: []edit{{"<DirectDebit><MandateReference>HK-RV-KS-004</MandateReference><CreditorIdentifier>DE11ZZZ00000815347</CreditorIdentifier><DebitedAccountIdentifier>DE35500400000716244900</DebitedAccountIdentifier></DirectDebit>", ""}}, expect: rulesFor("BR-DE-25-a", "PEPPOL-EN16931-R061"), reject: true},
		{name: "direct-debit-and-account", about: "a SEPA direct debit (59) that names an account to pay to (BG-17) as well",
			edits: []edit{{"<DirectDebit>", "<CreditTransfer><AccountIdentifier>DE70520500000183742611</AccountIdentifier></CreditTransfer><DirectDebit>"}}, expect: rulesFor("BR-DE-25-b"), reject: true},
		{name: "card-with-mandate", about: "the payment means a card (48) without card (BG-18), the mandate still there",
			edits: []edit{{"<PaymentMeansCode>59</PaymentMeansCode>", "<PaymentMeansCode>48</PaymentMeansCode>"}}, expect: rulesFor("BR-DE-24-a", "BR-DE-24-b"), reject: true},
		{name: "credit-transfer-with-mandate", about: "the payment means a SEPA credit transfer (58) without account (BG-17), the mandate still there",
			edits: []edit{{"<PaymentMeansCode>59</PaymentMeansCode>", "<PaymentMeansCode>58</PaymentMeansCode>"}},
			// CEN checks the account to pay to in UBL (BR-61), in CII the
			// identifier of an account (CII-SR-470), as in ciuscases_test.go.
			expect: map[string][]string{"ubl": {"BR-61", "BR-DE-23-a", "BR-DE-23-b"}, "cii": {"BR-DE-23-a", "BR-DE-23-b", "CII-SR-470"}}},
		{name: "lease-type", about: "the correction sent as a lease invoice (394), a type XRechnung does not list",
			edits: []edit{{"<DocumentTypeCode>384</DocumentTypeCode>", "<DocumentTypeCode>394</DocumentTypeCode>"}}, expect: rulesFor("BR-DE-17"), warn: true},
	}},
	// A consignment invoice (395) at 19 % and 7 % with a price per ten
	// pieces, a gross price, a line allowance, a line charge, a return
	// with a negative quantity and allowance and charge on the document.
	{name: "hospital-consignment-stock-395", cius: zugferdEN16931, key: vatKey("DE819473626", "KL-2026-11-0047"), variants: []scenarioVariant{
		{name: "crutches-at-19", about: "the crutches at 19 % on their line, the breakdown unchanged",
			edits: []edit{{"<ReasonCode>95</ReasonCode></Allowance>\n    <PriceDetails><NetPrice>23.40</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>", "<ReasonCode>95</ReasonCode></Allowance>\n    <PriceDetails><NetPrice>23.40</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "charge-without-category", about: "the restocking charge on the document without VAT category (BT-102)",
			edits: []edit{{"<Amount>7.50</Amount><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>", "<Amount>7.50</Amount><VATRate>19</VATRate>"}},
			// The schema of the profile and FeRD require the category in CII.
			expect: map[string][]string{"ubl": {"BR-37", "BR-S-08"}, "cii": {"(structural)", "BR-37", "BR-S-08", "FX-SCH-A-000481"}}},
	}},
	// A pallet pool's balance in BASIC with a return as a negative
	// quantity and a price per 100 pieces; see zugferd-basic-hotel. BASIC
	// leaves out the seller's item identifier (BT-155) but keeps line
	// periods (BG-26).
	{name: "zugferd-basic-pallet-pool-balance", cius: map[string]string{"cii": "ZUGFeRD 2.5.2 BASIC"}, key: vatKey("DE362904175", "PK-2026-11-0733"), variants: []scenarioVariant{
		{name: "item-attribute", about: "an attribute of the pallets (BG-32), which BASIC leaves out",
			edits: []edit{{"<Name>Euro-Palette, nicht getauscht</Name>", "<Name>Euro-Palette, nicht getauscht</Name><Attribute><Name>Qualität</Name><Value>Klasse A</Value></Attribute>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "allowance-base", about: "the framework allowance computed from the Euro pallets only (440.30 x 2.5 % = 11.01), the totals with it",
			edits: []edit{{"<DocumentAllowance><Amount>3.15</Amount><BaseAmount>126.08</BaseAmount>", "<DocumentAllowance><Amount>11.01</Amount><BaseAmount>440.30</BaseAmount>"}, {"<AllowanceTotal>3.15</AllowanceTotal>", "<AllowanceTotal>11.01</AllowanceTotal>"}}, expect: rulesFor("BR-CO-13", "BR-S-08")},
	}},
	// An XRechnung mixing reverse charge on mobile devices (§ 13b Abs. 2
	// Nr. 10 UStG, AE) with accessories, services and a licence at 19 % in
	// one invoice, the discount on the devices only, an embedded CSV and a
	// linked delivery note.
	{name: "xrechnung-2026-mobile-devices-13b-mixed", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE274619034", "NL-RE-2026-11-2207"), variants: []scenarioVariant{
		{name: "tablets-at-19", about: "the tablets in reverse charge at 19 % on their line",
			edits: []edit{{"<NetPrice>412.90</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>AE</VATCategoryCode><VATRate>0</VATRate>", "<NetPrice>412.90</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>AE</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-AE-05")},
		{name: "buyer-vat", about: "reverse charge to a buyer without VAT identifier (BT-48)",
			edits: []edit{{"<VATIdentifier>DE135820461</VATIdentifier>", ""}}, expect: rulesFor("BR-AE-02", "BR-AE-03")},
		{name: "exemption-reason", about: "the breakdown of AE with neither exemption reason (BT-120) nor its code (BT-121)",
			edits: []edit{{"<ExemptionReason>Steuerschuldnerschaft des Leistungsempfängers (§ 13b Abs. 2 Nr. 10 UStG)</ExemptionReason><ExemptionReasonCode>VATEX-EU-AE</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-AE-10")},
		{name: "discount-in-s", about: "the project discount on the devices put in the category S at 19 %, the breakdowns unchanged",
			edits: []edit{{"<Percentage>2</Percentage><VATCategoryCode>AE</VATCategoryCode><VATRate>0</VATRate>", "<Percentage>2</Percentage><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-AE-08", "BR-S-08")},
		{name: "attachment-type", about: "the serial numbers embedded as a ZIP archive, a MIME code EN 16931 does not allow",
			edits: []edit{{`mimeCode="text/csv" filename="seriennummern-2207.csv"`, `mimeCode="application/zip" filename="seriennummern-2207.zip"`}}, expect: rulesFor("BR-CL-24")},
	}},
	// A Swedish credit note in euros with the VAT again in kronor (BT-6,
	// BT-111), the invoice it corrects (BG-3), three rates and VAT of half
	// a cent rounded up.
	{name: "swedish-publisher-credit-note-eur-sek", cius: zugferdEN16931, key: vatKey("SE556784312201", "KF-2026-0412"), variants: []scenarioVariant{
		{name: "kronor-decimals", about: "the VAT total in kronor (BT-111) unrounded to three decimals",
			edits: []edit{{"<VATTotalInAccountingCurrency>1635.48</VATTotalInAccountingCurrency>", "<VATTotalInAccountingCurrency>1635.476</VATTotalInAccountingCurrency>"}},
			// UBL checks the decimals of every amount (UBL-DT-01), CEN's
			// CII rules those of the total in the accounting currency.
			expect: map[string][]string{"ubl": {"UBL-DT-01"}, "cii": {"BR-DEC-15"}}},
		// BR-CO-17 allows a VAT amount of a breakdown to differ by up to
		// one unit from its rate times its base: 25.99 instead of 26.00
		// passes, 27.10 does not.
		{name: "vat-beyond-tolerance", about: "the VAT at 6 % of 433.25 (25.995) as 27.10, the totals with it",
			edits: []edit{{"<VATAmount>26.00</VATAmount>", "<VATAmount>27.10</VATAmount>"}, {"<VATTotal>148.36</VATTotal>", "<VATTotal>149.46</VATTotal>"}, {"<TotalWithVAT>1185.71</TotalWithVAT>", "<TotalWithVAT>1186.81</TotalWithVAT>"}, {"<AmountDue>1185.71</AmountDue>", "<AmountDue>1186.81</AmountDue>"}}, expect: rulesFor("BR-CO-17", "BR-S-09")},
		{name: "lunch-at-6", about: "the lunches at 6 % on their line, the breakdown of 12 % unchanged",
			edits: []edit{{"<NetPrice>31.50</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>12</VATRate>", "<NetPrice>31.50</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>6</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "allowance-rate", about: "the handling fee at 9 %, a rate without breakdown",
			edits: []edit{{"<VATRate>6</VATRate><Reason>Returhanteringsavgift", "<VATRate>9</VATRate><Reason>Returhanteringsavgift"}}, expect: rulesFor("BR-S-08")},
	}},
	// A caterer with only a tax number (BT-32) and the supplier number the
	// buyer gave her (BT-29, which BR-CO-26 wants without BT-30 or BT-31):
	// food at 7 %, drinks and service at 19 %, eleven lines with a weight
	// rounded half up, a discount on the food only, a deposit deducted and
	// the rest by card.
	{name: "caterer-food-7-drinks-19-tax-number-card", cius: zugferdEN16931, key: taxKey("43/112/04718", "2026-0318"), variants: []scenarioVariant{
		{name: "cheese-unrounded", about: "the cheese platter's amount (BT-131) unrounded, 495.975",
			edits:  []edit{{"<NetAmount>495.98</NetAmount>", "<NetAmount>495.975</NetAmount>"}},
			expect: map[string][]string{"ubl": {"BR-DEC-23", "UBL-DT-01"}, "cii": {"BR-DEC-23"}}},
		{name: "deposit-not-deducted", about: "the deposit (BT-113) given but not deducted from the amount due (BT-115)",
			edits: []edit{{"<AmountDue>5652.49</AmountDue>", "<AmountDue>7652.49</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "softdrinks-at-7", about: "the soft drinks at 7 % like the food, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>4.20</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>", "<NetPrice>4.20</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "seller-tax-number", about: "the caterer without tax number, so with neither VAT identifier nor tax number, and not countable",
			edits: []edit{{"<TaxRegistrationIdentifier>43/112/04718</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-S-02", "BR-S-03", "BR-S-04")},
		{name: "seller-identifier", about: "the caterer without the supplier number the buyer gave her (BT-29): with only a tax number nothing identifies the seller to the buyer",
			edits: []edit{{"<Identifier>K-70418</Identifier>", ""}}, expect: rulesFor("BR-CO-26")},
	}},
	// A Slovak hotel at the three rates of 2025 (5, 19 and 23 %), an early
	// booking discount on the accommodation only, an advance payment
	// deducted and a VAT of half a cent rounded up.
	{name: "slovak-mountain-hotel-retreat-three-rates", cius: zugferdEN16931, key: vatKey("SK2120458736", "2026001947"), variants: []scenarioVariant{
		{name: "seller-vat-check", about: "a Slovak VAT identifier of the seller (BT-31) not divisible by 11",
			edits: []edit{{"<VATIdentifier>SK2120458736</VATIdentifier>", "<VATIdentifier>SK2120458737</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "accommodation-at-10", about: "the accommodation at 10 %, the reduced rate before 2025, its breakdown at 5 % unchanged",
			edits: []edit{{"<NetPrice>68.40</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>5</VATRate>", "<NetPrice>68.40</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>10</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "equipment-charge-reason", about: "the charge for the equipment on the conference room's line without reason (BT-144) or code (BT-145)",
			edits: []edit{{"<Charge><Amount>45.00</Amount><Reason>Projektor a ozvučenie</Reason></Charge>", "<Charge><Amount>45.00</Amount></Charge>"}}, expect: rulesFor("BR-44", "BR-CO-24")},
		{name: "advance-not-deducted", about: "the advance payment deducted twice from the amount due (BT-115)",
			edits: []edit{{"<AmountDue>5893.63</AmountDue>", "<AmountDue>3393.63</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
	}},
	// The caterer's invoice sent again with her tax number in the federal
	// format of ELSTER: the same tax number, another key.
	{name: "resend-caterer-tax-number-federal-format", cius: zugferdEN16931, key: taxKey("2243011204718", "2026-0318")},
	// An intra-community supply of wine (K) and, in the same invoice, a
	// tasting and a night at the winery in Germany at 19 % and 7 % (S).
	{name: "winery-belgium-intra-community-tasting", cius: zugferdEN16931, key: vatKey("DE319472857", "WG-2026-0587"), variants: []scenarioVariant{
		{name: "riesling-at-19", about: "the Riesling in the category K at 19 % on its line",
			edits: []edit{{"<NetPrice>8.90</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>K</VATCategoryCode><VATRate>0</VATRate>", "<NetPrice>8.90</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>K</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-IC-05")},
		{name: "buyer-vat", about: "the intra-community supply to a buyer without VAT identifier (BT-48)",
			edits: []edit{{"<VATIdentifier>BE0471826311</VATIdentifier>", ""}}, expect: rulesFor("BR-IC-02", "BR-IC-04")},
		{name: "freight-at-19", about: "the freight at 19 % (S), the breakdowns unchanged",
			edits: []edit{{"<Amount>95.00</Amount><VATCategoryCode>K</VATCategoryCode><VATRate>0</VATRate>", "<Amount>95.00</Amount><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-IC-08", "BR-S-08")},
	}},
	// An Irish co-operative's month of farm supplies at every Irish rate in
	// one invoice (23, 13.5 and 4.8 %, Z and E), an amount and a VAT of half
	// a cent rounded up, a deposit deducted and the rest by direct debit.
	{name: "irish-farm-coop-five-breakdowns-direct-debit", cius: zugferdEN16931, key: vatKey("IE6433435NF", "BC-26-11-04172"), variants: []scenarioVariant{
		{name: "fertiliser-unrounded", about: "the fertiliser's amount (BT-131) unrounded, 1072.225",
			edits: []edit{{"<NetAmount>1072.23</NetAmount>", "<NetAmount>1072.225</NetAmount>"}},
			// CEN's UBL rule BR-Z-08 adds the zero-rated lines as they are
			// (3644.675 against 3644.67), its CII rule allows a difference below one.
			expect: map[string][]string{"ubl": {"BR-DEC-23", "BR-Z-08", "UBL-DT-01"}, "cii": {"BR-DEC-23"}}},
		{name: "calves-at-13-5", about: "the calves at 13.5 % on their line, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>410.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>4.8</VATRate>", "<NetPrice>410.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>13.5</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "zero-rated-reason", about: "the zero-rated breakdown with an exemption reason, which Z must not have",
			edits: []edit{{"<VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate></VATBreakdown>", "<VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate><ExemptionReason>Zero-rated animal feed and fertiliser</ExemptionReason></VATBreakdown>"}}, expect: rulesFor("BR-Z-10")},
		{name: "rebate-exempt", about: "the loyalty rebate on the feed put in the category E, the breakdowns unchanged",
			edits: []edit{{"<Percentage>1.5</Percentage><VATCategoryCode>Z</VATCategoryCode>", "<Percentage>1.5</Percentage><VATCategoryCode>E</VATCategoryCode>"}}, expect: rulesFor("BR-E-08", "BR-Z-08")},
		{name: "buyer-vat-check", about: "an Irish VAT identifier of the buyer (BT-48) with a wrong check letter",
			edits: []edit{{"<VATIdentifier>IE3628194EA</VATIdentifier>", "<VATIdentifier>IE3628194FA</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	// A Swiss workshop's invoice taxable in Germany, with the German VAT
	// identifier of its tax representative (BT-63) and none of its own:
	// valid, but not countable. Paid in full by card.
	{name: "swiss-watchmaker-tax-representative-card", cius: zugferdEN16931, key: "", variants: []scenarioVariant{
		{name: "representative-vat-check", about: "the tax representative's VAT identifier (BT-63) with a wrong check digit",
			edits: []edit{{"<VATIdentifier>DE284619375</VATIdentifier>", "<VATIdentifier>DE284619376</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "no-representative", about: "the Swiss workshop without tax representative, so with no VAT identifier for the lines (BR-S-02) and the charge (BR-S-04) at 19 % and 7 %",
			edits: []edit{{"<TaxRepresentative>\n    <Name>Bodensee Steuervertretung GmbH</Name>\n    <VATIdentifier>DE284619375</VATIdentifier>\n    <PostalAddress><Line1>Marktstätte 9</Line1><City>Konstanz</City><PostCode>78462</PostCode><CountryCode>DE</CountryCode></PostalAddress>\n  </TaxRepresentative>\n", ""}}, expect: rulesFor("BR-S-02", "BR-S-04")},
		{name: "manual-at-19", about: "the manual at 19 % on its line, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>39.90</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>", "<NetPrice>39.90</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "card-as-credit-transfer", about: "the card payment coded as a SEPA credit transfer (58), without the account to pay to (BT-84)",
			edits: []edit{{"<PaymentMeansCode>48</PaymentMeansCode>", "<PaymentMeansCode>58</PaymentMeansCode>"}},
			// CEN's CII rule BR-61 checks an account that is there; without
			// any account only CII-SR-470 finds the transfer has none.
			expect: map[string][]string{"ubl": {"BR-61"}, "cii": {"CII-SR-470"}}},
		{name: "paid-but-due", about: "paid in full by card (BT-113), yet the whole amount still due (BT-115)",
			edits: []edit{{"<AmountDue>0.00</AmountDue>", "<AmountDue>1821.59</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
	}},
	// The Swiss workshop's invoice sent again with its own German VAT
	// identifier (BT-31): the first was not countable, this one is.
	{name: "resend-swiss-watchmaker-own-vat-id", cius: zugferdEN16931, key: vatKey("DE275193849", "AV-DE-2026-0318")},
	// An XRechnung for a school's class trip: the coach charter at 19 %,
	// the local transfers and the driver's nights at 7 %, two tiers of
	// Skonto, a deposit deducted, an embedded itinerary and a linked
	// passenger list.
	{name: "xrechnung-2026-school-trip-coach-7-and-19", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE294617388", "BR-2026-11-0387"), variants: []scenarioVariant{
		{name: "toll-at-7", about: "the motorway toll at 7 % on its line, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>86.40</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>", "<NetPrice>86.40</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "seller-email", about: "the seller's contact (BG-6) without email address (BT-43)",
			edits: []edit{{"<Email>gruppen@elbreisen-kroeger.example</Email>", ""}}, expect: rulesFor("BR-DE-7"), reject: true},
		{name: "skonto-percent", about: "the first Skonto tier with its percentage without the two decimals XRechnung asks for",
			edits: []edit{{"#SKONTO#TAGE=7#PROZENT=3.00#", "#SKONTO#TAGE=7#PROZENT=3#"}}, expect: rulesFor("BR-DE-18"), reject: true},
		{name: "trip-period-reversed", about: "the invoicing period of the trip (BG-14) ending before it starts",
			edits: []edit{{"<Delivery>\n    <BillingPeriod><StartDate>2026-11-16</StartDate><EndDate>2026-11-20</EndDate></BillingPeriod>", "<Delivery>\n    <BillingPeriod><StartDate>2026-11-20</StartDate><EndDate>2026-11-16</EndDate></BillingPeriod>"}},
			// The line periods no longer lie within it: XRechnung adds the
			// Peppol rules of the start (R110) and the end (R111).
			expect: rulesFor("BR-29", "PEPPOL-EN16931-R110", "PEPPOL-EN16931-R111")},
	}},
	// A dance school with only a tax number in BASIC: a course exempt as
	// training (E) with a company discount on the document, the party at
	// 19 % and the books at 7 %, a deposit deducted.
	{name: "zugferd-basic-dance-school-exempt-courses", cius: map[string]string{"cii": "ZUGFeRD 2.5.2 BASIC"}, key: taxKey("21/815/08150", "TS-2026-0214"), variants: []scenarioVariant{
		{name: "course-at-19", about: "the exempt course with a VAT rate of 19 % on its line",
			edits: []edit{{"<VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate></VATInformation>", "<VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>19</VATRate></VATInformation>"}}, expect: rulesFor("BR-E-05")},
		{name: "discount-at-19", about: "the company discount on the course put in the category S at 19 %, the breakdowns unchanged",
			edits: []edit{{"<Percentage>5</Percentage><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate>", "<Percentage>5</Percentage><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-E-08", "BR-S-08")},
		{name: "no-tax-number", about: "the school without tax number, so with no identifier for its tax at all",
			edits: []edit{{"<TaxRegistrationIdentifier>21/815/08150</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-E-02", "BR-E-03", "BR-S-02")},
		{name: "item-attribute", about: "a size of the shoes as an item attribute (BG-32), which BASIC leaves out",
			edits: []edit{{"<Name>Tanzschuhe Damen, Wildledersohle</Name>", "<Name>Tanzschuhe Damen, Wildledersohle</Name><Attribute><Name>Größe</Name><Value>39</Value></Attribute>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
		{name: "account-name", about: "the name of the account to pay to (BT-85), which BASIC leaves out",
			edits: []edit{{"<AccountIdentifier>DE58760020000012345678</AccountIdentifier>", "<AccountIdentifier>DE58760020000012345678</AccountIdentifier><AccountName>Carla Wiegand</AccountName>"}}, expect: rulesFor("(structural)"), only: "cii", reject: true},
	}},
	// A Portuguese cork stopper maker's invoice: prices per thousand with
	// gross prices and discounts, an amount of a quarter cent and a VAT of
	// half a cent rounded half up, a free line at 0.00, line and document
	// allowances and charges at 23 % and books at 6 %.
	{name: "porto-cork-stoppers-per-thousand-two-rates", cius: zugferdEN16931, key: vatKey("PT507318420", "FT 2026/1847"), variants: []scenarioVariant{
		{name: "seller-vat-check", about: "a Portuguese VAT identifier of the seller (BT-31) with a wrong check digit",
			edits: []edit{{"<VATIdentifier>PT507318420</VATIdentifier>", "<VATIdentifier>PT507318421</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "colmated-unrounded", about: "the colmated stoppers' amount (BT-131) unrounded, 1022.7575",
			edits: []edit{{"<NetAmount>1022.76</NetAmount>", "<NetAmount>1022.7575</NetAmount>"}},
			// UBL's data type rule finds the four decimals too.
			expect: map[string][]string{"ubl": {"BR-DEC-23", "UBL-DT-01"}, "cii": {"BR-DEC-23"}}},
		{name: "books-at-23", about: "the wine guides at 23 % on their line, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>18.87</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>6</VATRate>", "<NetPrice>18.87</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>23</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "line-allowance-reason", about: "the campaign discount on the technical stoppers without reason (BT-139) or code (BT-140)",
			edits: []edit{{"<Reason>Desconto de campanha</Reason><ReasonCode>95</ReasonCode>", ""}}, expect: rulesFor("BR-42", "BR-CO-23")},
		{name: "allowance-total", about: "the sum of allowances (BT-107) without the quantity discount, the totals unchanged",
			edits: []edit{{"<AllowanceTotal>97.59</AllowanceTotal>", "<AllowanceTotal>0.00</AllowanceTotal>"}}, expect: rulesFor("BR-CO-11", "BR-CO-13")},
	}},
	// A violin maker's credit note (381) that pays back part of an advance
	// payment invoice (386) it refers to, less a cancellation fee.
	{name: "cello-maker-advance-refund-credit-note", cius: zugferdEN16931, key: vatKey("DE294371822", "GS-2026-014"), variants: []scenarioVariant{
		{name: "preceding-number", about: "the advance invoice referred to by its date only, without its number (BT-25)",
			edits: []edit{{"<Reference>AZ-2026-0117</Reference>", ""}},
			// The syntax's own rules find the empty reference too.
			expect: map[string][]string{"ubl": {"BR-55", "UBL-SR-07"}, "cii": {"BR-55", "FX-SCH-A-000415"}}},
		{name: "fee-reason", about: "the cancellation fee without reason (BT-97) or code (BT-98)",
			edits: []edit{{"<Reason>Stornogebühr gemäß § 6 des Werkvertrags</Reason>", ""}}, expect: rulesFor("BR-33", "BR-CO-21")},
		{name: "case-at-7", about: "the case's refund at 7 % on its line, the breakdown unchanged",
			edits: []edit{{"<NetPrice>379.65</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>", "<NetPrice>379.65</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "fee-unrounded", about: "the cancellation fee (BT-92) unrounded, 291.465",
			edits: []edit{{"<Amount>291.47</Amount>", "<Amount>291.465</Amount>"}},
			// CEN's CII rule BR-CO-11 adds the allowance as it is (291.465
			// against 291.47); in UBL the data type rule finds the decimals.
			expect: map[string][]string{"ubl": {"BR-DEC-01", "UBL-DT-01"}, "cii": {"BR-CO-11", "BR-DEC-01"}}},
	}},
	// An XRechnung self-billed invoice (389) a state forestry enterprise
	// issues for a contractor with only a tax number (BT-32).
	{name: "xrechnung-2026-forestry-self-billed-389", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: taxKey("151/208/12345", "TF-GS-2026-10-0412"), variants: []scenarioVariant{
		{name: "no-tax-number", about: "the contractor without tax number, so with no identifier for the VAT of 19 %",
			edits: []edit{{"<TaxRegistrationIdentifier>151/208/12345</TaxRegistrationIdentifier>", ""}},
			// XRechnung misses a VAT identifier or tax number too (BR-DE-16).
			expect: rulesFor("BR-DE-16", "BR-S-02", "BR-S-03")},
		{name: "leitweg-id", about: "without the Leitweg-ID as buyer reference (BT-10)",
			edits: []edit{{"<BuyerReference>16-0518-52</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
		{name: "seller-phone", about: "the contractor's contact without telephone number (BT-42)",
			edits: []edit{{"<Telephone>+49 36646 22417</Telephone>", ""}}, expect: rulesFor("BR-DE-6"), reject: true},
		{name: "unit-code", about: "the cubic metres in a unit (BT-130) of no list, FMQ",
			edits: []edit{{"<Quantity>642.35</Quantity>\n    <UnitCode>MTQ</UnitCode>\n    <NetAmount>3982.57</NetAmount>", "<Quantity>642.35</Quantity>\n    <UnitCode>FMQ</UnitCode>\n    <NetAmount>3982.57</NetAmount>"}}, expect: rulesFor("BR-CL-23")},
		{name: "attachment-filename", about: "the tally embedded without file name",
			edits: []edit{{` filename="holzaufnahme-2026-10.csv"`, ""}}, expect: map[string][]string{"ubl": {"UBL-DT-07"}, "cii": {"CII-DT-106"}}},
		{name: "no-supplier-number", about: "the contractor without its supplier number (BT-29), so with no identifier the buyer could find it by: a tax number does not count",
			edits: []edit{{"<Identifier>K-70418</Identifier>", ""}}, expect: rulesFor("BR-CO-26")},
	}},
	// The self-billed invoice sent again, its number in lower case and the
	// tax number with spaces: the server counts it once with the first.
	{name: "resend-forestry-self-billed-spaced", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: taxKey("151 / 208 / 12345", "tf-gs-2026-10-0412")},
	// A hotel bill paid by one card, written by hand to split the payment
	// in UBL and CII over two cards or two direct debit mandates (BR-66
	// and BR-67 of EN 16931, under other rule IDs since CEN 1.3.15),
	// which a BillingDocument cannot hold.
	{name: "handwritten-hotel-split-cards", cius: zugferdEN16931, key: vatKey("DE318527690", "HR-2026-118204"), handwritten: true},
	// A steel stockholder's invoice priced per tonne: quantities in
	// kilograms with a base quantity of 1000 and in tonnes with three
	// decimals, the flame cutting and an alloy surcharge as line charges,
	// a quantity discount on a line, a loyalty discount and the freight on
	// the document, and the VAT due on the delivery date (BT-8).
	{name: "steel-stockholder-tonnes-alloy-surcharge", cius: zugferdEN16931, key: vatKey("DE284573913", "SK-RE-2026-11-2093"), variants: []scenarioVariant{
		{name: "tax-point-both", about: "a VAT point date (BT-7) besides its code (BT-8)",
			edits: []edit{{"<TaxPointDateCode>35</TaxPointDateCode>", "<TaxPointDate>2026-11-24</TaxPointDate><TaxPointDateCode>35</TaxPointDateCode>"}}, expect: rulesFor("BR-CO-03")},
		{name: "alloy-surcharge-reason", about: "the alloy surcharge without reason (BT-144) or code (BT-145)",
			edits: []edit{{"<Reason>Legierungszuschlag 1847,00 EUR/t</Reason>", ""}}, expect: rulesFor("BR-44", "BR-CO-24")},
		{name: "profile-minimum", about: "the specification identifier (BT-24) of the profile MINIMUM of Factur-X, which is no invoice",
			edits: []edit{{"<SpecificationIdentifier>urn:cen.eu:en16931:2017</SpecificationIdentifier>", "<SpecificationIdentifier>urn:factur-x.eu:1p0:minimum</SpecificationIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-4"),
			// In CII the identifier names that profile, so the rules of EN16931
			// do not apply as the CIUS.
			only: "ubl"},
		{name: "tax-point-code", about: "a VAT point date code (BT-8) of no list",
			edits: []edit{{"<TaxPointDateCode>35</TaxPointDateCode>", "<TaxPointDateCode>1</TaxPointDateCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-06"}, "cii": {"BR-CL-06", "FX-SCH-A-000588"}}},
	}},
	// The steel invoice sent again with the VAT identifier in groups and
	// the number in lower case: the server counts it once with the first.
	{name: "resend-steel-stockholder-spaced", cius: zugferdEN16931, key: vatKey("DE 284 573 913", "sk-re-2026-11-2093")},
	// A winery's export invoice in Australian dollars with the VAT in euros
	// (BT-6, BT-111): wines under G, guest rooms at 7 % and breakfasts at
	// 19 %, a deposit deducted and an international credit transfer (30).
	{name: "rheingau-winery-export-aud-guest-rooms", cius: zugferdEN16931, key: vatKey("DE271394650", "WH-EX-2026-0093"), variants: []scenarioVariant{
		{name: "wine-at-19", about: "the Spätburgunder exported (G) with a VAT rate of 19 % on its line",
			edits: []edit{{"<NetPrice>27.40</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>G</VATCategoryCode><VATRate>0</VATRate>", "<NetPrice>27.40</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>G</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-G-05")},
		{name: "buyer-country", about: "the buyer's country (BT-55) as AUS, not of ISO 3166-1 alpha-2",
			edits: []edit{{"<Region>NSW</Region><CountryCode>AU</CountryCode></PostalAddress>", "<Region>NSW</Region><CountryCode>AUS</CountryCode></PostalAddress>"}}, expect: map[string][]string{"ubl": {"BR-CL-14"}, "cii": {"BR-CL-14", "FX-SCH-A-000568"}}},
		{name: "payment-means-code", about: "a payment means code (BT-81) of no list",
			edits: []edit{{"<PaymentMeansCode>30</PaymentMeansCode>", "<PaymentMeansCode>99</PaymentMeansCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-16"}, "cii": {"BR-CL-16", "FX-SCH-A-000609"}}},
		{name: "export-papers-category", about: "the export papers charged without VAT category (BT-102)",
			edits: []edit{{"<Amount>95.00</Amount><VATCategoryCode>G</VATCategoryCode><VATRate>0</VATRate>", "<Amount>95.00</Amount><VATRate>0</VATRate>"}}, expect: map[string][]string{"ubl": {"BR-37", "BR-G-08"}, "cii": {"(structural)", "BR-37", "BR-G-08", "FX-SCH-A-000481"}}},
	}},
	// An XRechnung for a quarter of waste collection with a period per
	// line within the quarter's, three monthly instalments deducted.
	{name: "xrechnung-2026-waste-collection-quarter-prepaid", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE293184768", "RE-Q3-2026-04471"), variants: []scenarioVariant{
		{name: "skip-period-late", about: "the skip's line period (BG-26) ending after the quarter (BG-14)",
			edits: []edit{{"<NetAmount>128.00</NetAmount>\n    <BillingPeriod><StartDate>2026-08-17</StartDate><EndDate>2026-08-21</EndDate>", "<NetAmount>128.00</NetAmount>\n    <BillingPeriod><StartDate>2026-08-17</StartDate><EndDate>2026-10-02</EndDate>"}}, expect: rulesFor("PEPPOL-EN16931-R111"), reject: true},
		{name: "instalments", about: "a paid amount (BT-113) of one instalment only, the amount due (BT-115) unchanged",
			edits: []edit{{"<PaidAmount>1800.00</PaidAmount>", "<PaidAmount>600.00</PaidAmount>"}}, expect: rulesFor("BR-CO-16")},
		{name: "seller-postcode", about: "the seller's address without post code (BT-38)",
			edits: []edit{{"<City>Koblenz</City><PostCode>56070</PostCode>", "<City>Koblenz</City>"}}, expect: rulesFor("BR-DE-4"), reject: true},
		{name: "buyer-city", about: "the buyer's address without city (BT-52)",
			edits: []edit{{"<City>Lahnstein</City>", ""}}, expect: rulesFor("BR-DE-8"), reject: true},
	}},
	// A cash and carry's annual bonus to a grocer as a credit note related
	// to financial adjustments (83), at the two rates of the purchases.
	{name: "cash-and-carry-annual-bonus-credit-note-83", cius: zugferdEN16931, key: vatKey("DE247183906", "BG-2026-00418"), variants: []scenarioVariant{
		{name: "food-bonus-at-19", about: "the bonus on the food at 19 % on its line, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>2107.81</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>", "<NetPrice>2107.81</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "bonus-period-reversed", about: "the bonus period (BG-14) ending before it starts",
			edits: []edit{{"<StartDate>2026-01-01</StartDate><EndDate>2026-11-30</EndDate>", "<StartDate>2026-11-30</StartDate><EndDate>2026-01-01</EndDate>"}}, expect: rulesFor("BR-29")},
		{name: "grocer-account", about: "the transfer of the bonus without the grocer's account (BT-84)",
			edits: []edit{{"<AccountIdentifier>DE94370501980019274466</AccountIdentifier>", ""}}, expect: map[string][]string{"ubl": {"BR-50"}, "cii": {"BR-50", "BR-61", "CII-SR-470"}}},
		{name: "vat-total", about: "the VAT total (BT-110) of the food bonus only",
			edits: []edit{{"<VATTotal>208.68</VATTotal>", "<VATTotal>147.55</VATTotal>"}}, expect: rulesFor("BR-CO-14", "BR-CO-15")},
	}},
	// An XRechnung of a locksmith with only a tax number for a night call,
	// paid on site by debit card (55): a night surcharge as a line charge
	// in percent, the whole amount paid and nothing due.
	{name: "xrechnung-2026-locksmith-night-call-girocard-55", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: taxKey("32/218/40917", "2026-1187"), variants: []scenarioVariant{
		{name: "no-card", about: "payment by debit card (55) without the card's information (BG-18)",
			edits: []edit{{"<PaymentCard><PrimaryAccountNumber>8812</PrimaryAccountNumber><HolderName>Stadt Neuwied</HolderName></PaymentCard>", ""}}, expect: rulesFor("BR-DE-24-a"), reject: true},
		{name: "card-and-account", about: "payment by debit card (55) with a credit transfer account (BG-17) besides the card",
			edits: []edit{{"<HolderName>Stadt Neuwied</HolderName></PaymentCard>", "<HolderName>Stadt Neuwied</HolderName></PaymentCard><CreditTransfer><AccountIdentifier>DE31570501200000184411</AccountIdentifier></CreditTransfer>"}}, expect: rulesFor("BR-DE-24-b"), reject: true},
		{name: "surcharge-percent", about: "the night surcharge of 51.00 given as 40 % of 102.00",
			edits: []edit{{"<Percentage>50</Percentage>", "<Percentage>40</Percentage>"}}, expect: rulesFor("PEPPOL-EN16931-R040"), reject: true},
		{name: "paid-short", about: "a paid amount (BT-113) of 309.08, the amount due (BT-115) still 0.00",
			edits: []edit{{"<PaidAmount>390.08</PaidAmount>", "<PaidAmount>309.08</PaidAmount>"}}, expect: rulesFor("BR-CO-16")},
	}},
	// A farmer taxed at the average rates of § 24 UStG: hay, straw and
	// their delivery at the flat rate of 7.8 %, with only a tax number and
	// the farm number as the seller's identifier (BT-29).
	{name: "flat-rate-farmer-hay-straw-7-8", cius: zugferdEN16931, key: taxKey("53/104/27719", "2026/37"), variants: []scenarioVariant{
		{name: "straw-at-7", about: "the straw at 7 % on its line, the breakdown at 7.8 % unchanged",
			edits: []edit{{"<NetPrice>95.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7.8</VATRate>", "<NetPrice>95.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "vat-at-7", about: "the breakdown's VAT (BT-117) and the VAT total computed at 7 % (160.36)",
			edits: []edit{{"<VATAmount>178.68</VATAmount>", "<VATAmount>160.36</VATAmount>"}, {"<VATTotal>178.68</VATTotal>", "<VATTotal>160.36</VATTotal>"}, {"<TotalWithVAT>2469.48</TotalWithVAT>", "<TotalWithVAT>2451.16</TotalWithVAT>"}, {"<AmountDue>2469.48</AmountDue>", "<AmountDue>2451.16</AmountDue>"}}, expect: rulesFor("BR-CO-17", "BR-S-09")},
		{name: "no-tax-number", about: "the farmer without tax number, so with no identifier for the VAT of 7.8 %",
			edits: []edit{{"<TaxRegistrationIdentifier>53/104/27719</TaxRegistrationIdentifier>", ""}}, expect: rulesFor("BR-S-02")},
		{name: "no-farm-number", about: "the farmer without the farm number (BT-29): a tax number does not identify a seller",
			edits: []edit{{"<Identifier>276 03 358 0417</Identifier>", ""}}, expect: rulesFor("BR-CO-26")},
	}},
	// A Dutch bicycle shop: a cargo bike and a lock at 21 % with an
	// allowance and a charge on their lines, repairs at 9 %, a battery
	// returned from the preceding invoice as a negative line, an allowance
	// and a charge on the document in the two rates and a deposit deducted.
	{name: "dutch-bike-shop-returned-battery-9-21", cius: zugferdEN16931, key: vatKey("NL814739027B01", "F2026-1187"), variants: []scenarioVariant{
		{name: "battery-at-9", about: "the returned battery credited at 9 % on its line, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>289.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>21</VATRate>", "<NetPrice>289.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>9</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "battery-not-deducted", about: "a sum of the line net amounts (BT-106) without the returned battery (3597.35)",
			edits: []edit{{"<LineNetTotal>3308.35</LineNetTotal>", "<LineNetTotal>3597.35</LineNetTotal>"}}, expect: rulesFor("BR-CO-10", "BR-CO-13")},
		{name: "allowance-total", about: "an allowance total (BT-107) of 0.00 besides the regular customer allowance of 17.68",
			edits: []edit{{"<AllowanceTotal>17.68</AllowanceTotal>", "<AllowanceTotal>0.00</AllowanceTotal>"}}, expect: rulesFor("BR-CO-11", "BR-CO-13")},
		{name: "deposit-not-deducted", about: "the deposit of 500.00 as paid (BT-113), the amount due (BT-115) still the whole 4004.97",
			edits: []edit{{"<AmountDue>3504.97</AmountDue>", "<AmountDue>4004.97</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "line-charge-reason", about: "the charge for the frame registration on the lock's line without reason or reason code",
			edits: []edit{{"<Charge><Amount>7.50</Amount><Reason>Framenummer registratie</Reason></Charge>", "<Charge><Amount>7.50</Amount></Charge>"}}, expect: rulesFor("BR-44", "BR-CO-24")},
	}},
	// An XRechnung of tree care for a city's parks under a framework
	// contract won in a tender lot: an allowance and a charge on two
	// lines, the contract's allowance on the document, the felling list
	// embedded as CSV and the park as invoiced object (BT-18).
	{name: "xrechnung-2026-park-tree-care-felling-list", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE297318461", "BP-2026-0318"), variants: []scenarioVariant{
		{name: "felling-list-zip", about: "the felling list embedded as a ZIP file, a MIME code (BT-125) no list allows",
			edits: []edit{{`mimeCode="text/csv" filename="faellliste-2026-11.csv"`, `mimeCode="application/zip" filename="faellliste-2026-11.zip"`}}, expect: rulesFor("BR-CL-24")},
		{name: "no-leitweg-id", about: "no buyer reference (BT-10), the Leitweg-ID only in the buyer's electronic address",
			edits: []edit{{"<BuyerReference>06611000-UGA-09</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
		{name: "seller-phone", about: "the seller's contact (BG-6) without telephone number (BT-42)",
			edits: []edit{{"<Telephone>+49 561 7398410</Telephone>", ""}}, expect: rulesFor("BR-DE-6"), reject: true},
		{name: "contract-allowance-4", about: "the contract's allowance stated as 4 % of its base, its amount still 3 %",
			edits: []edit{{"<Percentage>3</Percentage>", "<Percentage>4</Percentage>"}}, expect: rulesFor("PEPPOL-EN16931-R040"), reject: true},
		{name: "felling-allowance-reason", about: "the allowance for the timber on the felling line without reason or reason code",
			edits: []edit{{"<Allowance><Amount>90.00</Amount><Reason>Verwertung Stammholz durch Auftragnehmer</Reason></Allowance>", "<Allowance><Amount>90.00</Amount></Allowance>"}}, expect: rulesFor("BR-42", "BR-CO-23")},
		{name: "vat-on-gross-lines", about: "the VAT (BT-117, BT-110) computed on the line total before the contract's allowance (663.29)",
			edits: []edit{{"<VATAmount>643.39</VATAmount>", "<VATAmount>663.29</VATAmount>"}, {"<VATTotal>643.39</VATTotal>", "<VATTotal>663.29</VATTotal>"}, {"<TotalWithVAT>4029.67</TotalWithVAT>", "<TotalWithVAT>4049.57</TotalWithVAT>"}, {"<AmountDue>4029.67</AmountDue>", "<AmountDue>4049.57</AmountDue>"}}, expect: rulesFor("BR-CO-17", "BR-S-09")},
	}},
	// A Belgian caterer's staff party in the three Belgian rates: dinner
	// and waiters at 12 % with a group allowance on the line (180.625
	// rounded half up), drinks and tableware with a breakage charge at
	// 21 %, sandwiches taken away at 6 %, travel costs on the document at
	// 12 %, collected by SEPA direct debit (59).
	{name: "belgian-caterer-event-12-21-6-direct-debit", cius: zugferdEN16931, key: vatKey("BE0471832546", "2026/0874"), variants: []scenarioVariant{
		{name: "sandwiches-at-12", about: "the sandwiches taken away at 12 % on their line, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>6.75</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>6</VATRate>", "<NetPrice>6.75</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>12</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "travel-at-21", about: "the travel costs charged at 21 % on the document, the breakdowns unchanged",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>12</VATRate><Reason>Verplaatsingskosten</Reason>", "<VATCategoryCode>S</VATCategoryCode><VATRate>21</VATRate><Reason>Verplaatsingskosten</Reason>"}}, expect: rulesFor("BR-S-08")},
		{name: "group-allowance-rounded-down", about: "the group allowance rounded down to 180.62 and the dinner's line to 3431.88, the totals unchanged",
			// The breakdown of 12 % is a cent off its lines too: CEN checks
			// BR-S-08 in CII exactly, in UBL only to within one unit of the
			// currency.
			edits: []edit{{"<NetAmount>3431.87</NetAmount>\n    <Allowance><Amount>180.63</Amount>", "<NetAmount>3431.88</NetAmount>\n    <Allowance><Amount>180.62</Amount>"}}, expect: map[string][]string{"ubl": {"BR-CO-10"}, "cii": {"BR-CO-10", "BR-S-08"}}},
		{name: "breakage-charge-total", about: "the line charge for breakage counted again as a charge total (BT-108) of 88.40",
			edits: []edit{{"<ChargeTotal>65.00</ChargeTotal>", "<ChargeTotal>88.40</ChargeTotal>"}}, expect: rulesFor("BR-CO-12", "BR-CO-13")},
		{name: "legal-registration-scheme", about: "the seller's company number under a scheme (KBO) of no list",
			edits: []edit{{`<LegalRegistrationIdentifier schemeID="0208">0471832546</LegalRegistrationIdentifier>`, `<LegalRegistrationIdentifier schemeID="KBO">0471832546</LegalRegistrationIdentifier>`}}, expect: map[string][]string{"ubl": {"BR-CL-11"}, "cii": {"BR-CL-11", "FX-SCH-A-000581"}}},
	}},
	// The Belgian invoice sent again, the VAT identifier with a space and
	// dots: the same document.
	{name: "resend-belgian-caterer-dotted", cius: zugferdEN16931, key: vatKey("BE 0471.832.546", "2026/0874")},
	// A driving school trains a haulier's drivers for the licence class CE
	// and as professional drivers, exempt as vocational training (E, with
	// an allowance on the document), besides textbooks at 7 % and the
	// licence class B of an apprentice at 19 %; two instalments paid.
	{name: "driving-school-haulier-ce-exempt-7-19", cius: zugferdEN16931, key: vatKey("DE318520475", "FS-2026-0442"), variants: []scenarioVariant{
		{name: "class-b-exempt", about: "the class B lessons of the apprentice exempt on their line, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>62.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>", "<NetPrice>62.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate>"}}, expect: rulesFor("BR-E-08", "BR-S-08")},
		{name: "exempt-at-19", about: "the CE lessons exempt (E) with a VAT rate of 19 % on their line",
			edits: []edit{{"<NetPrice>89.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate>", "<NetPrice>89.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-E-05")},
		{name: "exemption-reason", about: "the exempt breakdown without exemption reason (BT-120) or code (BT-121)",
			edits: []edit{{"<ExemptionReason>Steuerfrei nach § 4 Nr. 21 Buchst. a Doppelbuchst. bb UStG</ExemptionReason><ExemptionReasonCode>VATEX-EU-132-1I</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-E-10")},
		{name: "exemption-code", about: "an exemption reason code (BT-121) of no list, VATEX-EU-132-1Z",
			edits: []edit{{"<ExemptionReasonCode>VATEX-EU-132-1I</ExemptionReasonCode>", "<ExemptionReasonCode>VATEX-EU-132-1Z</ExemptionReasonCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-22"}, "cii": {"BR-CL-22", "FX-SCH-A-000589"}}},
		{name: "allowance-at-19", about: "the business customers' allowance on the exempt training booked at 19 %, the breakdowns unchanged",
			edits: []edit{{"<VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate><Reason>Firmenkundenrabatt", "<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate><Reason>Firmenkundenrabatt"}}, expect: rulesFor("BR-E-08", "BR-S-08")},
		{name: "one-instalment", about: "only one instalment of 1000.00 as paid (BT-113), the amount due (BT-115) unchanged",
			edits: []edit{{"<PaidAmount>2000.00</PaidAmount>", "<PaidAmount>1000.00</PaidAmount>"}}, expect: rulesFor("BR-CO-16")},
		{name: "course-period-reversed", about: "the period of the further training on its line (BG-26) ending before it starts",
			edits: []edit{{"<StartDate>2026-10-05</StartDate><EndDate>2026-10-09</EndDate>", "<StartDate>2026-10-09</StartDate><EndDate>2026-10-05</EndDate>"}}, expect: rulesFor("BR-30")},
	}},
	// A German webshop's distance sale to a consumer in France under the
	// One-Stop-Shop: French VAT at 20 and 5.5 %, the shipping split over
	// the two rates by the net amounts, paid by credit card when ordering.
	{name: "webshop-oss-distance-sale-france-20-5-5", cius: zugferdEN16931, key: vatKey("DE264739187", "WS-2026-118407"), variants: []scenarioVariant{
		{name: "shipping-at-20", about: "the whole shipping of 14.90 charged at 20 %, the breakdowns unchanged",
			edits: []edit{{"<DocumentCharge><Amount>12.05</Amount>", "<DocumentCharge><Amount>14.90</Amount>"}, {"<DocumentCharge><Amount>2.85</Amount><VATCategoryCode>S</VATCategoryCode><VATRate>5.5</VATRate><Reason>Versand, Anteil 5,5 %</Reason><ReasonCode>DL</ReasonCode></DocumentCharge>", ""}}, expect: rulesFor("BR-S-08")},
		{name: "book-at-20", about: "the book at 20 % on its line, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>24.90</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>5.5</VATRate>", "<NetPrice>24.90</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>20</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "still-due", about: "the card payment as paid (BT-113) and the whole 864.29 still due (BT-115)",
			edits: []edit{{"<AmountDue>0.00</AmountDue>", "<AmountDue>864.29</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "shipping-reason", about: "the shipping's share at 5.5 % without reason or reason code",
			edits: []edit{{"<Reason>Versand, Anteil 5,5 %</Reason><ReasonCode>DL</ReasonCode>", ""}}, expect: rulesFor("BR-38", "BR-CO-22")},
		{name: "no-seller-vat", about: "the webshop without VAT identifier or tax number, charging French VAT on lines and shipping",
			edits: []edit{{"<VATIdentifier>DE264739187</VATIdentifier>", ""}}, expect: rulesFor("BR-S-02", "BR-S-04")},
		{name: "card-number", about: "the full card number (BT-87) instead of its last digits",
			edits: []edit{{"<PrimaryAccountNumber>8814</PrimaryAccountNumber>", "<PrimaryAccountNumber>4111111111118814</PrimaryAccountNumber>"}}, expect: rulesFor("BR-51"),
			// In UBL, CEN reports BR-51 as a warning only.
			only: "cii"},
	}},
	// The book of that sale returned: a credit note (381) naming the
	// invoice (BT-25, BT-26) at 5.5 %, refunded to the card.
	{name: "webshop-oss-credit-note-returned-book", cius: zugferdEN16931, key: vatKey("DE264739187", "GS-2026-004418"), variants: []scenarioVariant{
		{name: "book-at-20", about: "the book credited at 20 % on its line, the breakdown at 5.5 % unchanged",
			edits: []edit{{"<VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>5.5</VATRate></VATInformation>", "<VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>20</VATRate></VATInformation>"}}, expect: rulesFor("BR-S-08")},
		{name: "vat-at-20", about: "the VAT of the breakdown (BT-117) and its total computed at 20 % (4.98)",
			edits: []edit{{"<VATAmount>1.37</VATAmount>", "<VATAmount>4.98</VATAmount>"}, {"<VATTotal>1.37</VATTotal>", "<VATTotal>4.98</VATTotal>"}, {"<TotalWithVAT>26.27</TotalWithVAT>", "<TotalWithVAT>29.88</TotalWithVAT>"}, {"<AmountDue>26.27</AmountDue>", "<AmountDue>29.88</AmountDue>"}}, expect: rulesFor("BR-CO-17", "BR-S-09")},
		{name: "preceding-without-number", about: "the preceding invoice with its date (BT-26) but without its number (BT-25)",
			edits: []edit{{"<Reference>WS-2026-118407</Reference><IssueDate>2026-11-26</IssueDate>", "<IssueDate>2026-11-26</IssueDate>"}},
			// The schema of the syntax needs the number too: UBL-SR-07 of
			// CEN, FX-SCH-A-000415 of ZUGFeRD.
			expect: map[string][]string{"ubl": {"BR-55", "UBL-SR-07"}, "cii": {"BR-55", "FX-SCH-A-000415"}}},
	}},
	// A wholesaler in the Azores at the rates of the region, lower than on
	// the mainland: 4 %, 9 % and 16 %, a trade discount on the food at 4 %.
	{name: "azores-hotel-supplier-16-9-4", cius: zugferdEN16931, key: vatKey("PT512847363", "FT AZ2026/1873"), variants: []scenarioVariant{
		{name: "wine-at-mainland-13", about: "the wine at the mainland's intermediate rate of 13 % on its line, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>11.50</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>9</VATRate>", "<NetPrice>11.50</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>13</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "discount-at-16", about: "the trade discount on the food booked at 16 %, the breakdowns unchanged",
			edits: []edit{{"<VATRate>4</VATRate><Reason>Desconto comercial</Reason>", "<VATRate>16</VATRate><Reason>Desconto comercial</Reason>"}}, expect: rulesFor("BR-S-08")},
		{name: "vat-total", about: "a VAT total (BT-110) of 64.25, the breakdowns' sum 64.24",
			edits: []edit{{"<VATTotal>64.24</VATTotal>", "<VATTotal>64.25</VATTotal>"}, {"<TotalWithVAT>878.30</TotalWithVAT>", "<TotalWithVAT>878.31</TotalWithVAT>"}, {"<AmountDue>878.30</AmountDue>", "<AmountDue>878.31</AmountDue>"}}, expect: rulesFor("BR-CO-14")},
		{name: "seller-vat-check-digit", about: "the seller's NIF with a wrong check digit (PT512847364)",
			edits: []edit{{"<VATIdentifier>PT512847363</VATIdentifier>", "<VATIdentifier>PT512847364</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	{name: "puglia-oil-mill-restaurant-4-10-22", cius: zugferdEN16931, key: vatKey("IT04821750728", "FPR 412/2026"), variants: []scenarioVariant{
		{name: "honey-at-22", about: "the honey at the standard rate of 22 % on its line, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>7.25</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>10</VATRate>", "<NetPrice>7.25</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>22</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "transport-at-4", about: "the transport charge booked at 4 %, the breakdowns unchanged",
			edits: []edit{{"<VATRate>22</VATRate><Reason>Spese di trasporto</Reason>", "<VATRate>4</VATRate><Reason>Spese di trasporto</Reason>"}}, expect: rulesFor("BR-S-08")},
		// BR-CO-17 and BR-S-09 allow a difference of up to one unit of
		// the currency, so the VAT is a euro and ten cents off.
		{name: "vat-22-euro-off", about: "the VAT at 22 % given as 59.66, 1.10 above 22 % of 266.20 (58.564), the totals following",
			edits: []edit{{"<VATAmount>58.56</VATAmount>", "<VATAmount>59.66</VATAmount>"}, {"<VATTotal>86.10</VATTotal>", "<VATTotal>87.20</VATTotal>"}, {"<TotalWithVAT>910.30</TotalWithVAT>", "<TotalWithVAT>911.40</TotalWithVAT>"}, {"<AmountDue>910.30</AmountDue>", "<AmountDue>911.40</AmountDue>"}}, expect: rulesFor("BR-CO-17", "BR-S-09")},
		{name: "seller-vat-check-digit", about: "the seller's partita IVA with a wrong check digit (IT04821750729)",
			edits: []edit{{"<VATIdentifier>IT04821750728</VATIdentifier>", "<VATIdentifier>IT04821750729</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
	}},
	// EXTENDED of ZUGFeRD / Factur-X goes beyond EN 16931 and is checked
	// against it only (no CIUS); its content here is that of EN 16931, so
	// the UBL is a plain invoice under the same specification identifier.
	// 312 lines in units of Rec 20 and Rec 21 seldom seen (H87, XCT,
	// XPX, XRO, XBG, XTU, XBX, PR), items classified by HS, commodity group
	// (CG) and ISBN (IB), a site discount of the reason 64 (special
	// agreement), every CII document also as a PDF of the level EXTENDED.
	{name: "zugferd-extended-building-supplies-312-lines", key: vatKey("DE293847560", "EW-2026-11-08817"), pdf: &scenarioPDF{"factur-x.xml", "EXTENDED"}, variants: []scenarioVariant{
		{name: "line-net-total", about: "a sum of the 312 line net amounts (BT-106) 1.00 too high",
			edits: []edit{{"<LineNetTotal>77819.98</LineNetTotal>", "<LineNetTotal>77820.98</LineNetTotal>"}}, expect: rulesFor("BR-CO-10", "BR-CO-13")},
		{name: "book-at-19", about: "the technical book of line 8 at 19 % on its line, the breakdowns unchanged",
			edits: []edit{{"<PurchaseOrderLineReference>80</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>49.90</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>", "<PurchaseOrderLineReference>80</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>49.90</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "item-name", about: "line 287 without item name (BT-153)",
			edits: []edit{{"<VATRate>19</VATRate></VATInformation>\n    <ItemInformation><Name>Kupferrohr 15x1 mm, Stange 5 m</Name><SellerIdentifier>LB-10629</SellerIdentifier><ClassificationIdentifier schemeID=\"HS\">74111010</ClassificationIdentifier></ItemInformation>\n  </Line>\n  <Line>\n    <LineIdentifier>288</LineIdentifier>", "<VATRate>19</VATRate></VATInformation>\n    <ItemInformation><SellerIdentifier>LB-10629</SellerIdentifier><ClassificationIdentifier schemeID=\"HS\">74111010</ClassificationIdentifier></ItemInformation>\n  </Line>\n  <Line>\n    <LineIdentifier>288</LineIdentifier>"}}, expect: rulesFor("BR-25")},
		{name: "pallet-unit", about: "the pallets of cement of line 18 in a unit of no list (XPAL, the code of Rec 21 is XPX)",
			edits: []edit{{"<LineIdentifier>18</LineIdentifier>\n    <Quantity>2</Quantity>\n    <UnitCode>XPX</UnitCode>", "<LineIdentifier>18</LineIdentifier>\n    <Quantity>2</Quantity>\n    <UnitCode>XPAL</UnitCode>"}}, expect: rulesFor("BR-CL-23")},
		{name: "allowance-reason-code", about: "the site discount with the reason code 61, which UNTDID 5189 does not list for allowances",
			edits: []edit{{"<ReasonCode>64</ReasonCode>", "<ReasonCode>61</ReasonCode>"}}, expect: rulesFor("BR-CL-19")},
		{name: "freight-reason-code", about: "the freight with the reason code FRT, which UNTDID 7161 does not list",
			edits: []edit{{"<ReasonCode>FC</ReasonCode>", "<ReasonCode>FRT</ReasonCode>"}}, expect: rulesFor("BR-CL-20")},
	}},
	// Sub-invoice lines (cac:SubInvoiceLine), which only the extension of
	// XRechnung allows, written by hand as a BillingDocument cannot hold
	// them: in UBL they raise warnings only and do not count in BT-106; in
	// CII the same invoice without them, since sub-lines there
	// (ram:ParentLineID) are lines of their own to EN 16931.
	{name: "handwritten-xrechnung-extension-sub-invoice-lines", key: vatKey("DE812457300", "CW-2026-12-0057"), handwritten: true},
	// The profile EN 16931 of ZUGFeRD (COMFORT of old), the most common
	// e-invoice in Germany, as factur-x.xml in a PDF: an office supplier's
	// month of 264 lines at 19, 7 and 0 % (postage stamps at face value,
	// exempt), prices per hundred, gross prices with a price discount, line
	// allowances and charges, collected by direct debit.
	{name: "zugferd-en16931-pdf-office-supplies-264-lines", cius: zugferdEN16931, key: vatKey("DE271938462", "BW-2026-12-04417"), pdf: &scenarioPDF{"factur-x.xml", "EN 16931"}, variants: []scenarioVariant{
		{name: "stamps-at-19", about: "the postage stamps of line 88 at 19 % on their line, the breakdowns unchanged",
			edits: []edit{{"<PurchaseOrderLineReference>880</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>9.50</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate>", "<PurchaseOrderLineReference>880</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>9.50</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-E-08", "BR-S-08")},
		{name: "stamps-exemption-reason", about: "the exempt postage stamps without exemption reason (BT-120)",
			edits: []edit{{"<ExemptionReason>Steuerfrei nach § 4 Nr. 8 Buchst. i UStG (amtliche Wertzeichen zum aufgedruckten Wert)</ExemptionReason>", ""}}, expect: rulesFor("BR-E-10")},
		{name: "stamps-vat", about: "VAT of 97.85 on the exempt postage stamps in their breakdown (BT-117), the totals unchanged",
			edits: []edit{{"<VATAmount>0.00</VATAmount><VATCategoryCode>E</VATCategoryCode>", "<VATAmount>97.85</VATAmount><VATCategoryCode>E</VATCategoryCode>"}}, expect: rulesFor("BR-CO-14", "BR-CO-17", "BR-E-09")},
		{name: "line-allowance-reason", about: "the quantity discount of line 23 without reason (BT-139) or code (BT-140)",
			edits: []edit{{"<PurchaseOrderLineReference>230</PurchaseOrderLineReference>\n    <Allowance><Amount>0.77</Amount><BaseAmount>25.60</BaseAmount><Percentage>3</Percentage><Reason>Mengenrabatt</Reason><ReasonCode>95</ReasonCode></Allowance>", "<PurchaseOrderLineReference>230</PurchaseOrderLineReference>\n    <Allowance><Amount>0.77</Amount><BaseAmount>25.60</BaseAmount><Percentage>3</Percentage></Allowance>"}}, expect: rulesFor("BR-42", "BR-CO-23")},
		{name: "line-charge-reason", about: "the logo printing of line 62 without reason (BT-144) or code (BT-145)",
			edits: []edit{{"<PurchaseOrderLineReference>620</PurchaseOrderLineReference>\n    <Charge><Amount>12.00</Amount><Reason>Logodruck einfarbig</Reason></Charge>", "<PurchaseOrderLineReference>620</PurchaseOrderLineReference>\n    <Charge><Amount>12.00</Amount></Charge>"}}, expect: rulesFor("BR-44", "BR-CO-24")},
		{name: "gross-price-negative", about: "a negative gross price (BT-148) on line 13",
			edits: []edit{{"<GrossPrice>6.40</GrossPrice>", "<GrossPrice>-6.40</GrossPrice>"}}, expect: rulesFor("BR-28")},
		{name: "base-quantity-unit", about: "the base quantity of line 33 in a unit of no list (HUN)",
			edits: []edit{{"<PurchaseOrderLineReference>330</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>64.00</NetPrice><BaseQuantity>100</BaseQuantity><BaseQuantityUnitCode>H87</BaseQuantityUnitCode>", "<PurchaseOrderLineReference>330</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>64.00</NetPrice><BaseQuantity>100</BaseQuantity><BaseQuantityUnitCode>HUN</BaseQuantityUnitCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-23"},
				// FeRD checks the unit of the base quantity in a rule of its own.
				"cii": {"BR-CL-23", "FX-SCH-A-000612"}}},
		{name: "stamps-line-rate", about: "the postage stamps of line 176 exempt at a rate of 7 % (BT-152) on their line",
			edits: []edit{{"<PurchaseOrderLineReference>1760</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>18.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>0</VATRate>", "<PurchaseOrderLineReference>1760</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>18.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>E</VATCategoryCode><VATRate>7</VATRate>"}}, expect: rulesFor("BR-E-05")},
		{name: "payment-means-code", about: "the direct debit under the payment means code SEPA, which UNTDID 4461 does not list",
			edits: []edit{{"<PaymentMeansCode>59</PaymentMeansCode>", "<PaymentMeansCode>SEPA</PaymentMeansCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-16"},
				// FeRD checks the code against the codes of its profile too.
				"cii": {"BR-CL-16", "FX-SCH-A-000609"}}},
	}},
	// The profile BASIC of ZUGFeRD in a PDF, as a craftsman sends it to a
	// home owner: a line discount, a travel charge on the document, the
	// labour costs of § 35a EStG in a note and an advance already paid
	// (BT-113) deducted from the amount due (BT-115).
	{name: "zugferd-basic-pdf-heating-engineer-advance-paid", cius: map[string]string{"cii": "ZUGFeRD 2.5.2 BASIC"}, key: vatKey("DE246183079", "HB-2026-0612"), pdf: &scenarioPDF{"factur-x.xml", "BASIC"}, variants: []scenarioVariant{
		{name: "advance-not-deducted", about: "the amount due (BT-115) without the advance paid (BT-113) deducted",
			edits: []edit{{"<AmountDue>4695.95</AmountDue>", "<AmountDue>7195.95</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "advance-twice", about: "the advance paid (BT-113) deducted once more from the amount due (BT-115)",
			edits: []edit{{"<AmountDue>4695.95</AmountDue>", "<AmountDue>2195.95</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "charge-reason", about: "the travel charge without reason (BT-104) or code (BT-105)",
			edits: []edit{{"<Reason>Anfahrt, 3 Tage zu 35,00 EUR</Reason>", ""}}, expect: rulesFor("BR-38", "BR-CO-22")},
		{name: "note-subject", about: "the note on the labour costs under the subject code 35A, which UNTDID 4451 does not list",
			edits: []edit{{"<SubjectCode>AAI</SubjectCode>", "<SubjectCode>35A</SubjectCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-08"}, "cii": {"BR-CL-08", "FX-SCH-A-000490"}}},
		{name: "hour-unit", about: "the journeyman's hours in the unit STD, the German abbreviation, which is no code of Rec 20",
			edits: []edit{{"<Quantity>14</Quantity>\n    <UnitCode>HUR</UnitCode>", "<Quantity>14</Quantity>\n    <UnitCode>STD</UnitCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-23"}, "cii": {"BR-CL-23", "FX-SCH-A-000534"}}},
		{name: "item-description", about: "an item description (BT-154) of the boiler, which BASIC leaves out",
			edits: []edit{{"<Name>Gas-Brennwerttherme 25 kW mit Schichtenspeicher 150 l</Name>", "<Name>Gas-Brennwerttherme 25 kW mit Schichtenspeicher 150 l</Name><Description>Effizienzklasse A, mit Wetterfühler</Description>"}}, expect: rulesFor("(structural)"), reject: true, only: "cii"},
		{name: "line-allowance-base", about: "the boiler's line net amount (BT-131) without its discount of 5 %, the totals unchanged",
			edits: []edit{{"<NetAmount>3695.50</NetAmount>", "<NetAmount>3890.00</NetAmount>"}}, expect: rulesFor("BR-CO-10", "BR-S-08")},
	}},
	// The profile XRECHNUNG of ZUGFeRD: an XRechnung in CII embedded in a
	// PDF as xrechnung.xml. 120 lines, books with the library discount of
	// § 7 BuchPrG on each line, e-book licences per year with their period
	// on the line.
	{name: "xrechnung-2026-library-books-pdf-120-lines", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE314275184", "BS-2026-2291"), pdf: &scenarioPDF{"xrechnung.xml", "XRECHNUNG"}, variants: []scenarioVariant{
		{name: "buyer-reference", about: "an XRechnung without the Leitweg-ID as buyer reference (BT-10)",
			edits: []edit{{"<BuyerReference>03457014-STB-2026</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
		{name: "seller-email", about: "an XRechnung without the e-mail of the seller contact (BT-43)",
			edits: []edit{{"<Email>bibliotheken@bibliotheksservice-emsjade.example</Email>", ""}}, expect: rulesFor("BR-DE-7"), reject: true},
		{name: "licence-period", about: "the first e-book licence with a period that ends a year before it starts",
			edits: []edit{{"<LineIdentifier>113</LineIdentifier>\n    <Quantity>1</Quantity>\n    <UnitCode>ANN</UnitCode>\n    <NetAmount>480.00</NetAmount>\n    <BuyerAccountingReference>2720.52120</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2027-01-01</StartDate><EndDate>2027-12-31</EndDate>", "<LineIdentifier>113</LineIdentifier>\n    <Quantity>1</Quantity>\n    <UnitCode>ANN</UnitCode>\n    <NetAmount>480.00</NetAmount>\n    <BuyerAccountingReference>2720.52120</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2027-01-01</StartDate><EndDate>2026-12-31</EndDate>"}}, expect: rulesFor("BR-30")},
		// A GTIN with a wrong check digit is no finding: neither EN 16931
		// nor XRechnung check it.
		{name: "isbn-scheme", about: "the ISBN of the first book under the scheme ISBN, which ISO 6523 does not list, instead of GTIN (0160)",
			edits: []edit{{`<StandardIdentifier schemeID="0160">9783480001378`, `<StandardIdentifier schemeID="ISBN">9783480001378`}}, expect: rulesFor("BR-CL-21")},
		{name: "game-at-7", about: "the board game at 7 % on its line, the breakdowns unchanged",
			edits: []edit{{"<NetPrice>34.90</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>", "<NetPrice>34.90</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>"}}, expect: rulesFor("BR-S-08")},
	}},
	// Code list values seldom used, all valid: the tax point as the
	// invoice date (BT-8 3), GLN (0088) as seller identifier and electronic
	// address, the buyer's VAT identifier as its address (9930), units of a
	// quarter, a half year, minutes, gigabytes and service units, a bonus
	// on the yearly turnover (105), a supplier's remark (SUR) and a debit
	// transfer (31).
	{name: "telecom-quarter-gln-rare-codes", cius: zugferdEN16931, key: vatKey("DE582097497", "TK-26-Q4-00318"), variants: []scenarioVariant{
		{name: "address-scheme", about: "the GLN as electronic address of the seller under the scheme GLN, which the list of the EAS does not hold",
			edits: []edit{{`<ElectronicAddress schemeID="0088">`, `<ElectronicAddress schemeID="GLN">`}}, expect: map[string][]string{"ubl": {"BR-CL-25"}, "cii": {"BR-CL-25", "FX-SCH-A-000582"}}},
		{name: "tax-point-date-and-code", about: "the tax point both as a date (BT-7) and as a code (BT-8)",
			edits: []edit{{"<TaxPointDateCode>3</TaxPointDateCode>", "<TaxPointDate>2026-12-31</TaxPointDate><TaxPointDateCode>3</TaxPointDateCode>"}}, expect: rulesFor("BR-CO-03")},
		{name: "tax-point-code", about: "the tax point as the code 5 of UNTDID 2005, which CII uses for the invoice date, not the 3 of EN 16931",
			edits: []edit{{"<TaxPointDateCode>3</TaxPointDateCode>", "<TaxPointDateCode>5</TaxPointDateCode>"}}, expect: rulesFor("BR-CL-06"),
			// The mapping to CII writes only the codes of EN 16931 (3, 35,
			// 432), as the codes of CII (5, 29, 72).
			only: "ubl"},
		{name: "quarter-unit", about: "the quarter in a unit of no list (QUARTAL, the code of Rec 20 is QAN)",
			edits: []edit{{"<UnitCode>QAN</UnitCode>", "<UnitCode>QUARTAL</UnitCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-23"}, "cii": {"BR-CL-23", "FX-SCH-A-000613"}}},
		{name: "allowance-reason-code", about: "the bonus with the reason code 106, which UNTDID 5189 does not list",
			edits: []edit{{"<ReasonCode>105</ReasonCode>", "<ReasonCode>106</ReasonCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-19"}, "cii": {"BR-CL-19", "FX-SCH-A-000601"}}},
		{name: "note-subject", about: "the remark with the subject code SRU, which UNTDID 4451 does not list",
			edits: []edit{{"<SubjectCode>SUR</SubjectCode>", "<SubjectCode>SRU</SubjectCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-08"}, "cii": {"BR-CL-08", "FX-SCH-A-000553"}}},
	}},
	// A credit note (381) of the profile EXTENDED in a PDF: 160 lines of
	// returned garden goods at 19 and 7 %, each with GTIN, UNSPSC class
	// (TST) and country of origin, units of Rec 21 seldom seen (XBE, XCR,
	// XSA), an end-of-range discount (68) on the lines, the pick-up
	// refunded as a charge (ADT), two preceding invoices and the credit
	// set off (97).
	{name: "zugferd-extended-pdf-garden-returns-credit-note-160-lines", key: vatKey("DE318274655", "GU-2026-00391"), pdf: &scenarioPDF{"factur-x.xml", "EXTENDED"}, variants: []scenarioVariant{
		{name: "line-net-total", about: "a sum of the 160 line net amounts (BT-106) 1.00 too high",
			edits: []edit{{"<LineNetTotal>41211.74</LineNetTotal>", "<LineNetTotal>41212.74</LineNetTotal>"}}, expect: rulesFor("BR-CO-10", "BR-CO-13")},
		{name: "fruit-tree-at-19", about: "the apple tree of line 9 at 19 % on its line, the breakdowns unchanged",
			edits: []edit{{"<PurchaseOrderLineReference>90</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>32.50</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>", "<PurchaseOrderLineReference>90</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>32.50</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "end-of-range-code", about: "the end-of-range discount of line 11 with the reason code 69, which UNTDID 5189 does not list",
			edits: []edit{{"<BaseAmount>34.20</BaseAmount><Percentage>15</Percentage><Reason>Abverkaufsrabatt Saisonende</Reason><ReasonCode>68</ReasonCode>", "<BaseAmount>34.20</BaseAmount><Percentage>15</Percentage><Reason>Abverkaufsrabatt Saisonende</Reason><ReasonCode>69</ReasonCode>"}}, expect: rulesFor("BR-CL-19")},
		{name: "pick-up-code", about: "the refunded pick-up with the reason code PUP, which UNTDID 7161 does not list",
			edits: []edit{{"<ReasonCode>ADT</ReasonCode>", "<ReasonCode>PUP</ReasonCode>"}}, expect: rulesFor("BR-CL-20")},
		{name: "unspsc-scheme", about: "the class of line 1 under the scheme UNSPSC, which UNTDID 7143 does not list (its code is TST)",
			edits: []edit{{`<SellerIdentifier>GW-30013</SellerIdentifier><StandardIdentifier schemeID="0160">4061523100376</StandardIdentifier><ClassificationIdentifier schemeID="TST">`, `<SellerIdentifier>GW-30013</SellerIdentifier><StandardIdentifier schemeID="0160">4061523100376</StandardIdentifier><ClassificationIdentifier schemeID="UNSPSC">`}}, expect: rulesFor("BR-CL-13")},
		{name: "crate-unit", about: "the crates of line 2 in a unit of no list (KISTE, the code of Rec 21 is XCR)",
			edits: []edit{{"<LineIdentifier>2</LineIdentifier>\n    <Quantity>5</Quantity>\n    <UnitCode>XCR</UnitCode>", "<LineIdentifier>2</LineIdentifier>\n    <Quantity>5</Quantity>\n    <UnitCode>KISTE</UnitCode>"}}, expect: rulesFor("BR-CL-23")},
		{name: "origin-country", about: "the garden hose of line 15 from CS, a code ISO 3166 no longer lists",
			edits: []edit{{"<SellerIdentifier>GW-30195</SellerIdentifier><StandardIdentifier schemeID=\"0160\">4061523105555</StandardIdentifier><ClassificationIdentifier schemeID=\"TST\">40142008</ClassificationIdentifier><OriginCountryCode>CZ</OriginCountryCode>", "<SellerIdentifier>GW-30195</SellerIdentifier><StandardIdentifier schemeID=\"0160\">4061523105555</StandardIdentifier><ClassificationIdentifier schemeID=\"TST\">40142008</ClassificationIdentifier><OriginCountryCode>CS</OriginCountryCode>"}}, expect: rulesFor("BR-CL-15")},
	}},
	// The profile XRECHNUNG of ZUGFeRD for a credit note (381): a fleet
	// discount refunded for 210 fuellings, the price per 100 litres (base
	// quantity), each fuelling on its own day with the vehicle's cost
	// centre and three item attributes (BG-32).
	{name: "xrechnung-2026-pdf-fuel-card-fleet-discount-credit-note-210-lines", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE287461930", "GS-TK-2026-11-0087"), pdf: &scenarioPDF{"xrechnung.xml", "XRECHNUNG"}, variants: []scenarioVariant{
		{name: "buyer-reference", about: "an XRechnung credit note without the Leitweg-ID as buyer reference (BT-10)",
			edits: []edit{{"<BuyerReference>03252000-FUHRPARK-17</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
		{name: "seller-phone", about: "an XRechnung credit note without the telephone of the seller contact (BT-42)",
			edits: []edit{{"<Telephone>+49 5151 822470</Telephone>", ""}}, expect: rulesFor("BR-DE-6"), reject: true},
		{name: "attribute-name", about: "the receipt of the first fuelling as an item attribute without name (BT-160)",
			edits: []edit{{"<Attribute><Name>Beleg</Name><Value>TK-1101-0001</Value></Attribute>", "<Attribute><Value>TK-1101-0001</Value></Attribute>"}}, expect: map[string][]string{"ubl": {"BR-54"}, "cii": {"BR-54", "CII-SR-069"}}},
		{name: "wash-period", about: "the car wash of line 23 on a day (BG-26) that ends before it starts",
			edits: []edit{{"<BillingPeriod><StartDate>2026-11-04</StartDate><EndDate>2026-11-04</EndDate></BillingPeriod>\n    <PriceDetails><NetPrice>1.20</NetPrice>", "<BillingPeriod><StartDate>2026-11-04</StartDate><EndDate>2026-11-03</EndDate></BillingPeriod>\n    <PriceDetails><NetPrice>1.20</NetPrice>"}}, expect: rulesFor("BR-30")},
		// XRechnung checks the rule of Peppol that the base quantity
		// (BT-150) is in the unit of the quantity (BT-130).
		{name: "base-quantity-unit", about: "the base quantity of line 1 in a unit of no list (LITER, the code of Rec 20 is LTR)",
			edits: []edit{{"<NetAmount>1.63</NetAmount>\n    <BuyerAccountingReference>5420.131</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-01</StartDate><EndDate>2026-11-01</EndDate></BillingPeriod>\n    <PriceDetails><NetPrice>4.50</NetPrice><BaseQuantity>100</BaseQuantity><BaseQuantityUnitCode>LTR</BaseQuantityUnitCode>", "<NetAmount>1.63</NetAmount>\n    <BuyerAccountingReference>5420.131</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-01</StartDate><EndDate>2026-11-01</EndDate></BillingPeriod>\n    <PriceDetails><NetPrice>4.50</NetPrice><BaseQuantity>100</BaseQuantity><BaseQuantityUnitCode>LITER</BaseQuantityUnitCode>"}}, expect: rulesFor("BR-CL-23", "PEPPOL-EN16931-R130")},
		{name: "vat-total", about: "a VAT total (BT-110) 0.02 above its breakdown, the total with VAT (BT-112) unchanged",
			edits: []edit{{"<VATTotal>101.87</VATTotal>", "<VATTotal>101.89</VATTotal>"}}, expect: rulesFor("BR-CO-14", "BR-CO-15")},
	}},
	// Identifiers of Nordic registers seldom seen, all valid: the Danish
	// CVR number (0184) and the Swedish organisation number (0007) as
	// legal registrations and electronic addresses, a service in Danish
	// kroner under reverse charge, units of working days (E49), kits (KT)
	// and barrels (XBA), a temporary discount (103) and an insurance
	// charged as other services (ADR).
	{name: "danish-wind-service-swedish-park-cvr-orgnr", cius: zugferdEN16931, key: vatKey("DK38142755", "2026-1187"), variants: []scenarioVariant{
		{name: "buyer-address-scheme", about: "the buyer's organisation number as electronic address under the scheme SE:ORGNR, which the list of the EAS does not hold",
			edits: []edit{{`<ElectronicAddress schemeID="0007">`, `<ElectronicAddress schemeID="SE:ORGNR">`}}, expect: map[string][]string{"ubl": {"BR-CL-25"}, "cii": {"BR-CL-25", "FX-SCH-A-000571"}}},
		{name: "seller-legal-scheme", about: "the seller's CVR number as legal registration under the scheme CVR, which ISO 6523 does not list",
			edits: []edit{{`<LegalRegistrationIdentifier schemeID="0184">`, `<LegalRegistrationIdentifier schemeID="CVR">`}}, expect: map[string][]string{"ubl": {"BR-CL-11"}, "cii": {"BR-CL-11", "FX-SCH-A-000581"}}},
		{name: "working-day-unit", about: "the technicians' working days in a unit of no list (ARB, the code of Rec 20 is E49)",
			edits: []edit{{"<UnitCode>E49</UnitCode>", "<UnitCode>ARB</UnitCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-23"}, "cii": {"BR-CL-23", "FX-SCH-A-000613"}}},
		{name: "insurance-code", about: "the crane's insurance with the reason code IN, which UNTDID 7161 does not list",
			edits: []edit{{"<ReasonCode>ADR</ReasonCode>", "<ReasonCode>IN</ReasonCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-20"}, "cii": {"BR-CL-20", "FX-SCH-A-000604"}}},
		{name: "exemption-code", about: "reverse charge with the exemption reason code VATEX-EU-RC, which the VATEX list does not hold",
			edits: []edit{{"<ExemptionReasonCode>VATEX-EU-AE</ExemptionReasonCode>", "<ExemptionReasonCode>VATEX-EU-RC</ExemptionReasonCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-22"}, "cii": {"BR-CL-22", "FX-SCH-A-000589"}}},
		// Without its VAT identifier the buyer's organisation number
		// (BT-47) is enough for reverse charge; without both it is not.
		{name: "buyer-identifiers", about: "reverse charge without the buyer's VAT identifier (BT-48) or organisation number (BT-47)",
			edits: []edit{{"<VATIdentifier>SE556718203401</VATIdentifier>", ""}, {`<LegalRegistrationIdentifier schemeID="0007">5567182034</LegalRegistrationIdentifier>`, ""}}, expect: rulesFor("BR-AE-02", "BR-AE-03", "BR-AE-04")},
	}},
	// The profile EXTENDED in a PDF for an invoice in US dollars with the
	// VAT also in euros (BT-6, BT-111), as German law wants it: 420 lines
	// of electronic components with base quantities of 100 and 1000,
	// units of panels (XPA) and reels (XRL), GTIN, HS code, country of
	// origin and the buyer's item number (BT-156), line discounts, a reel
	// service charged as packing (PC) and line notes on partial delivery.
	{name: "zugferd-extended-pdf-electronics-usd-vat-in-eur-420-lines", key: vatKey("DE273184603", "TE-RE-2026-0118842"), pdf: &scenarioPDF{"factur-x.xml", "EXTENDED"}, variants: []scenarioVariant{
		{name: "vat-in-eur", about: "an invoice in USD with the VAT currency EUR (BT-6) but no VAT total in EUR (BT-111)",
			edits: []edit{{"<VATTotalInAccountingCurrency>26193.00</VATTotalInAccountingCurrency>", ""}}, expect: map[string][]string{"ubl": {"BR-53"},
				// CEN's BR-DEC-15 in CII wants a VAT total in the VAT
				// currency whenever BT-6 is given, so it fires too.
				"cii": {"BR-53", "BR-DEC-15"}}},
		{name: "tax-currency-code", about: "the VAT currency (BT-6) as EURO, which ISO 4217 does not list",
			edits: []edit{{"<TaxCurrencyCode>EUR</TaxCurrencyCode>", "<TaxCurrencyCode>EURO</TaxCurrencyCode>"}},
			// The VAT total in the VAT currency (BT-111) carries the code
			// as its currency, which BR-CL-03 checks.
			expect: rulesFor("BR-CL-03", "BR-CL-05")},
		{name: "data-book-at-19", about: "the data book of line 3 at 19 % on its line, the breakdowns unchanged",
			edits: []edit{{"<PurchaseOrderLineReference>30</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>48.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>", "<PurchaseOrderLineReference>30</PurchaseOrderLineReference>\n    <PriceDetails><NetPrice>48.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "reel-service-code", about: "the reel service of line 41 with the reason code REEL, which UNTDID 7161 does not list",
			edits: []edit{{"<PurchaseOrderLineReference>410</PurchaseOrderLineReference>\n    <Charge><Amount>35.00</Amount><Reason>Reel-Service, Umgurtung auf Rolle</Reason><ReasonCode>PC</ReasonCode>", "<PurchaseOrderLineReference>410</PurchaseOrderLineReference>\n    <Charge><Amount>35.00</Amount><Reason>Reel-Service, Umgurtung auf Rolle</Reason><ReasonCode>REEL</ReasonCode>"}}, expect: rulesFor("BR-CL-20")},
		{name: "gtin-scheme", about: "the GTIN of the display of line 5 under the scheme GTIN, which ISO 6523 does not list (its code is 0160)",
			edits: []edit{{`schemeID="0160">4063758006553`, `schemeID="GTIN">4063758006553`}}, expect: rulesFor("BR-CL-21")},
		{name: "origin-country", about: "the display of line 5 of the origin EU, which is no country code of ISO 3166",
			edits: []edit{{"<SellerIdentifier>TE-40185</SellerIdentifier><StandardIdentifier schemeID=\"0160\">4063758006553</StandardIdentifier><ClassificationIdentifier schemeID=\"HS\">85249100</ClassificationIdentifier><OriginCountryCode>CN</OriginCountryCode>", "<SellerIdentifier>TE-40185</SellerIdentifier><StandardIdentifier schemeID=\"0160\">4063758006553</StandardIdentifier><ClassificationIdentifier schemeID=\"HS\">85249100</ClassificationIdentifier><OriginCountryCode>EU</OriginCountryCode>"}}, expect: rulesFor("BR-CL-15")},
		{name: "panel-unit", about: "the PCB panels of line 4 in a unit of no list (NUTZEN, the code of Rec 21 is XPA)",
			edits: []edit{{"<LineIdentifier>4</LineIdentifier>\n    <Quantity>12</Quantity>\n    <UnitCode>XPA</UnitCode>", "<LineIdentifier>4</LineIdentifier>\n    <Quantity>12</Quantity>\n    <UnitCode>NUTZEN</UnitCode>"}}, expect: rulesFor("BR-CL-23")},
	}},
	// The profile XRECHNUNG of ZUGFeRD for a month of daily deliveries to
	// a hospital kitchen: 364 lines, each with its delivery note in a line
	// note (BT-127) and its day as line period (BG-26), food at 7 % and
	// the rest at 19 %, returned empties on lines of negative quantity, a
	// contractual discount (102) at each rate, a surcharge at 7 % (SH),
	// the tender lot (BT-17), the receiving advice (BT-15) and a cash
	// discount with its base amount in the syntax of XRechnung.
	{name: "xrechnung-2026-pdf-hospital-kitchen-daily-deliveries-364-lines", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE305618427", "FD-2026-11-0947"), pdf: &scenarioPDF{"xrechnung.xml", "XRECHNUNG"}, variants: []scenarioVariant{
		{name: "skonto-decimal-comma", about: "the cash discount of XRechnung with a decimal comma in its percentage",
			edits: []edit{{"#PROZENT=2.00#", "#PROZENT=2,00#"}}, expect: rulesFor("BR-DE-18"), reject: true},
		{name: "empties-negative-price", about: "the empties returned on line 34 at a negative price (BT-146) instead of a negative quantity",
			edits: []edit{{"<Quantity>-18</Quantity>\n    <UnitCode>XCR</UnitCode>\n    <NetAmount>-59.40</NetAmount>\n    <BuyerAccountingReference>5101.20</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-03</StartDate><EndDate>2026-11-03</EndDate></BillingPeriod>\n    <PriceDetails><NetPrice>3.30</NetPrice>", "<Quantity>18</Quantity>\n    <UnitCode>XCR</UnitCode>\n    <NetAmount>-59.40</NetAmount>\n    <BuyerAccountingReference>5101.20</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-03</StartDate><EndDate>2026-11-03</EndDate></BillingPeriod>\n    <PriceDetails><NetPrice>-3.30</NetPrice>"}}, expect: rulesFor("BR-27")},
		{name: "food-discount-at-19", about: "the contractual discount on the food at 19 % (BT-96), the breakdowns unchanged",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate><Reason>Vertragsrabatt Lebensmittel</Reason>", "<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate><Reason>Vertragsrabatt Lebensmittel</Reason>"}}, expect: rulesFor("BR-S-08")},
		{name: "discount-reason-code", about: "the contractual discount on the food with the reason code 101, which UNTDID 5189 does not list",
			edits: []edit{{"<Reason>Vertragsrabatt Lebensmittel</Reason><ReasonCode>102</ReasonCode>", "<Reason>Vertragsrabatt Lebensmittel</Reason><ReasonCode>101</ReasonCode>"}}, expect: rulesFor("BR-CL-19")},
		{name: "surcharge-reason", about: "the surcharge for small quantities without reason (BT-104) or code (BT-105)",
			edits: []edit{{"<Reason>Mindermengenzuschlag Sonderlieferung 21.11.2026</Reason><ReasonCode>SH</ReasonCode>", ""}}, expect: rulesFor("BR-38", "BR-CO-22")},
		{name: "iban", about: "the credit transfer without the IBAN of the seller (BT-84)",
			edits: []edit{{"<AccountIdentifier>DE13850500003000123456</AccountIdentifier>", ""}},
			// Left without an account, the mapping writes an empty
			// element in UBL (Peppol's R008) and an incomplete one in CII.
			expect: map[string][]string{"ubl": {"BR-50", "PEPPOL-EN16931-R008"}, "cii": {"BR-50", "BR-61", "CII-SR-470"}}},
	}},
	// A delcredere invoice (BT-3 390), a document type rarely seen but
	// valid: a buying group settles its members' invoices centrally and
	// stands del credere, so it is the payee (BG-10) with identifier and
	// register entry. 150 lines with the buyer's item numbers (BT-156),
	// the seller under a trading name (BT-28), sets (SET), square metres
	// (MTK), metres (MTR) and hours (HUR), a bonus of the group (95) and
	// the delivery charged (DL).
	{name: "furniture-delcredere-390-buying-group-150-lines", cius: zugferdEN16931, key: vatKey("DE264193075", "WM-DK-2026-03318"), variants: []scenarioVariant{
		{name: "type-code", about: "the document type 391, which the code lists of invoices and credit notes of UNTDID 1001 do not hold",
			edits: []edit{{"<DocumentTypeCode>390</DocumentTypeCode>", "<DocumentTypeCode>391</DocumentTypeCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-01"}, "cii": {"BR-CL-01", "FX-SCH-A-000555"}}},
		{name: "payee-register-scheme", about: "the buying group's register entry as payee (BT-61) under the scheme GNR, which ISO 6523 does not list",
			edits: []edit{{"<LegalRegistrationIdentifier>GnR 312</LegalRegistrationIdentifier>", `<LegalRegistrationIdentifier schemeID="GNR">GnR 312</LegalRegistrationIdentifier>`}}, expect: map[string][]string{"ubl": {"BR-CL-11"}, "cii": {"BR-CL-11", "FX-SCH-A-000598"}}},
		{name: "carpet-unit", about: "the carpet of line 1 in a unit of no list (QM, the code of Rec 20 is MTK)",
			edits: []edit{{"<LineIdentifier>1</LineIdentifier>\n    <Quantity>18</Quantity>\n    <UnitCode>MTK</UnitCode>", "<LineIdentifier>1</LineIdentifier>\n    <Quantity>18</Quantity>\n    <UnitCode>QM</UnitCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-23"}, "cii": {"BR-CL-23", "FX-SCH-A-000613"}}},
		{name: "note-subject", about: "the note on the central settlement with the subject code ZRG, which UNTDID 4451 does not list",
			edits: []edit{{"<SubjectCode>PMT</SubjectCode>", "<SubjectCode>ZRG</SubjectCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-08"}, "cii": {"BR-CL-08", "FX-SCH-A-000553"}}},
		{name: "delivery-code", about: "the delivery charged with the reason code DLV, which UNTDID 7161 does not list",
			edits: []edit{{"<ReasonCode>DL</ReasonCode>", "<ReasonCode>DLV</ReasonCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-20"}, "cii": {"BR-CL-20", "FX-SCH-A-000604"}}},
		{name: "bonus-base", about: "the group's bonus (BT-92) 10.00 below 3 % (BT-94) of its base (BT-93), the totals unchanged",
			edits: []edit{{"<DocumentAllowance><Amount>3817.75</Amount>", "<DocumentAllowance><Amount>3807.75</Amount>"}}, expect: rulesFor("BR-CO-11", "BR-S-08")},
	}},
	// The profile EXTENDED of ZUGFeRD in a PDF for a self-billed invoice
	// (389): a newspaper settles a freelance photographer's November, 214
	// lines, each photo with its edition in a line note (BT-127), its
	// archive number as line object identifier (BT-128), the edition day as
	// line period and section and motif as item attributes (BG-32); usage
	// rights at 7 %, kilometres (KMT) at 19 %, a volume discount (95) and a
	// retouching charge (ABK) on the document. FeRD's EXTENDED rules are not
	// part of invocheck, so only EN 16931 applies.
	{name: "zugferd-extended-pdf-newspaper-photos-self-billed-389-214-lines", key: vatKey("DE318527464", "GS-FOTO-2026-11-0417"), pdf: &scenarioPDF{"factur-x.xml", "EXTENDED"}, variants: []scenarioVariant{
		{name: "object-scheme", about: "the photos' archive numbers as line object identifiers (BT-128) under the scheme FOTO, which UNTDID 1153 does not list",
			edits: []edit{{`<ObjectIdentifier schemeID="AUN">FHL-261110-03</ObjectIdentifier>`, `<ObjectIdentifier schemeID="FOTO">FHL-261110-03</ObjectIdentifier>`}}, expect: rulesFor("BR-CL-07")},
		{name: "km-unit", about: "the travel of line 10 in the unit KM, the abbreviation, the code of Rec 20 is KMT",
			edits: []edit{{"<Quantity>20</Quantity>\n    <UnitCode>KMT</UnitCode>", "<Quantity>20</Quantity>\n    <UnitCode>KM</UnitCode>"}}, expect: rulesFor("BR-CL-23")},
		{name: "rights-at-19", about: "the photo of line 77 at 19 % on its line, the breakdowns unchanged",
			edits: []edit{{"<LineIdentifier>77</LineIdentifier>\n    <Note>Ausgabe 11.11.2026, Sport regional, Seite 20: Firmenjubiläum</Note>\n    <ObjectIdentifier schemeID=\"AUN\">FHL-261111-06</ObjectIdentifier>\n    <Quantity>1</Quantity>\n    <UnitCode>C62</UnitCode>\n    <NetAmount>55.00</NetAmount>\n    <BillingPeriod><StartDate>2026-11-11</StartDate><EndDate>2026-11-11</EndDate></BillingPeriod>\n    <PriceDetails><NetPrice>55.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>", "<LineIdentifier>77</LineIdentifier>\n    <Note>Ausgabe 11.11.2026, Sport regional, Seite 20: Firmenjubiläum</Note>\n    <ObjectIdentifier schemeID=\"AUN\">FHL-261111-06</ObjectIdentifier>\n    <Quantity>1</Quantity>\n    <UnitCode>C62</UnitCode>\n    <NetAmount>55.00</NetAmount>\n    <BillingPeriod><StartDate>2026-11-11</StartDate><EndDate>2026-11-11</EndDate></BillingPeriod>\n    <PriceDetails><NetPrice>55.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "edition-period", about: "the line period of line 77 ending the day before the edition it starts with",
			edits: []edit{{"FHL-261111-06</ObjectIdentifier>\n    <Quantity>1</Quantity>\n    <UnitCode>C62</UnitCode>\n    <NetAmount>55.00</NetAmount>\n    <BillingPeriod><StartDate>2026-11-11</StartDate><EndDate>2026-11-11</EndDate>", "FHL-261111-06</ObjectIdentifier>\n    <Quantity>1</Quantity>\n    <UnitCode>C62</UnitCode>\n    <NetAmount>55.00</NetAmount>\n    <BillingPeriod><StartDate>2026-11-11</StartDate><EndDate>2026-11-10</EndDate>"}}, expect: rulesFor("BR-30")},
		{name: "attribute-value", about: "the motif of line 77 as an item attribute (BG-32) without its value (BT-161)",
			edits: []edit{{"<SellerIdentifier>HL-BIL</SellerIdentifier><Attribute><Name>Ressort</Name><Value>Sport regional</Value></Attribute><Attribute><Name>Motiv</Name><Value>Firmenjubiläum</Value></Attribute></ItemInformation>\n  </Line>\n  <Line>\n    <LineIdentifier>78</LineIdentifier>", "<SellerIdentifier>HL-BIL</SellerIdentifier><Attribute><Name>Ressort</Name><Value>Sport regional</Value></Attribute><Attribute><Name>Motiv</Name></Attribute></ItemInformation>\n  </Line>\n  <Line>\n    <LineIdentifier>78</LineIdentifier>"}}, expect: map[string][]string{"ubl": {"BR-54"}, "cii": {"BR-54", "CII-SR-072"}}},
		{name: "retouching-code", about: "the retouching charged with the reason code RET, which UNTDID 7161 does not list",
			edits: []edit{{"<ReasonCode>ABK</ReasonCode>", "<ReasonCode>RET</ReasonCode>"}}, expect: rulesFor("BR-CL-20")},
		{name: "discount-amount", about: "the volume discount (BT-92) 10.00 above 3 % (BT-94) of its base (BT-93), the totals unchanged",
			edits: []edit{{"<DocumentAllowance><Amount>566.63</Amount>", "<DocumentAllowance><Amount>576.63</Amount>"}}, expect: rulesFor("BR-CO-11", "BR-S-08")},
	}},
	// The profile BASIC of ZUGFeRD in a PDF with 266 lines: a motor parts
	// wholesaler's month for a garage, sets (SET), pairs (PR), litres
	// (LTR), canisters (XCI) and bags (XBG) with GTINs, a discount on the
	// line for exchange parts, core deposits charged and credited at a
	// negative quantity, a partner bonus (88) and express delivery (FC),
	// collected by SEPA direct debit.
	{name: "zugferd-basic-pdf-motor-parts-core-deposits-266-lines", cius: map[string]string{"cii": "ZUGFeRD 2.5.2 BASIC"}, key: vatKey("DE273645199", "KT-SR-2026-11-2093"), pdf: &scenarioPDF{"factur-x.xml", "BASIC"}, variants: []scenarioVariant{
		{name: "core-negative-price", about: "the core returned on line 3 at a negative price (BT-146) instead of a negative quantity",
			edits: []edit{{"<LineIdentifier>3</LineIdentifier>\n    <Quantity>-1</Quantity>\n    <UnitCode>H87</UnitCode>\n    <NetAmount>-7.50</NetAmount>\n    <PriceDetails><NetPrice>7.50</NetPrice>", "<LineIdentifier>3</LineIdentifier>\n    <Quantity>1</Quantity>\n    <UnitCode>H87</UnitCode>\n    <NetAmount>-7.50</NetAmount>\n    <PriceDetails><NetPrice>-7.50</NetPrice>"}}, expect: rulesFor("BR-27")},
		{name: "exchange-discount", about: "the alternator's line net amount (BT-131) without its exchange discount of 8 %, the totals unchanged",
			edits: []edit{{"<LineIdentifier>4</LineIdentifier>\n    <Quantity>3</Quantity>\n    <UnitCode>H87</UnitCode>\n    <NetAmount>521.64</NetAmount>", "<LineIdentifier>4</LineIdentifier>\n    <Quantity>3</Quantity>\n    <UnitCode>H87</UnitCode>\n    <NetAmount>567.00</NetAmount>"}}, expect: rulesFor("BR-CO-10", "BR-S-08")},
		{name: "bonus-code", about: "the partner bonus with the reason code BON, which UNTDID 5189 does not list",
			edits: []edit{{"<ReasonCode>88</ReasonCode>", "<ReasonCode>BON</ReasonCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-19"}, "cii": {"BR-CL-19", "FX-SCH-A-000520"}}},
		{name: "pair-unit", about: "the wiper blades of line 15 in pairs as PAR, the code of Rec 20 is PR",
			edits: []edit{{"<LineIdentifier>15</LineIdentifier>\n    <Quantity>2</Quantity>\n    <UnitCode>PR</UnitCode>", "<LineIdentifier>15</LineIdentifier>\n    <Quantity>2</Quantity>\n    <UnitCode>PAR</UnitCode>"}}, expect: map[string][]string{"ubl": {"BR-CL-23"}, "cii": {"BR-CL-23", "FX-SCH-A-000534"}}},
		{name: "vat-amount", about: "the VAT in the breakdown (BT-117) 1.00 too high, the VAT total (BT-110) unchanged",
			edits: []edit{{"<VATAmount>3878.04</VATAmount>", "<VATAmount>3879.04</VATAmount>"}},
			// BR-CO-17 of CEN's CII rules allows a difference of up to 1.00.
			expect: map[string][]string{"ubl": {"BR-CO-14", "BR-CO-17", "BR-S-09"}, "cii": {"BR-CO-14", "BR-S-09"}}},
		{name: "vat-amount-beyond-tolerance", about: "the VAT in the breakdown (BT-117) 1.01 too high, beyond the tolerance of CEN's CII rules",
			edits: []edit{{"<VATAmount>3878.04</VATAmount>", "<VATAmount>3879.05</VATAmount>"}}, expect: rulesFor("BR-CO-14", "BR-CO-17", "BR-S-09")},
		{name: "item-description", about: "an item description (BT-154) of the alternator, which BASIC leaves out",
			edits: []edit{{"<Name>Lichtmaschine regeneriert (LS 02.11.)</Name><StandardIdentifier schemeID=\"0160\">4017296529340</StandardIdentifier>", "<Name>Lichtmaschine regeneriert (LS 02.11.)</Name><Description>14 V, 150 A, im Austausch</Description><StandardIdentifier schemeID=\"0160\">4017296529340</StandardIdentifier>"}}, expect: rulesFor("(structural)"), reject: true, only: "cii"},
	}},
	// The profile XRECHNUNG of ZUGFeRD in a PDF: a laboratory supplier's
	// month of 181 lines for three institutes of a university hospital,
	// items classified by UNSPSC (TST) with the version of the list (the
	// scheme version of BT-158), units of Rec 21 seldom seen (XRK, XRO,
	// XTN, XPK), books at 7 %, the seller reached by its D-U-N-S number
	// (EAS 0060), third address lines (BT-162, BT-163, BT-165), regions and
	// the delivery location as a GLN (0088).
	{name: "xrechnung-2026-pdf-university-lab-consumables-unspsc-version-181-lines", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE294173052", "LB-2026-12-00731"), pdf: &scenarioPDF{"xrechnung.xml", "XRECHNUNG"}, variants: []scenarioVariant{
		{name: "classification-scheme", about: "the PCR plates of line 1 classified under the scheme UNSPSC, the code of UNTDID 7143 is TST",
			edits: []edit{{"<SellerIdentifier>LM-21805</SellerIdentifier><ClassificationIdentifier schemeID=\"TST\" schemeVersionID=\"26.0801\">41121805</ClassificationIdentifier></ItemInformation>\n  </Line>\n  <Line>\n    <LineIdentifier>2</LineIdentifier>", "<SellerIdentifier>LM-21805</SellerIdentifier><ClassificationIdentifier schemeID=\"UNSPSC\" schemeVersionID=\"26.0801\">41121805</ClassificationIdentifier></ItemInformation>\n  </Line>\n  <Line>\n    <LineIdentifier>2</LineIdentifier>"}}, expect: rulesFor("BR-CL-13")},
		{name: "seller-address-scheme", about: "the seller's D-U-N-S number as electronic address (BT-34) under the scheme DUNS, the code of the EAS list is 0060",
			edits: []edit{{`<ElectronicAddress schemeID="0060">`, `<ElectronicAddress schemeID="DUNS">`}}, expect: rulesFor("BR-CL-25")},
		{name: "location-scheme", about: "the delivery location's GLN (BT-71) under the scheme GLN, the code of ISO 6523 is 0088",
			edits: []edit{{`<LocationIdentifier schemeID="0088">`, `<LocationIdentifier schemeID="GLN">`}}, expect: rulesFor("BR-CL-26")},
		{name: "buyer-reference", about: "no buyer reference (BT-10), which XRechnung requires as the Leitweg-ID",
			edits: []edit{{"<BuyerReference>991-04417-35</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
		{name: "seller-telephone", about: "no telephone number of the seller's contact (BT-42), which XRechnung requires",
			edits: []edit{{"<Telephone>+49 641 9473310</Telephone>", ""}}, expect: rulesFor("BR-DE-6"), reject: true},
		{name: "book-at-19", about: "a VAT breakdown of the books at 19 % instead of 7 %, the lines unchanged",
			edits: []edit{{"<VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate></VATBreakdown>", "<VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate></VATBreakdown>"}}, expect: rulesFor("BR-CO-17", "BR-S-08", "BR-S-09")},
	}},
	// A consolidated invoice (BT-3 385), a type of document rarely seen,
	// of the profile EXTENDED in a PDF: a textile service bills a month of
	// linen for four hotels in 224 lines, each with its delivery note in a
	// line note, its week as line period and the hotel's cost centre;
	// laundry by weight (KGM), roll containers (XTY), a production error
	// discount (65) and labelling (LA) on lines, a standard discount (104)
	// and a rush delivery (AAT) on the document.
	{name: "zugferd-extended-pdf-textile-rental-consolidated-385-224-lines", key: vatKey("DE295738147", "TSM-SR-2026-11-0042"), pdf: &scenarioPDF{"factur-x.xml", "EXTENDED"}, variants: []scenarioVariant{
		{name: "type-code", about: "the consolidated invoice under the type 392, which UNTDID 1001 does not list for invoices",
			edits: []edit{{"<DocumentTypeCode>385</DocumentTypeCode>", "<DocumentTypeCode>392</DocumentTypeCode>"}}, expect: rulesFor("BR-CL-01")},
		{name: "line-net-total", about: "a sum of the 224 line net amounts (BT-106) 1.00 too high",
			edits: []edit{{"<LineNetTotal>13905.11</LineNetTotal>", "<LineNetTotal>13906.11</LineNetTotal>"}}, expect: rulesFor("BR-CO-10", "BR-CO-13")},
		{name: "allowance-total", about: "a sum of the allowances (BT-107) without the framework discount, the totals unchanged",
			edits: []edit{{"<AllowanceTotal>556.20</AllowanceTotal>", "<AllowanceTotal>0.00</AllowanceTotal>"}}, expect: rulesFor("BR-CO-11", "BR-CO-13")},
		{name: "rush-code", about: "the express delivery with the reason code EXP, which UNTDID 7161 does not list",
			edits: []edit{{"<ReasonCode>AAT</ReasonCode>", "<ReasonCode>EXP</ReasonCode>"}}, expect: rulesFor("BR-CL-20")},
		{name: "label-charge-reason", about: "the name labels of line 29 without reason (BT-144) or code (BT-145)",
			edits: []edit{{"<LineIdentifier>29</LineIdentifier>\n    <Note>Lieferschein LS-26-40003, Hotel Am Kahlen Asten</Note>\n    <Quantity>254</Quantity>\n    <UnitCode>H87</UnitCode>\n    <NetAmount>163.98</NetAmount>\n    <BuyerAccountingReference>KST-4101</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-16</StartDate><EndDate>2026-11-22</EndDate></BillingPeriod>\n    <Charge><Amount>6.50</Amount><Reason>Namensetiketten eingenäht</Reason><ReasonCode>LA</ReasonCode></Charge>", "<LineIdentifier>29</LineIdentifier>\n    <Note>Lieferschein LS-26-40003, Hotel Am Kahlen Asten</Note>\n    <Quantity>254</Quantity>\n    <UnitCode>H87</UnitCode>\n    <NetAmount>163.98</NetAmount>\n    <BuyerAccountingReference>KST-4101</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-16</StartDate><EndDate>2026-11-22</EndDate></BillingPeriod>\n    <Charge><Amount>6.50</Amount></Charge>"}}, expect: rulesFor("BR-44", "BR-CO-24")},
		{name: "weight-unit", about: "the kitchen towels of line 11 washed by weight in a unit of no list (KILO, the code of Rec 20 is KGM)",
			edits: []edit{{"<LineIdentifier>11</LineIdentifier>\n    <Note>Lieferschein LS-26-40001, Hotel Am Kahlen Asten</Note>\n    <Quantity>38.4</Quantity>\n    <UnitCode>KGM</UnitCode>", "<LineIdentifier>11</LineIdentifier>\n    <Note>Lieferschein LS-26-40001, Hotel Am Kahlen Asten</Note>\n    <Quantity>38.4</Quantity>\n    <UnitCode>KILO</UnitCode>"}}, expect: rulesFor("BR-CL-23")},
		{name: "week-period", about: "line 1 with a week (BG-26) that ends before it starts",
			edits: []edit{{"<LineIdentifier>1</LineIdentifier>\n    <Note>Lieferschein LS-26-40001, Hotel Am Kahlen Asten</Note>\n    <Quantity>240</Quantity>\n    <UnitCode>H87</UnitCode>\n    <NetAmount>148.80</NetAmount>\n    <BuyerAccountingReference>KST-4101</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-02</StartDate><EndDate>2026-11-08</EndDate>", "<LineIdentifier>1</LineIdentifier>\n    <Note>Lieferschein LS-26-40001, Hotel Am Kahlen Asten</Note>\n    <Quantity>240</Quantity>\n    <UnitCode>H87</UnitCode>\n    <NetAmount>148.80</NetAmount>\n    <BuyerAccountingReference>KST-4101</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-02</StartDate><EndDate>2026-11-01</EndDate>"}}, expect: rulesFor("BR-30")},
	}},
	// A consolidated credit note for goods (BT-3 262), a type of document
	// rarely seen, of the profile EXTENDED in a PDF: a book wholesaler
	// credits a bookshop's returns in 150 lines, three preceding invoices,
	// books at 7 % with their ISBN as GTIN, games at 19 %, list prices less
	// the bookseller's discount (BT-147, BT-148) and the credit settled as
	// mutually agreed (ZZZ).
	{name: "zugferd-extended-pdf-book-returns-consolidated-credit-note-262-150-lines", key: vatKey("DE301957423", "BS-GS-2026-11-0318"), pdf: &scenarioPDF{"factur-x.xml", "EXTENDED"}, variants: []scenarioVariant{
		{name: "type-code", about: "the consolidated credit note under the type 263, which UNTDID 1001 does not list for credit notes or invoices",
			edits: []edit{{"<DocumentTypeCode>262</DocumentTypeCode>", "<DocumentTypeCode>263</DocumentTypeCode>"}}, expect: rulesFor("BR-CL-01")},
		{name: "game-at-7", about: "the board game of line 8 at 7 % on its line, the breakdowns unchanged",
			edits: []edit{{"<LineIdentifier>8</LineIdentifier>\n    <Note>Remission RS-26-1180, aus Rechnung BS-R-2026-10-6014</Note>\n    <Quantity>2</Quantity>\n    <UnitCode>H87</UnitCode>\n    <NetAmount>41.98</NetAmount>\n    <PriceDetails><NetPrice>20.99</NetPrice><PriceDiscount>9.00</PriceDiscount><GrossPrice>29.99</GrossPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>", "<LineIdentifier>8</LineIdentifier>\n    <Note>Remission RS-26-1180, aus Rechnung BS-R-2026-10-6014</Note>\n    <Quantity>2</Quantity>\n    <UnitCode>H87</UnitCode>\n    <NetAmount>41.98</NetAmount>\n    <PriceDetails><NetPrice>20.99</NetPrice><PriceDiscount>9.00</PriceDiscount><GrossPrice>29.99</GrossPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "vat-7", about: "the VAT at 7 % in its breakdown (BT-117) 9.00 too high, the VAT total (BT-110) unchanged",
			edits: []edit{{"<VATAmount>303.57</VATAmount>", "<VATAmount>312.57</VATAmount>"}}, expect: rulesFor("BR-CO-14", "BR-CO-17", "BR-S-09")},
		{name: "isbn-scheme", about: "the ISBN of line 1 under the scheme ISBN, which ISO 6523 does not list, instead of GTIN (0160)",
			edits: []edit{{`<StandardIdentifier schemeID="0160">9783483000002`, `<StandardIdentifier schemeID="ISBN">9783483000002`}}, expect: rulesFor("BR-CL-21")},
		{name: "gross-price-negative", about: "the list price of line 1 as a negative gross price (BT-148)",
			edits: []edit{{"<LineIdentifier>1</LineIdentifier>\n    <Note>Remission RS-26-1180, aus Rechnung BS-R-2026-09-5521</Note>\n    <Quantity>1</Quantity>\n    <UnitCode>H87</UnitCode>\n    <NetAmount>14.40</NetAmount>\n    <PriceDetails><NetPrice>14.40</NetPrice><PriceDiscount>9.60</PriceDiscount><GrossPrice>24.00</GrossPrice>", "<LineIdentifier>1</LineIdentifier>\n    <Note>Remission RS-26-1180, aus Rechnung BS-R-2026-09-5521</Note>\n    <Quantity>1</Quantity>\n    <UnitCode>H87</UnitCode>\n    <NetAmount>14.40</NetAmount>\n    <PriceDetails><NetPrice>14.40</NetPrice><PriceDiscount>9.60</PriceDiscount><GrossPrice>-24.00</GrossPrice>"}}, expect: rulesFor("BR-28")},
		{name: "payment-means-code", about: "the set-off under the payment means code ZZ, which UNTDID 4461 does not list (mutually defined is ZZZ)",
			edits: []edit{{"<PaymentMeansCode>ZZZ</PaymentMeansCode>", "<PaymentMeansCode>ZZ</PaymentMeansCode>"}}, expect: rulesFor("BR-CL-16")},
	}},
	// The profile XRECHNUNG of ZUGFeRD from a Belgian seller to a German
	// federal office: 182 lines, one per participant and seminar in days
	// (DAY) with the seminar's dates as line period, labour hours (LH) and
	// months (MON), all under the reverse charge; the seller reached by its
	// Belgian enterprise number as electronic address (EAS 0208).
	{name: "xrechnung-2026-pdf-belgian-seminars-reverse-charge-eas-0208-182-lines", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("BE0476218530", "2026/F/01187"), pdf: &scenarioPDF{"xrechnung.xml", "XRECHNUNG"}, variants: []scenarioVariant{
		{name: "seller-address-scheme", about: "the seller's enterprise number as electronic address (BT-34) under the scheme KBO, the code of the EAS list is 0208",
			edits: []edit{{`<ElectronicAddress schemeID="0208">`, `<ElectronicAddress schemeID="KBO">`}}, expect: rulesFor("BR-CL-25")},
		{name: "seller-legal-scheme", about: "the seller's enterprise number as legal registration (BT-30) under the scheme KBO, which ISO 6523 does not list",
			edits: []edit{{`<LegalRegistrationIdentifier schemeID="0208">`, `<LegalRegistrationIdentifier schemeID="KBO">`}}, expect: rulesFor("BR-CL-11")},
		{name: "seller-vat-check", about: "a Belgian VAT identifier of the seller with wrong check digits",
			edits: []edit{{"<VATIdentifier>BE0476218530</VATIdentifier>", "<VATIdentifier>BE0476218531</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "buyer-vat", about: "the reverse charge without the VAT identifier of the buyer (BT-48)",
			edits: []edit{{"<VATIdentifier>DE273846156</VATIdentifier>", ""}}, expect: rulesFor("BR-AE-02")},
		{name: "buyer-reference", about: "an XRechnung without the Leitweg-ID as buyer reference (BT-10)",
			edits: []edit{{"<BuyerReference>991-33518-27</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
		{name: "day-unit", about: "the seminar days of line 1 in a unit of no list (TAG, the code of Rec 20 is DAY)",
			edits: []edit{{"<Note>Teilnahme TN-01-01</Note>\n    <Quantity>2</Quantity>\n    <UnitCode>DAY</UnitCode>", "<Note>Teilnahme TN-01-01</Note>\n    <Quantity>2</Quantity>\n    <UnitCode>TAG</UnitCode>"}}, expect: rulesFor("BR-CL-23")},
	}},
	// An intra-community supply (K) of the profile EXTENDED in a PDF: a
	// tool wholesaler equips a Polish machine builder's new plant in 241
	// lines, goods with customs tariff number (HS) and country of origin,
	// prices per thousand (NAR, base quantity 1000), pairs (NPR) and cases
	// (XCS), a new outlet discount (66) on lines, an Incoterm discount (70),
	// packing (PC), freight (FC) and insurance (IN) on the document, and
	// commissioning on site under the reverse charge (AE); an advance paid.
	{name: "zugferd-extended-pdf-tool-wholesale-poland-intra-community-incoterm-241-lines", key: vatKey("DE284715932", "WZC-2026-11-7731"), pdf: &scenarioPDF{"factur-x.xml", "EXTENDED"}, variants: []scenarioVariant{
		{name: "delivery-country", about: "an intra-community supply without the address it is delivered to, so no country of delivery (BT-80)",
			edits: []edit{{"<Address><Line1>ul. Portowa 12</Line1><City>Gliwice</City><PostCode>44-102</PostCode><CountryCode>PL</CountryCode></Address>", ""}}, expect: rulesFor("BR-IC-12")},
		{name: "delivery-date", about: "an intra-community supply with neither delivery date (BT-72) nor invoicing period (BG-14)",
			edits: []edit{{"<ActualDeliveryDate>2026-11-13</ActualDeliveryDate>", ""}}, expect: rulesFor("BR-IC-11")},
		{name: "buyer-vat", about: "the Polish buyer without its VAT identifier (BT-48), which K on lines, allowances and charges and AE all need",
			edits: []edit{{"<VATIdentifier>PL6312738109</VATIdentifier>", ""}}, expect: rulesFor("BR-AE-02", "BR-IC-02", "BR-IC-03", "BR-IC-04")},
		{name: "buyer-vat-check", about: "the Polish VAT identifier of the buyer with a wrong check digit",
			edits: []edit{{"<VATIdentifier>PL6312738109</VATIdentifier>", "<VATIdentifier>PL6312738108</VATIdentifier>"}}, expect: rulesFor("BR-INVOCHECK-2")},
		{name: "line-rate", about: "the screws of line 1 in K at the Polish rate of 23 %",
			edits: []edit{{"<VATRate>0</VATRate></VATInformation>\n    <ItemInformation><Name>Zylinderschraube ISO 4762 M5 x 20, 12.9</Name><SellerIdentifier>WZ-36386</SellerIdentifier>", "<VATRate>23</VATRate></VATInformation>\n    <ItemInformation><Name>Zylinderschraube ISO 4762 M5 x 20, 12.9</Name><SellerIdentifier>WZ-36386</SellerIdentifier>"}}, expect: rulesFor("BR-IC-05")},
		{name: "exemption-reason", about: "the breakdown of K without exemption reason (BT-120) or its code (BT-121)",
			edits: []edit{{"<ExemptionReason>Steuerfreie innergemeinschaftliche Lieferung nach § 4 Nr. 1 Buchst. b UStG</ExemptionReason><ExemptionReasonCode>VATEX-EU-IC</ExemptionReasonCode>", ""}}, expect: rulesFor("BR-IC-10")},
		{name: "insurance-code", about: "the transport insurance with the reason code IN, which UNTDID 7161 does not list",
			edits: []edit{{"<Reason>Transportversicherung</Reason>", "<Reason>Transportversicherung</Reason><ReasonCode>IN</ReasonCode>"}}, expect: rulesFor("BR-CL-20")},
		{name: "incoterm-code", about: "the Incoterm discount with the reason code INC, which UNTDID 5189 does not list (it is 70)",
			edits: []edit{{"<ReasonCode>70</ReasonCode>", "<ReasonCode>INC</ReasonCode>"}}, expect: rulesFor("BR-CL-19")},
		{name: "outlet-code", about: "the new outlet discount of line 9 with the reason code 666, which UNTDID 5189 does not list (it is 66)",
			edits: []edit{{"<Amount>241.08</Amount><BaseAmount>4821.60</BaseAmount><Percentage>5</Percentage><Reason>Eröffnungsrabatt Werk Gliwice</Reason><ReasonCode>66</ReasonCode>", "<Amount>241.08</Amount><BaseAmount>4821.60</BaseAmount><Percentage>5</Percentage><Reason>Eröffnungsrabatt Werk Gliwice</Reason><ReasonCode>666</ReasonCode>"}}, expect: rulesFor("BR-CL-19")},
		{name: "tariff-scheme", about: "the customs tariff number of line 1 under the scheme ZT, which UNTDID 7143 does not list (HS)",
			edits: []edit{{`<SellerIdentifier>WZ-36386</SellerIdentifier><ClassificationIdentifier schemeID="HS">`, `<SellerIdentifier>WZ-36386</SellerIdentifier><ClassificationIdentifier schemeID="ZT">`}}, expect: rulesFor("BR-CL-13")},
		{name: "origin-country", about: "the origin of line 1 as UK, which ISO 3166 does not list (GB)",
			edits: []edit{{"<SellerIdentifier>WZ-36386</SellerIdentifier><ClassificationIdentifier schemeID=\"HS\">731815</ClassificationIdentifier><OriginCountryCode>DE</OriginCountryCode>", "<SellerIdentifier>WZ-36386</SellerIdentifier><ClassificationIdentifier schemeID=\"HS\">731815</ClassificationIdentifier><OriginCountryCode>UK</OriginCountryCode>"}}, expect: rulesFor("BR-CL-15")},
		{name: "amount-due", about: "an amount due (BT-115) that does not deduct the advance paid (BT-113)",
			edits: []edit{{"<AmountDue>770382.07</AmountDue>", "<AmountDue>790382.07</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
	}},
	// The zero rate (Z) in an XRechnung, the profile XRECHNUNG in a PDF:
	// photovoltaic systems on four schools at the rate of 0 % of § 12
	// Abs. 3 UStG, survey, roofing, lightning protection and maintenance
	// at 19 %, 179 lines with GTINs, MTK, LS, ANN and a cost centre each;
	// the advance invoice as preceding invoice and its payment deducted.
	{name: "xrechnung-2026-pdf-school-solar-zero-rate-z-179-lines", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE319574022", "SR-2026-1209"), pdf: &scenarioPDF{"xrechnung.xml", "XRECHNUNG"}, variants: []scenarioVariant{
		{name: "module-rate", about: "the modules of line 1 in Z at the rate of 19 %",
			edits: []edit{{"<LineIdentifier>1</LineIdentifier>\n    <Note>Liegenschaft Grundschule Am Lindenhof</Note>\n    <Quantity>10</Quantity>\n    <UnitCode>C62</UnitCode>\n    <NetAmount>2450.00</NetAmount>\n    <BuyerAccountingReference>KST-40-211</BuyerAccountingReference>\n    <PriceDetails><NetPrice>245.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate>", "<LineIdentifier>1</LineIdentifier>\n    <Note>Liegenschaft Grundschule Am Lindenhof</Note>\n    <Quantity>10</Quantity>\n    <UnitCode>C62</UnitCode>\n    <NetAmount>2450.00</NetAmount>\n    <BuyerAccountingReference>KST-40-211</BuyerAccountingReference>\n    <PriceDetails><NetPrice>245.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>Z</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-Z-05")},
		{name: "module-standard", about: "the modules of line 1 at the standard rate of 19 %, the breakdowns unchanged",
			edits: []edit{{"<LineIdentifier>1</LineIdentifier>\n    <Note>Liegenschaft Grundschule Am Lindenhof</Note>\n    <Quantity>10</Quantity>\n    <UnitCode>C62</UnitCode>\n    <NetAmount>2450.00</NetAmount>\n    <BuyerAccountingReference>KST-40-211</BuyerAccountingReference>\n    <PriceDetails><NetPrice>245.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate>", "<LineIdentifier>1</LineIdentifier>\n    <Note>Liegenschaft Grundschule Am Lindenhof</Note>\n    <Quantity>10</Quantity>\n    <UnitCode>C62</UnitCode>\n    <NetAmount>2450.00</NetAmount>\n    <BuyerAccountingReference>KST-40-211</BuyerAccountingReference>\n    <PriceDetails><NetPrice>245.00</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>"}}, expect: rulesFor("BR-S-08", "BR-Z-08")},
		{name: "zero-rate-reason", about: "the breakdown of Z with an exemption reason (BT-120), which only exempt categories take",
			edits: []edit{{"<VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate></VATBreakdown>", "<VATCategoryCode>Z</VATCategoryCode><VATRate>0</VATRate><ExemptionReason>Nullsteuersatz nach § 12 Abs. 3 UStG</ExemptionReason></VATBreakdown>"}}, expect: rulesFor("BR-Z-10")},
		{name: "zero-rate-vat", about: "the breakdown of Z with a VAT amount (BT-117) of 1.00",
			edits: []edit{{"<VATAmount>0.00</VATAmount><VATCategoryCode>Z</VATCategoryCode>", "<VATAmount>1.00</VATAmount><VATCategoryCode>Z</VATCategoryCode>"}}, expect: rulesFor("BR-CO-14", "BR-CO-17", "BR-Z-09")},
		{name: "leitweg-scheme", about: "the Leitweg-ID as electronic address of the buyer (BT-49) under the scheme LWID, the code of the EAS list is 0204",
			edits: []edit{{`<ElectronicAddress schemeID="0204">`, `<ElectronicAddress schemeID="LWID">`}}, expect: rulesFor("BR-CL-25")},
		{name: "buyer-reference", about: "an XRechnung without the Leitweg-ID as buyer reference (BT-10)",
			edits: []edit{{"<BuyerReference>05315000-PV-SCHULEN-01</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
		{name: "seller-telephone", about: "an XRechnung without the telephone number of the seller's contact (BT-42)",
			edits: []edit{{"<Telephone>+49 2203 98410 0</Telephone>", ""}}, expect: rulesFor("BR-DE-6"), reject: true},
		{name: "maintenance-period", about: "an invoicing period (BG-14) of the installation, which the maintenance of 2027 on its line lies outside of",
			edits: []edit{{"<ActualDeliveryDate>2026-11-27</ActualDeliveryDate>", "<ActualDeliveryDate>2026-11-27</ActualDeliveryDate><BillingPeriod><StartDate>2026-08-03</StartDate><EndDate>2026-11-27</EndDate></BillingPeriod>"}}, expect: rulesFor("PEPPOL-EN16931-R111"), reject: true},
	}},
	// A credit note (381) of the profile EN 16931 in a PDF: a food
	// wholesaler credits returns and price corrections of three preceding
	// invoices in 168 lines at 7 and 19 %, the deposit of crates as a
	// charge, the tax point as a code (BT-8 35) and units XCI, XBG, XCR,
	// XCT and XBO.
	{name: "zugferd-en16931-pdf-restaurant-group-credit-note-381-168-lines", cius: zugferdEN16931, key: vatKey("DE276930410", "FG-G-2026-11-0088"), pdf: &scenarioPDF{"factur-x.xml", "EN 16931"}, variants: []scenarioVariant{
		{name: "tax-point-both", about: "the tax point as a date (BT-7) beside its code (BT-8)",
			edits: []edit{{"<TaxPointDateCode>35</TaxPointDateCode>", "<TaxPointDate>2026-11-30</TaxPointDate><TaxPointDateCode>35</TaxPointDateCode>"}}, expect: rulesFor("BR-CO-03")},
		{name: "tax-point-code", about: "the tax point as the code 140, which neither UNTDID 2005 nor 2475 allows for BT-8",
			edits: []edit{{"<TaxPointDateCode>35</TaxPointDateCode>", "<TaxPointDateCode>140</TaxPointDateCode>"}},
			// CII writes the code of delivery 35 as 29 of UNTDID 2475, where FeRD checks it too.
			expect: map[string][]string{"ubl": {"BR-CL-06"}, "cii": {"BR-CL-06", "FX-SCH-A-000588"}}},
		{name: "type-code", about: "the credit note under the type 38, which UNTDID 1001 does not list",
			edits: []edit{{"<DocumentTypeCode>381</DocumentTypeCode>", "<DocumentTypeCode>38</DocumentTypeCode>"}},
			// FeRD's code list of the profile rejects the type as well.
			expect: map[string][]string{"ubl": {"BR-CL-01"}, "cii": {"BR-CL-01", "FX-SCH-A-000555"}}},
		{name: "water-at-7", about: "the water of line 4 at 7 % on its line, the breakdowns unchanged",
			edits: []edit{{"<NetAmount>40.96</NetAmount>\n    <PriceDetails><NetPrice>10.24</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate>", "<NetAmount>40.96</NetAmount>\n    <PriceDetails><NetPrice>10.24</NetPrice></PriceDetails>\n    <VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>7</VATRate>"}}, expect: rulesFor("BR-S-08")},
		{name: "vat-19", about: "the VAT at 19 % in its breakdown (BT-117) 9.00 too high, the VAT total (BT-110) unchanged",
			edits: []edit{{"<VATAmount>472.88</VATAmount>", "<VATAmount>481.88</VATAmount>"}}, expect: rulesFor("BR-CO-14", "BR-CO-17", "BR-S-09")},
		{name: "deposit-reason", about: "the deposit of crates without reason (BT-104) or its code (BT-105)",
			edits: []edit{{"<Reason>Pfand zurückgegebener Kisten</Reason><ReasonCode>ABK</ReasonCode>", ""}}, expect: rulesFor("BR-38", "BR-CO-22")},
		{name: "charge-total", about: "a sum of charges (BT-108) without the deposit, the totals unchanged",
			edits: []edit{{"<ChargeTotal>86.40</ChargeTotal>", "<ChargeTotal>0.00</ChargeTotal>"}}, expect: rulesFor("BR-CO-12", "BR-CO-13")},
		{name: "refund-account", about: "the refund by credit transfer without the account to pay to (BT-84)",
			edits: []edit{{"<AccountIdentifier>DE73500502010200418772</AccountIdentifier>", ""}},
			// CII leaves an empty account, which BR-61 and CII-SR-470 report as well.
			expect: map[string][]string{"ubl": {"BR-50"}, "cii": {"BR-50", "BR-61", "CII-SR-470"}}},
	}},
	// Not subject to VAT (O) in every line of an EXTENDED PDF in CHF: a
	// stand builder bills twelve stands at a fair in Basel to the Swiss
	// organiser, 168 lines in MTK, MTR, KWH, DAY, HUR and KMT; the seller
	// with its tax number only, so it is counted under it, the discount
	// as special agreement (64) and special handling (SH) as charge.
	{name: "zugferd-extended-pdf-trade-fair-stands-basel-chf-not-subject-o-168-lines", key: taxKey("09/140/47715", "MBS-2026-0917"), pdf: &scenarioPDF{"factur-x.xml", "EXTENDED"}, variants: []scenarioVariant{
		{name: "seller-vat", about: "not subject to VAT, but with the VAT identifier of the seller (BT-31)",
			edits: []edit{{"<TaxRegistrationIdentifier>09/140/47715</TaxRegistrationIdentifier>", "<VATIdentifier>DE284715932</VATIdentifier><TaxRegistrationIdentifier>09/140/47715</TaxRegistrationIdentifier>"}},
			// The same for the lines, the allowance and the charge of O.
			expect: rulesFor("BR-O-02", "BR-O-03", "BR-O-04")},
		{name: "buyer-vat", about: "not subject to VAT, but with the Swiss VAT identifier of the buyer (BT-48)",
			edits: []edit{{"<Name>MedTec Fair Basel AG</Name>", "<Name>MedTec Fair Basel AG</Name>\n    <VATIdentifier>CHE114379551</VATIdentifier>"}}, expect: rulesFor("BR-O-02", "BR-O-03", "BR-O-04")},
		{name: "line-rate", about: "the floor space of line 1 not subject to VAT, but with a VAT rate of 0 %",
			edits: []edit{{"<VATInformation><VATCategoryCode>O</VATCategoryCode></VATInformation>\n    <ItemInformation><Name>Systemstand Rahmenbau, Fläche</Name><SellerIdentifier>MB-A14-001</SellerIdentifier>", "<VATInformation><VATCategoryCode>O</VATCategoryCode><VATRate>0</VATRate></VATInformation>\n    <ItemInformation><Name>Systemstand Rahmenbau, Fläche</Name><SellerIdentifier>MB-A14-001</SellerIdentifier>"}}, expect: rulesFor("BR-O-05")},
		{name: "allowance-rate", about: "the discount on the document (BG-20) not subject to VAT, but with a VAT rate of 0 %",
			edits: []edit{{"<VATCategoryCode>O</VATCategoryCode><Reason>Rahmenvertragsrabatt</Reason>", "<VATCategoryCode>O</VATCategoryCode><VATRate>0</VATRate><Reason>Rahmenvertragsrabatt</Reason>"}}, expect: rulesFor("BR-O-06")},
		{name: "charge-rate", about: "the storage of empties (BG-21) not subject to VAT, but with a VAT rate of 0 %",
			edits: []edit{{"<VATCategoryCode>O</VATCategoryCode><Reason>Leergutlagerung", "<VATCategoryCode>O</VATCategoryCode><VATRate>0</VATRate><Reason>Leergutlagerung"}}, expect: rulesFor("BR-O-07")},
		{name: "exemption", about: "the breakdown of O without exemption reason (BT-120) or its code (BT-121)",
			edits: []edit{{"<ExemptionReason>Nicht im Inland steuerbare Leistung, Leistungsort Schweiz</ExemptionReason>", ""}}, expect: rulesFor("BR-O-10")},
		{name: "line-standard", about: "the floor space of line 1 at the standard rate of 19 %, the breakdowns unchanged",
			edits: []edit{{"<VATInformation><VATCategoryCode>O</VATCategoryCode></VATInformation>\n    <ItemInformation><Name>Systemstand Rahmenbau, Fläche</Name><SellerIdentifier>MB-A14-001</SellerIdentifier>", "<VATInformation><VATCategoryCode>S</VATCategoryCode><VATRate>19</VATRate></VATInformation>\n    <ItemInformation><Name>Systemstand Rahmenbau, Fläche</Name><SellerIdentifier>MB-A14-001</SellerIdentifier>"}},
			// The CII rule BR-O-11 counts the tax of the line as another breakdown.
			expect: map[string][]string{"ubl": {"BR-O-08", "BR-O-12", "BR-S-01"}, "cii": {"BR-O-08", "BR-O-11", "BR-O-12", "BR-S-01"}}},
		{name: "currency-code", about: "the Swiss franc as SFR, which ISO 4217 does not list (CHF), on the document and its amounts",
			edits: []edit{{"<DocumentCurrencyCode>CHF</DocumentCurrencyCode>", "<DocumentCurrencyCode>SFR</DocumentCurrencyCode>"}}, expect: rulesFor("BR-CL-03", "BR-CL-04")},
		{name: "unit-code", about: "the electricity of line 11 in KWHR, which UN/ECE Recommendation 20 does not list (KWH)",
			edits: []edit{{"<UnitCode>KWH</UnitCode>\n    <NetAmount>391.02</NetAmount>", "<UnitCode>KWHR</UnitCode>\n    <NetAmount>391.02</NetAmount>"}}, expect: rulesFor("BR-CL-23")},
		{name: "charge-code", about: "the storage of empties with the reason code SHX, which UNTDID 7161 does not list (SH)",
			edits: []edit{{"<ReasonCode>SH</ReasonCode>", "<ReasonCode>SHX</ReasonCode>"}}, expect: rulesFor("BR-CL-20")},
		{name: "amount-due", about: "an amount due (BT-115) that does not deduct the advance paid (BT-113)",
			edits: []edit{{"<AmountDue>110718.54</AmountDue>", "<AmountDue>170718.54</AmountDue>"}}, expect: rulesFor("BR-CO-16")},
		{name: "country-code", about: "the Swiss buyer with the country code SW, which ISO 3166-1 does not list (CH)",
			edits: []edit{{"<City>Basel</City><PostCode>4058</PostCode><CountryCode>CH</CountryCode></PostalAddress>", "<City>Basel</City><PostCode>4058</PostCode><CountryCode>SW</CountryCode></PostalAddress>"}}, expect: rulesFor("BR-CL-14")},
	}},
	// An XRechnung in a PDF of 229 lines: every charging session of a
	// district's electric fleet as its own line in KWH with its day as
	// line period inside the invoicing period, the charging point and the
	// licence plate as item attributes (BG-32), a cost centre per car,
	// monthly fees (MON) and blocking fees per minute (MIN).
	{name: "xrechnung-2026-pdf-ev-fleet-charging-sessions-kwh-attributes-229-lines", cius: map[string]string{"ubl": "XRechnung 3.0.2 Summer 2026 Bugfix", "cii": "XRechnung 3.0.2 Summer 2026 Bugfix"}, key: vatKey("DE811907980", "SWL-EM-2026-11-0384"), pdf: &scenarioPDF{"xrechnung.xml", "XRECHNUNG"}, variants: []scenarioVariant{
		{name: "session-after-period", about: "the session of line 2 on 1 December, after the invoicing period (BG-14) of November",
			edits: []edit{{"<LineIdentifier>2</LineIdentifier>\n    <Note>Betriebshof Mittelfeld</Note>\n    <Quantity>10.8</Quantity>\n    <UnitCode>KWH</UnitCode>\n    <NetAmount>5.83</NetAmount>\n    <BuyerAccountingReference>KST-11-110</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-28</StartDate><EndDate>2026-11-28</EndDate></BillingPeriod>", "<LineIdentifier>2</LineIdentifier>\n    <Note>Betriebshof Mittelfeld</Note>\n    <Quantity>10.8</Quantity>\n    <UnitCode>KWH</UnitCode>\n    <NetAmount>5.83</NetAmount>\n    <BuyerAccountingReference>KST-11-110</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-12-01</StartDate><EndDate>2026-12-01</EndDate></BillingPeriod>"}}, expect: rulesFor("PEPPOL-EN16931-R111"), reject: true},
		{name: "session-reversed", about: "the line period of line 2 ending (BT-135) before it starts (BT-134)",
			edits: []edit{{"<LineIdentifier>2</LineIdentifier>\n    <Note>Betriebshof Mittelfeld</Note>\n    <Quantity>10.8</Quantity>\n    <UnitCode>KWH</UnitCode>\n    <NetAmount>5.83</NetAmount>\n    <BuyerAccountingReference>KST-11-110</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-28</StartDate><EndDate>2026-11-28</EndDate></BillingPeriod>", "<LineIdentifier>2</LineIdentifier>\n    <Note>Betriebshof Mittelfeld</Note>\n    <Quantity>10.8</Quantity>\n    <UnitCode>KWH</UnitCode>\n    <NetAmount>5.83</NetAmount>\n    <BuyerAccountingReference>KST-11-110</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-28</StartDate><EndDate>2026-11-27</EndDate></BillingPeriod>"}}, expect: rulesFor("BR-30")},
		{name: "attribute-value", about: "the charging point of line 2 as an item attribute without value (BT-161)",
			edits: []edit{{"<SellerIdentifier>LS-DC</SellerIdentifier><Attribute><Name>Ladepunkt</Name><Value>DE*SWL*E2210*02</Value></Attribute><Attribute><Name>Kennzeichen</Name><Value>H-RH 4001 E</Value></Attribute></ItemInformation>\n  </Line>\n  <Line>\n    <LineIdentifier>3</LineIdentifier>", "<SellerIdentifier>LS-DC</SellerIdentifier><Attribute><Name>Ladepunkt</Name></Attribute><Attribute><Name>Kennzeichen</Name><Value>H-RH 4001 E</Value></Attribute></ItemInformation>\n  </Line>\n  <Line>\n    <LineIdentifier>3</LineIdentifier>"}}, expect: map[string][]string{"ubl": {"BR-54"}, "cii": {"BR-54", "CII-SR-072"}}},
		{name: "line-net", about: "the net amount of line 2 (BT-131) 0.01 too high, the totals unchanged",
			edits: []edit{{"<LineIdentifier>2</LineIdentifier>\n    <Note>Betriebshof Mittelfeld</Note>\n    <Quantity>10.8</Quantity>\n    <UnitCode>KWH</UnitCode>\n    <NetAmount>5.83</NetAmount>\n    <BuyerAccountingReference>KST-11-110</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-28</StartDate><EndDate>2026-11-28</EndDate></BillingPeriod>", "<LineIdentifier>2</LineIdentifier>\n    <Note>Betriebshof Mittelfeld</Note>\n    <Quantity>10.8</Quantity>\n    <UnitCode>KWH</UnitCode>\n    <NetAmount>5.84</NetAmount>\n    <BuyerAccountingReference>KST-11-110</BuyerAccountingReference>\n    <BillingPeriod><StartDate>2026-11-28</StartDate><EndDate>2026-11-28</EndDate></BillingPeriod>"}},
			// BR-S-08 of CII finds the cent too; that of UBL allows the
			// taxable amount to differ from the sum by less than 1.00.
			expect: map[string][]string{"ubl": {"BR-CO-10"}, "cii": {"BR-CO-10", "BR-S-08"}}},
		{name: "unit-code", about: "the monthly fee of line 1 in MONTH, which UN/ECE Recommendation 20 does not list (MON)",
			edits: []edit{{"<LineIdentifier>1</LineIdentifier>\n    <Quantity>1</Quantity>\n    <UnitCode>MON</UnitCode>", "<LineIdentifier>1</LineIdentifier>\n    <Quantity>1</Quantity>\n    <UnitCode>MONTH</UnitCode>"}}, expect: rulesFor("BR-CL-23")},
		{name: "vat-amount", about: "the VAT in the breakdown (BT-117) 9.00 too high, the VAT total (BT-110) unchanged",
			edits: []edit{{"<VATAmount>565.25</VATAmount>", "<VATAmount>574.25</VATAmount>"}}, expect: rulesFor("BR-CO-14", "BR-CO-17", "BR-S-09")},
		{name: "allowance-code", about: "the discount on the document with the reason code 9, which UNTDID 5189 does not list (95)",
			edits: []edit{{"<ReasonCode>95</ReasonCode>", "<ReasonCode>9</ReasonCode>"}}, expect: rulesFor("BR-CL-19")},
		{name: "leitweg-scheme", about: "the Leitweg-ID as electronic address of the buyer (BT-49) under the scheme LWID, the code of the EAS list is 0204",
			edits: []edit{{`<ElectronicAddress schemeID="0204">`, `<ElectronicAddress schemeID="LWID">`}}, expect: rulesFor("BR-CL-25")},
		{name: "buyer-reference", about: "an XRechnung without the Leitweg-ID as buyer reference (BT-10)",
			edits: []edit{{"<BuyerReference>03241001-EMOB-2026</BuyerReference>", ""}}, expect: rulesFor("BR-DE-15"), reject: true},
	}},
	// Sub-lines in CII as the profile EXTENDED of ZUGFeRD writes them
	// (ram:ParentLineID, ram:LineStatusReasonCode GROUP and DETAIL), written
	// by hand in a PDF: the group lines carry no amount, so EN 16931, which
	// counts every line, adds up; the UBL holds the same lines flat.
	{name: "handwritten-zugferd-extended-pdf-shopfitting-group-sub-lines", key: vatKey("DE304182765", "LH-2026-0412"), handwritten: true, pdf: &scenarioPDF{"factur-x.xml", "EXTENDED"}},
}

// vatKey and taxKey are counting keys: the kind of seller identifier,
// the identifier and the document number, separated by tabs.
func vatKey(id, number string) string { return "VAT\t" + id + "\t" + number }
func taxKey(id, number string) string { return "TAX\t" + id + "\t" + number }

// countKey is the key of a BillingDocument under which the server counts
// it, see vatKey and taxKey; "" without seller identifier or document
// number.
func countKey(t *testing.T, bd []byte) string {
	t.Helper()
	var d struct {
		Number string `xml:"DocumentNumber"`
		Seller struct {
			VAT string `xml:"VATIdentifier"`
			Tax string `xml:"TaxRegistrationIdentifier"`
		} `xml:"Seller"`
	}
	if err := xml.Unmarshal(bd, &d); err != nil {
		t.Fatal(err)
	}
	number := strings.TrimSpace(d.Number)
	vat, tax := strings.TrimSpace(d.Seller.VAT), strings.TrimSpace(d.Seller.Tax)
	switch {
	case number == "":
		return ""
	case vat != "":
		return vatKey(vat, number)
	case tax != "":
		return taxKey(tax, number)
	}
	return ""
}

// TestScenarios keeps the documents of tests/scenarios current and checks
// them.
func TestScenarios(t *testing.T) {
	c := shared(t)
	sheets := map[string]func(string) string{}
	for _, syntax := range []string{"ubl", "cii"} {
		sheet := compileFile(t, "mapping/"+syntax+"/billing-to-"+syntax+".xsl")
		sheets[syntax] = func(doc string) string {
			out, err := transform(sheet, doc, nil)
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
	}
	type expectation struct {
		rules   []string
		verdict Verdict
		cius    string
		key     string
		src     string       // the BillingDocument a valid document must map back to
		pdf     *scenarioPDF // the container of a PDF
	}
	want := map[string]expectation{}
	var pdf *scenarioPDF // of the scenario being written
	writeFile := func(file string, doc []byte, e expectation) {
		want[file] = e
		if *updateScenarios {
			if err := os.WriteFile(file, doc, 0o644); err != nil {
				t.Fatal(err)
			}
		} else if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, doc) && !(strings.HasSuffix(file, ".pdf") && samePDF(got, doc)) {
			t.Errorf("%s is not what TestScenarios writes, rewrite it with -update-scenarios", file)
		}
	}
	write := func(file, doc string, e expectation) {
		writeFile(file, []byte(doc), e)
		if pdf != nil && strings.HasSuffix(file, "-cii.xml") {
			e.pdf = pdf
			writeFile(strings.TrimSuffix(file, ".xml")+".pdf", pdfOf(pdf, doc), e)
		}
	}
	header := func(doc, about string, rules []string) string {
		if !strings.HasPrefix(doc, xmlDecl) {
			t.Fatalf("no XML declaration: %.80s", doc)
		}
		head := "<!-- Generated by TestScenarios from billing.xml: " + about + ". -->"
		if len(rules) > 0 {
			head = "<!-- rules: " + strings.Join(rules, " ") + " -->\n" + head
		}
		return xmlDecl + "\n" + head + "\n" + strings.TrimPrefix(doc, xmlDecl)
	}
	for _, s := range scenarios {
		dir := filepath.Join(scenariosDir, s.name)
		pdf = s.pdf
		if s.handwritten {
			docs, _ := filepath.Glob(filepath.Join(dir, "*.xml"))
			for _, f := range docs {
				name := filepath.Base(f)
				syntax := strings.TrimSuffix(name[strings.LastIndex(name, "-")+1:], ".xml")
				b, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				var e expectation
				switch {
				case strings.HasPrefix(name, "valid-"):
					e = expectation{verdict: VerdictValid, cius: s.cius[syntax], key: s.key}
				case strings.HasPrefix(name, "invalid-"):
					m := rulesNote.FindStringSubmatch(string(b))
					if m == nil {
						t.Fatalf("%s: no rules comment", f)
					}
					rules := strings.Fields(m[1])
					sort.Strings(rules)
					e = expectation{rules: rules, verdict: VerdictInvalid, cius: s.cius[syntax]}
				default:
					continue
				}
				want[f] = e
				// A handwritten CII document goes into its PDF as written.
				if pdf != nil && syntax == "cii" {
					e.pdf = pdf
					writeFile(strings.TrimSuffix(f, ".xml")+".pdf", pdfOf(pdf, string(b)), e)
				}
			}
			t.Run(s.name+"/same-values", func(t *testing.T) {
				var got []string
				for _, syntax := range []string{"ubl", "cii"} {
					b, err := os.ReadFile(filepath.Join(dir, "valid-"+syntax+".xml"))
					if err != nil {
						t.Fatal(err)
					}
					l, err := leaves(string(check(t, c, b).BillingDocument))
					if err != nil {
						t.Fatal(err)
					}
					got = append(got, renderLeaves(l))
				}
				if got[0] != got[1] {
					t.Errorf("UBL and CII differ\nUBL:\n%s\nCII:\n%s", got[0], got[1])
				}
			})
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, "billing.xml"))
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		if *updateScenarios {
			old, _ := filepath.Glob(filepath.Join(dir, "*valid-*.xml"))
			warned, _ := filepath.Glob(filepath.Join(dir, "warning-*.xml"))
			pdfs, _ := filepath.Glob(filepath.Join(dir, "*.pdf"))
			old = append(append(old, warned...), pdfs...)
			for _, f := range old {
				os.Remove(f)
			}
		}
		for _, syntax := range []string{"ubl", "cii"} {
			write(filepath.Join(dir, "valid-"+syntax+".xml"), header(sheets[syntax](src), "the scenario", nil),
				expectation{verdict: VerdictValid, cius: s.cius[syntax], key: s.key, src: src})
			for _, v := range s.variants {
				if v.only != "" && v.only != syntax {
					continue
				}
				rules := append([]string(nil), v.rules(syntax)...)
				if len(rules) == 0 {
					t.Fatalf("%s/%s: no rules for %s", s.name, v.name, syntax)
				}
				sort.Strings(rules)
				doc := header(sheets[syntax](apply(t, src, v.edits)), v.about, rules)
				verdict := VerdictInvalid
				if v.reject {
					verdict = VerdictReject
				}
				if v.warn {
					write(filepath.Join(dir, "warning-"+v.name+"-"+syntax+".xml"), doc, expectation{rules: rules, verdict: VerdictValid, cius: s.cius[syntax], key: s.key})
					continue
				}
				write(filepath.Join(dir, "invalid-"+v.name+"-"+syntax+".xml"), doc, expectation{rules: rules, verdict: verdict, cius: s.cius[syntax]})
			}
		}
	}

	// keys.txt lists the counting key of every valid document, "-" for
	// none, for the tests of the server's measurements.
	var keys []string
	for f, e := range want {
		if e.verdict == VerdictValid && len(e.rules) == 0 {
			k := e.key
			if k == "" {
				k = "-"
			}
			keys = append(keys, filepath.ToSlash(strings.TrimPrefix(f, scenariosDir+string(filepath.Separator)))+"\t"+k)
		}
	}
	sort.Strings(keys)
	keysFile := filepath.Join(scenariosDir, "keys.txt")
	keysText := "# The key the server counts each valid document by, separated by tabs:\n" +
		"# the document, VAT and BT-31 or else TAX and BT-32, and BT-1, as written\n" +
		"# in the document (the server normalises the identifier); - for none.\n" +
		"# Written by TestScenarios.\n" +
		strings.Join(keys, "\n") + "\n"
	if *updateScenarios {
		if err := os.WriteFile(keysFile, []byte(keysText), 0o644); err != nil {
			t.Fatal(err)
		}
	} else if got, err := os.ReadFile(keysFile); err != nil || string(got) != keysText {
		t.Errorf("%s is not what TestScenarios writes, rewrite it with -update-scenarios", keysFile)
	}

	files, _ := filepath.Glob(filepath.Join(scenariosDir, "*", "*.xml"))
	pdfs, _ := filepath.Glob(filepath.Join(scenariosDir, "*", "*.pdf"))
	files = append(files, pdfs...)
	if len(files) == 0 {
		t.Fatal("no documents in " + scenariosDir)
	}
	sort.Strings(files)
	for _, f := range files {
		if filepath.Base(f) == "billing.xml" {
			continue // a BillingDocument is no input of invocheck
		}
		e, ok := want[f]
		if !ok {
			t.Errorf("%s is no document of a scenario: delete it", f)
			continue
		}
		t.Run(strings.TrimPrefix(filepath.ToSlash(f), scenariosDir+"/"), func(t *testing.T) {
			t.Parallel()
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			r := check(t, c, b)
			if e.pdf != nil {
				// The container raises nothing, not even a warning.
				if r.Container == nil || r.Container.File != e.pdf.name || r.Container.ConformanceLevel != e.pdf.level {
					t.Errorf("container %+v, want %s of the level %s", r.Container, e.pdf.name, e.pdf.level)
				}
				for _, fi := range r.Findings {
					if fi.Source == SourcePDF {
						t.Errorf("finding of the PDF: %+v", fi)
					}
				}
			}
			wanted := map[string]bool{}
			for _, w := range e.rules {
				wanted[w] = true
			}
			seen := map[string]bool{}
			var got []string
			for _, fi := range r.Findings {
				// Warnings count only where expected.
				if fi.Severity != Fatal && !wanted[fi.Rule] {
					continue
				}
				rule := fi.Rule
				if rule == "" {
					rule = "(structural)"
				}
				if !seen[rule] {
					seen[rule] = true
					got = append(got, rule)
				}
			}
			sort.Strings(got)
			if strings.Join(got, " ") != strings.Join(e.rules, " ") {
				t.Fatalf("%v, want %v\n%+v", got, e.rules, r.Findings)
			}
			if r.Verdict != e.verdict || r.Valid != (e.verdict != VerdictInvalid) {
				t.Errorf("verdict %v, valid=%v, want %v", r.Verdict, r.Valid, e.verdict)
			}
			if r.CIUS != e.cius {
				t.Errorf("CIUS %q, want %q", r.CIUS, e.cius)
			}
			if e.verdict == VerdictValid {
				if k := countKey(t, r.BillingDocument); k != e.key {
					t.Errorf("counting key %q, want %q", k, e.key)
				}
			}
			if e.src == "" {
				return
			}
			a, err := leaves(e.src)
			if err != nil {
				t.Fatal(err)
			}
			g, err := leaves(string(r.BillingDocument))
			if err != nil {
				t.Fatal(err)
			}
			if x, y := renderLeaves(a), renderLeaves(g); x != y {
				t.Errorf("values differ from billing.xml\nwant:\n%s\ngot:\n%s", x, y)
			}
		})
	}
}
