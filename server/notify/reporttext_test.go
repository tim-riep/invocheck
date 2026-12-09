package notify

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/store"
)

// The text lists the first errors, counts the rest, leaves out warnings
// and names the tenant once per line; the file name is safe.
func TestReportOf(t *testing.T) {
	j := &store.Job{ID: "j1", Summary: store.Summary{Verdict: "invalid", CIUS: "XRechnung 3.0",
		Invoice: store.Invoice{Number: "R/1 ü", Date: "2026-12-01", Amount: "10.00", Currency: "EUR"}}}
	rep := &invocheck.Report{}
	for i := 0; i < 25; i++ {
		rep.Findings = append(rep.Findings, invocheck.Finding{Rule: fmt.Sprintf("BR-%d", i), Severity: invocheck.Fatal, Message: "bad\nthing"})
	}
	rep.Findings = append(rep.Findings, invocheck.Finding{Rule: "W-1", Severity: invocheck.Warning, Message: "warn"})
	r := ReportOf("de", "Acme\nGmbH", "s@x.test", "", "", j, rep, []byte("<html>"))
	if r.Subject != "Rechnung R/1 ü: ungültig (geprüft von Acme GmbH)" || r.Sender != "Acme GmbH" || r.FileName != "report-R_1__.html" {
		t.Errorf("%q %q %q", r.Subject, r.Sender, r.FileName)
	}
	for _, want := range []string{"Acme GmbH hat Ihre Rechnung R/1 ü vom 2026-12-01 (10.00 EUR) gegen", "EN 16931 / XRechnung 3.0.",
		"Ergebnis: ungültig (25 Fehler)", "- BR-19: bad thing\n- und 5 weitere, siehe Bericht\n"} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("text without %q:\n%s", want, r.Text)
		}
	}
	if strings.Contains(r.Text, "W-1") || strings.Contains(r.Text, "BR-20:") || strings.Contains(r.Text, "Antworten") || strings.Contains(r.Text, "Nachricht") {
		t.Errorf("text:\n%s", r.Text)
	}
}
