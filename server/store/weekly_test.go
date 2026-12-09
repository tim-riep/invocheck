package store

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"
)

func TestWeek(t *testing.T) {
	for _, c := range []struct {
		at         string
		week, from string
	}{
		{"2026-12-09T10:00:00Z", "2026-W50", "2026-12-07"},
		{"2026-12-07T00:00:00Z", "2026-W50", "2026-12-07"},
		{"2026-12-06T23:59:59Z", "2026-W49", "2026-11-30"},
		{"2027-01-01T12:00:00Z", "2026-W53", "2026-12-28"},
		{"2026-01-01T12:00:00+05:00", "2026-W01", "2025-12-29"},
	} {
		at, _ := time.Parse(time.RFC3339, c.at)
		if w, f := Week(at), WeekStart(at).Format(time.DateOnly); w != c.week || f != c.from {
			t.Errorf("%s: %s from %s, want %s from %s", c.at, w, f, c.week, c.from)
		}
	}
}

// The jobs that finish (done or failed, also a queued job failed) are
// counted in their tenant's week by verdict, channel, seller and rule;
// the counts outlive the job, other tenants and weeks are apart, the
// tops are cut, old weeks are purged. A check done at once (a
// synchronous one) is counted when it is created.
func TestWeeklyTally(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) // 2026-W50
	d.Now = func() time.Time { return now }
	tn, _ := d.CreateTenant(ctx, "acme", "Acme")
	other, _ := d.CreateTenant(ctx, "other", "Other")
	n := 0
	exp := now.Add(time.Hour)
	add := func(tenant int64, mode, origin, batch string) string {
		t.Helper()
		n++
		j := &Job{ID: fmt.Sprintf("%026d", n), TenantID: tenant, Mode: mode, State: StateQueued, ExpiresAt: exp, Origin: origin}
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
		if batch != "" {
			if _, err := d.sql.ExecContext(ctx, `UPDATE jobs SET batch_id = ? WHERE id = ?`, batch, j.ID); err != nil {
				t.Fatal(err)
			}
		}
		return j.ID
	}
	finish := func(tenant int64, id string, s Summary, errText string) {
		t.Helper()
		if err := d.StartJob(ctx, tenant, id); err != nil {
			t.Fatal(err)
		}
		if err := d.FinishJob(ctx, tenant, id, "", s, errText, exp); err != nil {
			t.Fatal(err)
		}
	}
	inv := func(verdict, seller string, rules ...string) Summary {
		return Summary{Verdict: verdict, Invoice: Invoice{Seller: seller}, Rules: rules}
	}
	finish(tn.ID, add(tn.ID, ModePoll, "", ""), inv("invalid", "Müller GmbH", "BR-DE-15", "BR-CO-10", "BR-DE-15"), "")
	finish(tn.ID, add(tn.ID, ModePoll, OriginMail, ""), inv("reject", "Müller GmbH", "schema", "BR-DE-15"), "")
	finish(tn.ID, add(tn.ID, ModeCallback, OriginLink, ""), inv("valid", "Müller GmbH"), "")
	finish(tn.ID, add(tn.ID, ModePoll, "", "b1"), inv("valid", "Alpha AG"), "")
	finish(tn.ID, add(tn.ID, ModeCallback, "", ""), inv("invalid", "Beta SA", "BR-1"), "")
	finish(tn.ID, add(tn.ID, ModePoll, "", ""), Summary{}, "the check timed out")
	if err := d.FailQueuedJob(ctx, tn.ID, add(tn.ID, ModePoll, "", ""), "expired", exp); err != nil {
		t.Fatal(err)
	}
	finish(other.ID, add(other.ID, ModePoll, "", ""), inv("invalid", "Müller GmbH", "BR-DE-15"), "")
	// A synchronous check, created done; a queued job is not counted.
	n++
	if err := d.CreateJob(ctx, &Job{ID: fmt.Sprintf("%026d", n), TenantID: tn.ID, Mode: ModeSync, State: StateDone, ExpiresAt: exp,
		Summary: inv("valid", "Alpha AG")}); err != nil {
		t.Fatal(err)
	}
	add(tn.ID, ModePoll, "", "")
	// Deleting a job keeps its count.
	if err := d.DeleteJob(ctx, tn.ID, fmt.Sprintf("%026d", 1)); err != nil {
		t.Fatal(err)
	}
	// A job of the next week is the next week's.
	now = now.AddDate(0, 0, 7)
	finish(tn.ID, add(tn.ID, ModePoll, "", ""), inv("valid", "Next KG"), "")
	now = now.AddDate(0, 0, -7)

	tl, err := d.WeeklyTally(ctx, tn.ID, "2026-W50", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := &Tally{
		Week:        "2026-W50",
		Jobs:        8,
		Verdicts:    []TallyRow{{"valid", 3, 0}, {"failed", 2, 0}, {"invalid", 2, 2}, {"reject", 1, 1}},
		Channels:    []TallyRow{{"poll", 3, 1}, {"batch", 1, 0}, {"callback", 1, 1}, {"link", 1, 0}, {"mail", 1, 1}, {"sync", 1, 0}},
		Sellers:     []TallyRow{{"Müller GmbH", 3, 2}, {"Beta SA", 1, 1}, {"Alpha AG", 2, 0}},
		Rules:       []TallyRow{{"BR-DE-15", 2, 2}, {"BR-1", 1, 1}, {"BR-CO-10", 1, 1}, {"schema", 1, 1}},
		SellerCount: 3,
	}
	if !reflect.DeepEqual(tl, want) {
		t.Fatalf("tally\n got %+v\nwant %+v", tl, want)
	}
	tl, _ = d.WeeklyTally(ctx, tn.ID, "2026-W50", 2)
	if len(tl.Sellers) != 2 || len(tl.Rules) != 2 || tl.SellerCount != 3 || tl.Sellers[1].Name != "Beta SA" || tl.Rules[1].Name != "BR-1" {
		t.Fatalf("top 2: %+v", tl)
	}
	if tl, _ := d.WeeklyTally(ctx, other.ID, "2026-W50", 0); tl.Jobs != 1 || len(tl.Sellers) != 1 {
		t.Fatalf("other tenant: %+v", tl)
	}
	if tl, _ := d.WeeklyTally(ctx, tn.ID, "2026-W51", 0); tl.Jobs != 1 || tl.Sellers[0].Name != "Next KG" {
		t.Fatalf("next week: %+v", tl)
	}
	if n, err := d.PurgeWeeklyBefore(ctx, now.AddDate(0, 0, 7)); err != nil || n == 0 {
		t.Fatalf("purge: %d %v", n, err)
	}
	if tl, _ := d.WeeklyTally(ctx, tn.ID, "2026-W50", 0); tl.Jobs != 0 || len(tl.Rules) != 0 {
		t.Fatalf("purged week: %+v", tl)
	}
	if tl, _ := d.WeeklyTally(ctx, tn.ID, "2026-W51", 0); tl.Jobs != 1 {
		t.Fatalf("kept week: %+v", tl)
	}
}
