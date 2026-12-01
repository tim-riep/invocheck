package invocheck

import (
	"strings"
	"testing"
)

// peppolBase is the XRechnung of the CIUS cases as an invoice of Peppol BIS
// Billing 3.0: business process (BT-23), electronic addresses of seller and
// buyer, a specification identifier of Peppol.
func peppolBase(t *testing.T) string {
	t.Helper()
	return apply(t, xrechnungBase(t, "2026-10-17"), []edit{
		{"<SpecificationIdentifier>" + xrechnungID + "</SpecificationIdentifier>", "<SpecificationIdentifier>" + peppolBilling + "</SpecificationIdentifier>"},
		{"<ActualDeliveryDate>2024-07-01</ActualDeliveryDate>", "<ActualDeliveryDate>2026-10-01</ActualDeliveryDate>"},
	})
}

// TestPeppolNotIncluded checks invoices of Peppol BIS Billing 3.0, whose
// rules invocheck does not include: they are checked as EN 16931, with a
// warning that the rules of Peppol are not, and no rule of Peppol
// (PEPPOL-EN16931-R0nn) is reported, also where an invoice breaks one.
func TestPeppolNotIncluded(t *testing.T) {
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
	for _, tc := range []struct {
		name  string
		edits []edit
	}{
		{"valid", nil},
		// PEPPOL-EN16931-R001 (business process) and R010 (buyer electronic
		// address), which invocheck does not check for Peppol.
		{"without-process", []edit{{"<BusinessProcess>urn:fdc:peppol.eu:2017:poacc:billing:01:1.0</BusinessProcess>", ""}}},
		{"without-buyer-address", []edit{{`<ElectronicAddress schemeID="EM">invoice@buyer.example</ElectronicAddress>`, ""}}},
	} {
		for _, syntax := range []string{"ubl", "cii"} {
			t.Run(tc.name+"-"+syntax, func(t *testing.T) {
				doc := sheets[syntax](apply(t, peppolBase(t), tc.edits))
				for _, lang := range []string{"de", "en"} {
					r, err := shared(t).CheckLanguage(t.Context(), []byte(doc), lang)
					if err != nil {
						t.Fatal(err)
					}
					if !r.Valid || r.Verdict != VerdictValid || r.CIUS != "" {
						t.Errorf("%s: valid=%v verdict=%v CIUS=%q %+v", lang, r.Valid, r.Verdict, r.CIUS, r.Findings)
					}
					var warned int
					for _, f := range r.Findings {
						if strings.HasPrefix(f.Rule, "PEPPOL-") {
							t.Errorf("%s: rule of Peppol reported: %+v", lang, f)
						}
						if f.Source == SourceCIUS {
							warned++
							want := "invocheck enthält diese Regeln nicht"
							if lang == "en" {
								want = "invocheck does not include these rules"
							}
							if f.Severity != Warning || f.Rule != "" || !strings.Contains(f.Message, "Peppol BIS Billing 3.0") || !strings.Contains(f.Message, want) {
								t.Errorf("%s: %+v", lang, f)
							}
						}
					}
					if warned != 1 {
						t.Errorf("%s: %d warnings of the CIUS, want 1: %+v", lang, warned, r.Findings)
					}
				}
			})
		}
	}
}
