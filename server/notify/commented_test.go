package notify

import (
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/store"
)

// The mail of a comment quotes it line by line (no header can be
// injected), names the author, the invoice and the link.
func TestCommented(t *testing.T) {
	j := &store.Job{ID: "j1", Summary: store.Summary{Verdict: "invalid",
		Invoice: store.Invoice{Number: "R-1\nBcc: x", Seller: "ACME", Amount: "10.00", Currency: "EUR"}}}
	r := Commented("de", "Beta GmbH", "ann@beta.test", "bob@beta.test", j, "Gutschrift angefragt\r\nBcc: y", "https://p.test/beta/panel/jobs/j1")
	if r.To != "ann@beta.test" || !r.Automatic || r.Subject != "Kommentar zur Prüfung der Rechnung R-1 Bcc: x" {
		t.Errorf("mail %+v", r)
	}
	for _, want := range []string{"bob@beta.test hat diese Ihnen zugewiesene Prüfung von Beta GmbH", "> Gutschrift angefragt\n> Bcc: y\n",
		"Verkäufer: ACME\n", "Zahlbetrag: 10.00 EUR\n", "Ergebnis: ungültig\n", "Prüfung: j1\n", "Im Panel öffnen:\nhttps://p.test/beta/panel/jobs/j1"} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("no %q in\n%s", want, r.Text)
		}
	}
	j.Summary = store.Summary{}
	r = Commented("fr", "Beta", "ann@beta.test", "api key erp (id 1)", j, "ok", "")
	if r.Subject != "Comment on check j1" || !strings.Contains(r.Text, "api key erp (id 1) commented on this check of Beta assigned to you") ||
		strings.Contains(r.Text, "panel") {
		t.Errorf("without facts: %+v", r)
	}
}
