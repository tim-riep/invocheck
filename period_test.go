package invocheck

import (
	"os"
	"strings"
	"testing"
)

// TestUBLInvoicePeriod checks the cac:InvoicePeriod of a UBL document, which
// holds the invoicing period (BG-14) and the tax point date code (BT-8).
func TestUBLInvoicePeriod(t *testing.T) {
	src, err := os.ReadFile("tests/ubl/BASE/valid-totals-full.xml")
	if err != nil {
		t.Fatal(err)
	}
	insert := func(period string) []byte {
		doc := strings.Replace(string(src), "<cbc:DocumentCurrencyCode>", period+"<cbc:DocumentCurrencyCode>", 1)
		if doc == string(src) {
			t.Fatal("not inserted")
		}
		return []byte(doc)
	}
	for name, tc := range map[string]struct {
		period, want, location string
	}{
		"tax point code only": {`<cac:InvoicePeriod><cbc:DescriptionCode>3</cbc:DescriptionCode></cac:InvoicePeriod>`, "", ""},
		"start date":          {`<cac:InvoicePeriod><cbc:StartDate>2026-10-01</cbc:StartDate></cac:InvoicePeriod>`, "", ""},
		"empty":               {`<cac:InvoicePeriod/>`, "BR-CO-19", "/Invoice[1]/cac:InvoicePeriod[1]"},
	} {
		r := check(t, shared(t), insert(tc.period))
		if tc.want == "" {
			if !r.Valid {
				t.Errorf("%s: %+v", name, r.Findings)
			}
			continue
		}
		if len(r.Findings) != 1 || r.Findings[0].Rule != tc.want || r.Findings[0].Location != tc.location {
			t.Errorf("%s: %+v, want %s at %s", name, r.Findings, tc.want, tc.location)
		}
	}
}
