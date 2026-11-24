package invocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestUBLCreditNoteCodes checks that the mapping to UBL writes a CreditNote
// for every type code (BT-3) that CEN allows only in a CreditNote
// (BR-CL-01), and an Invoice for the others, among them 81, which CEN
// allows in both and the mapping writes as a CreditNote.
func TestUBLCreditNoteCodes(t *testing.T) {
	sheet := compileFile(t, "mapping/ubl/billing-to-ubl.xsl")
	b, err := os.ReadFile(filepath.Join(scenariosDir, "scrap-self-billed-credit-note", "billing.xml"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	const code = "<DocumentTypeCode>261</DocumentTypeCode>"
	if !strings.Contains(src, code) {
		t.Fatal("no type code 261 in the scenario")
	}
	creditNotes := strings.Fields("81 83 261 262 296 308 381 396 420 458 502 503 532")
	invoices := strings.Fields("71 80 82 84 102 130 202 203 204 211 218 219 295 325 326 331 380 382 383 384 385 386 387 388 389 390 393 394 395 456 457 471 472 473 500 501 527 553 575 623 633 751 780 817 870 875 876 877 935")
	for _, set := range []struct {
		root  string
		codes []string
	}{{"<CreditNote ", creditNotes}, {"<Invoice ", invoices}} {
		for _, c := range set.codes {
			out, err := transform(sheet, strings.Replace(src, code, "<DocumentTypeCode>"+c+"</DocumentTypeCode>", 1), nil)
			if err != nil {
				t.Fatal(c, err)
			}
			if !strings.Contains(out, set.root) {
				t.Errorf("type code %s: not written as %s", c, strings.TrimSpace(strings.Trim(set.root, "<")))
			}
		}
	}
}
