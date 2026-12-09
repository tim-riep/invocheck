package notify

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

// The weekly summary goes, when turned on, once on Monday from 06:00 UTC
// for the week before, to the recipients of the notifications, in the
// tenant's language, apart from the events' mail; not before, not twice,
// not for an empty week, not with the notifications off; a failed send
// is tried again.
func TestDigest(t *testing.T) {
	ctx := context.Background()
	d := openDB(t)
	be, port := fakeSMTP(t)
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) // Wednesday of 2026-W50
	d.Now = func() time.Time { return now }
	n := New(Options{DB: d, SMTP: SMTP{Host: "127.0.0.1", Port: port, Security: "plain", Username: "bot", Password: "pw", From: "invocheck@platform.example"},
		PanelURL: "https://invocheck.example/{tenant}/panel/"})

	tn, _ := d.CreateTenant(ctx, "acme", "Acme GmbH")
	d.SetTenantLanguage(ctx, tn.ID, "en")
	d.CreateUser(ctx, tn.ID, "ann@acme.example", "h", store.RoleOwner)
	idle, _ := d.CreateTenant(ctx, "idle", "Idle")
	d.CreateUser(ctx, idle.ID, "i@idle.example", "h", store.RoleOwner)
	d.SetTenantDigest(ctx, idle.ID, true)

	i := 0
	check := func(verdict, seller string, rules ...string) {
		t.Helper()
		i++
		id := fmt.Sprintf("%026d", i)
		exp := now.Add(time.Hour)
		if err := d.CreateJob(ctx, &store.Job{ID: id, TenantID: tn.ID, Mode: store.ModePoll, State: store.StateQueued, ExpiresAt: exp}); err != nil {
			t.Fatal(err)
		}
		d.StartJob(ctx, tn.ID, id)
		if err := d.FinishJob(ctx, tn.ID, id, "", store.Summary{Verdict: verdict, Invoice: store.Invoice{Seller: seller}, Rules: rules}, "", exp); err != nil {
			t.Fatal(err)
		}
	}
	check("invalid", "Müller GmbH", "BR-DE-15", "BR-CO-10")
	check("invalid", "Müller GmbH", "BR-DE-15")
	check("valid", "Müller GmbH")
	check("valid", "Alpha AG")
	now = now.AddDate(0, 0, -7) // the week before
	check("valid", "Alpha AG")
	now = now.AddDate(0, 0, 7)

	// Off by default.
	now = time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)
	n.Sweep(ctx)
	if got := len(be.received()); got != 0 {
		t.Fatalf("mails while off: %d", got)
	}
	if err := d.SetTenantDigest(ctx, tn.ID, true); err != nil {
		t.Fatal(err)
	}
	// Monday before 06:00: not yet.
	now = time.Date(2026, 12, 14, 5, 59, 0, 0, time.UTC)
	n.Sweep(ctx)
	if got := len(be.received()); got != 0 {
		t.Fatalf("mails before 06:00: %d", got)
	}
	// A failed send is tried again.
	now = time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)
	be.mu.Lock()
	be.fail = true
	be.mu.Unlock()
	n.Sweep(ctx)
	be.mu.Lock()
	be.fail = false
	be.mu.Unlock()
	n.Sweep(ctx)
	ms := be.received()
	if len(ms) != 1 {
		t.Fatalf("mails: %d", len(ms))
	}
	m := ms[0]
	if strings.Join(m.to, ",") != "ann@acme.example" {
		t.Fatalf("to %v", m.to)
	}
	for _, want := range []string{
		"Subject: invocheck: summary of acme, week 2026-W50",
		"Weekly summary of invocheck for Acme GmbH, week 2026-W50 (2026-12-07 to 2026-12-13, UTC).",
		"Checks: 4 (the week before: 1)\n  invalid 2, valid 2\n  by channel: asynchronous API 4\n  invalid or rejected: 2 (50 %)",
		"Sellers with the most invalid or rejected invoices:\n- Müller GmbH: 2 of 3\n(2 sellers in all)",
		"Rules broken most often:\n- BR-DE-15: 2 checks\n- BR-CO-10: 1 checks",
		"Sellers: https://invocheck.example/acme/panel/sellers",
	} {
		if !strings.Contains(m.data, want) {
			t.Errorf("mail lacks %q:\n%s", want, m.data)
		}
	}
	// Once a week; the idle tenant's empty week sends nothing.
	now = now.Add(5 * time.Hour)
	n.Sweep(ctx)
	if got := len(be.received()); got != 1 {
		t.Fatalf("mails after another sweep: %d", got)
	}
	// The next Monday: the week 2026-W51 (empty) sends nothing; in
	// German, the week after with a check.
	now = time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	n.Sweep(ctx)
	if got := len(be.received()); got != 1 {
		t.Fatalf("mails of an empty week: %d", got)
	}
	d.SetTenantLanguage(ctx, tn.ID, "de")
	now = time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	check("reject", "Beta SA", "schema")
	now = time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)
	n.Sweep(ctx)
	ms = be.received()
	if len(ms) != 2 {
		t.Fatalf("mails: %d", len(ms))
	}
	for _, want := range []string{"Subject: invocheck: Wochenbericht von acme, Woche 2026-W52",
		"Prüfungen: 1 (Woche davor: 0)", "abgewiesen 1", "- Beta SA: 1 von 1", "- schema: 1 Prüfungen"} {
		if !strings.Contains(ms[1].data, want) {
			t.Errorf("German mail lacks %q:\n%s", want, ms[1].data)
		}
	}
	// With the notifications off, no summary.
	d.SetTenantNotify(ctx, tn.ID, store.NotifyOff, nil)
	now = time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)
	check("valid", "Beta SA")
	now = time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)
	n.Sweep(ctx)
	if got := len(be.received()); got != 2 {
		t.Fatalf("mails with the notifications off: %d", got)
	}
}
