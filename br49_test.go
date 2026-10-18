package invocheck

import (
	"os"
	"strings"
	"testing"
)

// TestBR49 checks BR-49 as CEN checks it: in CII payment instructions of
// nothing but the remittance information (BT-83), the mandate reference
// (BT-89) and the creditor identifier (BT-90) need no payment means code
// (tests/cii/BR-49/valid-*-only.xml); in UBL every cac:PaymentMeans needs
// one. See docs/deviations.md.
func TestBR49(t *testing.T) {
	b, err := os.ReadFile("tests/ubl/BASE/valid-totals-full.xml")
	if err != nil {
		t.Fatal(err)
	}
	means := "<cac:PaymentMeans>\n    <cbc:PaymentID>RE-2026-0001</cbc:PaymentID>\n  </cac:PaymentMeans>\n  <cac:TaxTotal>"
	doc := strings.Replace(string(b), "<cac:TaxTotal>", means, 1)
	r := check(t, shared(t), []byte(doc))
	if got := findingKeys(r); got != "syntax:BR-49" {
		t.Errorf("UBL payment means without code: findings %q, want %q", got, "syntax:BR-49")
	}
}
