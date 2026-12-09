package notify

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

// The reminder names the open checks, the oldest first, with the day
// each was assigned and its link, the rest as a count, and the link to
// the user's open checks; in German as well.
func TestReminderMail(t *testing.T) {
	n := New(Options{PanelURL: "https://p.test/{tenant}/panel/"})
	at := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	js := []*store.Job{
		{ID: "j1", Assignee: &store.Assignee{At: at}, Summary: store.Summary{Verdict: "invalid",
			Invoice: store.Invoice{Number: "R-1", Seller: "ACME\nBcc: x", Amount: "10.00", Currency: "EUR"}}},
		{ID: "j2", InputName: "scan.pdf"},
	}
	r := n.Reminder("en", "beta", "Beta GmbH", "ann@beta.test", js, 5)
	if r.To != "ann@beta.test" || !r.Automatic || r.Subject != "invocheck: 5 open checks of Beta GmbH" {
		t.Errorf("mail %+v", r)
	}
	for _, want := range []string{"5 checks of Beta GmbH in invocheck are assigned to you and not handled yet, the oldest first:",
		"- R-1, ACME Bcc: x, 10.00 EUR, invalid, Check j1 (since 2026-12-07)\n  https://p.test/beta/panel/jobs/j1\n",
		"- scan.pdf, Check j2\n  https://p.test/beta/panel/jobs/j2\n", "- and 3 more\n",
		"Your open checks in the panel:\nhttps://p.test/beta/panel/jobs?assignee=me&handled=no", "turn it off on your account page"} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("no %q in\n%s", want, r.Text)
		}
	}
	r = New(Options{}).Reminder("de", "beta", "Beta GmbH", "ann@beta.test", js[:1], 1)
	if r.Subject != "invocheck: 1 offene Prüfung von Beta GmbH" || !strings.Contains(r.Text, "1 Prüfung von Beta GmbH in invocheck ist Ihnen zugewiesen") ||
		!strings.Contains(r.Text, "ungültig, Prüfung j1 (seit 2026-12-07)\n") || strings.Contains(r.Text, "weitere") || strings.Contains(r.Text, "https://") {
		t.Errorf("German mail %+v", r)
	}
}

// The sweep sends each user who wants it one reminder a weekday from
// 06:00 UTC, of its own open checks; none at the weekend, none without
// open checks, none to a disabled user or one who does not want it; a
// failed send is tried again; the notifications of the tenant being off
// do not stop the user's own choice.
func TestReminderSweep(t *testing.T) {
	ctx := context.Background()
	d := openDB(t)
	be, port := fakeSMTP(t)
	now := time.Date(2026, 12, 9, 5, 0, 0, 0, time.UTC) // Wednesday
	d.Now = func() time.Time { return now }
	n := New(Options{DB: d, SMTP: SMTP{Host: "127.0.0.1", Port: port, Security: "plain", Username: "bot", Password: "pw", From: "invocheck@platform.example"},
		PanelURL: "https://invocheck.example/{tenant}/panel/"})
	tn, _ := d.CreateTenant(ctx, "acme", "Acme GmbH")
	d.SetTenantLanguage(ctx, tn.ID, "en")
	d.SetTenantNotify(ctx, tn.ID, store.NotifyOff, nil)
	ann, _ := d.CreateUser(ctx, tn.ID, "ann@acme.example", "h", store.RoleMember)
	bob, _ := d.CreateUser(ctx, tn.ID, "bob@acme.example", "h", store.RoleOwner)
	d.CreateUser(ctx, tn.ID, "cyd@acme.example", "h", store.RoleMember) // does not want it
	dan, _ := d.CreateUser(ctx, tn.ID, "dan@acme.example", "h", store.RoleMember)
	for _, u := range []*store.User{ann, bob, dan} {
		d.SetUserReminder(ctx, tn.ID, u.ID, true)
	}
	for i, who := range []string{"ann", "ann", "cyd", "dan"} {
		id := fmt.Sprintf("%026d", i+1)
		if err := d.CreateJob(ctx, &store.Job{ID: id, TenantID: tn.ID, Mode: store.ModeSync, State: store.StateDone, ExpiresAt: now.Add(240 * time.Hour)}); err != nil {
			t.Fatal(err)
		}
		if _, err := d.AssignJob(ctx, tn.ID, id, who+"@acme.example", "bob@acme.example"); err != nil {
			t.Fatal(err)
		}
	}
	d.SetUserEnabled(ctx, tn.ID, dan.ID, false)
	mails := func() []string {
		var to []string
		for _, m := range be.received() {
			to = append(to, strings.Join(m.to, ","))
		}
		return to
	}

	n.Sweep(ctx)
	if got := mails(); len(got) != 0 {
		t.Fatalf("mails before 06:00: %v", got)
	}
	now = time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)
	be.mu.Lock()
	be.fail = true
	be.mu.Unlock()
	n.Sweep(ctx)
	be.mu.Lock()
	be.fail = false
	be.mu.Unlock()
	n.Sweep(ctx)
	now = now.Add(3 * time.Hour)
	n.Sweep(ctx)
	got := mails()
	if len(got) != 1 || got[0] != "ann@acme.example" {
		t.Fatalf("mails on Wednesday: %v", got)
	}
	if m := be.received()[0].data; !strings.Contains(m, "Subject: invocheck: 2 open checks of Acme GmbH") {
		t.Errorf("mail:\n%s", m)
	}
	// Handled checks are not open; the next day the last one is named.
	d.SetHandled(ctx, tn.ID, fmt.Sprintf("%026d", 1), "ann@acme.example", "")
	now = time.Date(2026, 12, 10, 7, 0, 0, 0, time.UTC)
	n.Sweep(ctx)
	if got := mails(); len(got) != 2 || !strings.Contains(be.received()[1].data, "Subject: invocheck: 1 open check of Acme GmbH") {
		t.Fatalf("mails on Thursday: %v", got)
	}
	// Nothing at the weekend; nothing without open checks.
	now = time.Date(2026, 12, 12, 7, 0, 0, 0, time.UTC)
	n.Sweep(ctx)
	d.SetHandled(ctx, tn.ID, fmt.Sprintf("%026d", 2), "ann@acme.example", "")
	now = time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)
	n.Sweep(ctx)
	if got := mails(); len(got) != 2 {
		t.Fatalf("mails at the weekend or without open checks: %v", got)
	}
	// Turned off: no reminder, though a check is open again.
	d.ClearHandled(ctx, tn.ID, fmt.Sprintf("%026d", 2))
	d.SetUserReminder(ctx, tn.ID, ann.ID, false)
	now = time.Date(2026, 12, 15, 7, 0, 0, 0, time.UTC)
	n.Sweep(ctx)
	if got := mails(); len(got) != 2 {
		t.Fatalf("mails after turning it off: %v", got)
	}
}
