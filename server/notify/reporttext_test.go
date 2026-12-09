package notify

import (
	"bytes"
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
	if !strings.Contains(r.Text, "angehängt (report-R_1__.html)") {
		t.Errorf("text without the attachment:\n%s", r.Text)
	}
	// Without the HTML report (an automatic mail of a check with html=0)
	// the text claims no attachment (review CB1).
	r = ReportOf("en", "Acme", "s@x.test", "ap@acme.test", "", j, rep, nil)
	if strings.Contains(r.Text, "attached") || !strings.Contains(r.Text, "\n\nAnswer this mail to reach Acme.\n") {
		t.Errorf("text without a report:\n%s", r.Text)
	}
}

// Only a mail no person sent carries Auto-Submitted (review CB2).
func TestReportAutoSubmitted(t *testing.T) {
	n := New(Options{DB: openDB(t), SMTP: SMTP{From: "x@platform.test"}})
	for _, auto := range []bool{false, true} {
		msg, err := n.composeReport(Report{To: "s@x.test", Subject: "s", Text: "t", Automatic: auto})
		if err != nil {
			t.Fatal(err)
		}
		if got := bytes.Contains(msg, []byte("Auto-Submitted: auto-generated")); got != auto {
			t.Errorf("automatic %v: Auto-Submitted %v\n%s", auto, got, msg)
		}
	}
	f := &store.SubmitForward{LinkName: "Bolt", To: "ap@acme.test"}
	if m := SubmitForward("en", "Acme", f, &store.Job{ID: "j1"}, []byte("<Invoice/>"), ""); !m.Automatic {
		t.Error("a forward is not automatic")
	}
}
