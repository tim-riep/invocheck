package notify

import (
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/store"
)

// The mail to an assignee names who assigned which check, the invoice's
// facts in one line each and the link; without an invoice number the
// subject names the check, and an unknown language is English.
func TestAssigned(t *testing.T) {
	j := &store.Job{ID: "j1", InputName: "inv.xml", Summary: store.Summary{Verdict: "reject",
		Invoice: store.Invoice{Number: "R-1\nBcc: x", Seller: "ACME", Amount: "10.00", Currency: "EUR"}}}
	r := Assigned("fr", "Beta GmbH", "ann@beta.test", "bob@beta.test", j, "https://p.test/beta/panel/jobs/j1")
	if r.To != "ann@beta.test" || !r.Automatic || r.Subject != "Check of invoice R-1 Bcc: x assigned to you" {
		t.Errorf("mail %+v", r)
	}
	for _, want := range []string{"bob@beta.test assigned this check of Beta GmbH to you", "Seller: ACME\n", "Amount due: 10.00 EUR\n",
		"Result: rejected\n", "File: inv.xml\n", "Check: j1\n", "https://p.test/beta/panel/jobs/j1"} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("no %q in\n%s", want, r.Text)
		}
	}
	j.Summary = store.Summary{}
	r = Assigned("de", "Beta GmbH", "ann@beta.test", "api key erp (id 1)", j, "")
	if r.Subject != "Prüfung j1 Ihnen zugewiesen" || strings.Contains(r.Text, "Ergebnis") || strings.Contains(r.Text, "Panel") {
		t.Errorf("without facts: %+v", r)
	}
	if (*Notifier)(nil).JobLink("beta", "j1") != "" || New(Options{PanelURL: "https://p.test/{tenant}/panel/"}).JobLink("beta", "j1") != "https://p.test/beta/panel/jobs/j1" {
		t.Error("JobLink")
	}
}

func TestAssignedMany(t *testing.T) {
	js := []*store.Job{
		{ID: "j1", Summary: store.Summary{Verdict: "invalid", Invoice: store.Invoice{Number: "R-1", Seller: "ACME\nBcc: x", Amount: "10.00", Currency: "EUR"}}},
		{ID: "j2", InputName: "scan.pdf"},
	}
	r := AssignedMany("de", "Beta GmbH", "ann@beta.test", "bob@beta.test", js, "https://p.test/beta/panel/jobs?assignee=me&handled=no", "")
	if r.To != "ann@beta.test" || !r.Automatic || r.Subject != "2 Prüfungen Ihnen zugewiesen" {
		t.Errorf("mail %+v", r)
	}
	for _, want := range []string{"bob@beta.test hat Ihnen diese 2 Prüfungen von Beta GmbH", "- R-1, ACME Bcc: x, 10.00 EUR, ungültig, Prüfung j1\n",
		"- scan.pdf, Prüfung j2\n", "Ihre offenen Prüfungen im Panel:\nhttps://p.test/beta/panel/jobs?assignee=me&handled=no"} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("no %q in\n%s", want, r.Text)
		}
	}
	if one := AssignedMany("en", "Beta", "ann@beta.test", "bob@beta.test", js[:1], "list", "https://p.test/j1"); one.Subject != "Check of invoice R-1 assigned to you" ||
		!strings.Contains(one.Text, "https://p.test/j1") {
		t.Errorf("one check: %+v", one)
	}
	if (*Notifier)(nil).MyChecksLink("beta") != "" || New(Options{PanelURL: "https://p.test/{tenant}/panel/"}).MyChecksLink("beta") != "https://p.test/beta/panel/jobs?assignee=me&handled=no" {
		t.Error("MyChecksLink")
	}
}
