package store

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

// The invoice facts of a job are kept when it is created done (a sync
// check) or finished, cleaned (control characters, length), searched by
// Jobs (ignoring case, also beyond ASCII, with LIKE's wildcards taken
// literally, and in the file name) and cleared when the job expires.
func TestInvoiceFactsAndSearch(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	tn, _ := d.CreateTenant(ctx, "acme", "Acme")
	other, _ := d.CreateTenant(ctx, "other", "Other")
	sync := &Job{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaa", TenantID: tn.ID, Mode: ModeSync, State: StateDone, InputName: "march.xml",
		ExpiresAt: now.Add(time.Hour), Summary: Summary{Verdict: "valid", Invoice: Invoice{
			Number: " RE-2026_0001 ", Date: "2026-03-01", Type: "380", Currency: "EUR",
			Seller: "Müller\tGmbH", Buyer: "Buyer 100% SAS", Amount: "119.00"}}}
	if err := d.CreateJob(ctx, sync); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("ä", 150) // 300 bytes: cut to 200 within a rune
	poll := &Job{ID: "bbbbbbbbbbbbbbbbbbbbbbbbbb", TenantID: tn.ID, Mode: ModePoll, State: StateQueued, InputName: "Other.XML",
		ExpiresAt: now.Add(time.Hour)}
	if err := d.CreateJob(ctx, poll); err != nil {
		t.Fatal(err)
	}
	if err := d.StartJob(ctx, tn.ID, poll.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.FinishJob(ctx, tn.ID, poll.ID, "", Summary{Verdict: "invalid", Invoice: Invoice{Number: "4711", Seller: long, Buyer: "Acme AG"}},
		"", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	// A job of another tenant with the same number is never found.
	if err := d.CreateJob(ctx, &Job{ID: "cccccccccccccccccccccccccc", TenantID: other.ID, Mode: ModeSync, State: StateDone,
		ExpiresAt: now.Add(time.Hour), Summary: Summary{Invoice: Invoice{Number: "4711"}}}); err != nil {
		t.Fatal(err)
	}

	got, err := d.Job(ctx, tn.ID, sync.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := Invoice{Number: "RE-2026_0001", Date: "2026-03-01", Type: "380", Currency: "EUR", Seller: "Müller GmbH",
		Buyer: "Buyer 100% SAS", Amount: "119.00"}
	if got.Summary.Invoice != want {
		t.Errorf("sync facts %+v, want %+v", got.Summary.Invoice, want)
	}
	got, err = d.Job(ctx, tn.ID, poll.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s := got.Summary.Invoice.Seller; len(s) != 200 || !strings.HasPrefix(long, s) {
		t.Errorf("long seller cut to %d bytes", len(s))
	}

	find := func(q string) []string {
		t.Helper()
		js, err := d.Jobs(ctx, tn.ID, JobFilter{Query: q, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, j := range js {
			ids = append(ids, j.ID[:1])
		}
		slices.Sort(ids)
		return ids
	}
	for q, want := range map[string][]string{
		"re-2026":      {"a"},
		"MÜLLER":       {"a"},
		"4711":         {"b"},
		"acme":         {"b"},
		"100%":         {"a"},
		"100%%":        nil,
		"2026_":        {"a"},
		"_":            {"a"},
		"%":            {"a"},
		"other.xml":    {"b"},
		"MARCH":        {"a"},
		"  4711  ":     {"b"},
		"nothing like": nil,
		"":             {"a", "b"},
	} {
		if got := find(q); !slices.Equal(got, want) {
			t.Errorf("q %q: %v, want %v", q, got, want)
		}
	}
	// The search goes with the other filters.
	if js, err := d.Jobs(ctx, tn.ID, JobFilter{Query: "4711", Verdict: "valid", Limit: 10}); err != nil || len(js) != 0 {
		t.Errorf("4711 and valid: %d %v", len(js), err)
	}

	// Past its expiry but not swept, a job is listed without its facts
	// and not found by them.
	now = now.Add(2 * time.Hour)
	if js, err := d.Jobs(ctx, tn.ID, JobFilter{Limit: 10}); err != nil || len(js) != 2 || !js[0].Summary.Invoice.IsZero() {
		t.Fatalf("past expiry: %v %v", js, err)
	}
	if got := find("4711"); got != nil {
		t.Errorf("past expiry found by its number: %v", got)
	}
	if got := find("other.xml"); !slices.Equal(got, []string{"b"}) {
		t.Errorf("past expiry by its file name: %v", got)
	}
	now = now.Add(-2 * time.Hour)

	// Expired, the facts are gone and the job is not found by them.
	if err := d.MarkExpired(ctx, []string{sync.ID}); err != nil {
		t.Fatal(err)
	}
	got, err = d.Job(ctx, tn.ID, sync.ID)
	if err != nil || !got.Summary.Invoice.IsZero() {
		t.Errorf("expired facts %+v %v", got.Summary.Invoice, err)
	}
	if got := find("müller"); got != nil {
		t.Errorf("expired job found: %v", got)
	}
	now = now.Add(2 * time.Hour)
	if js, err := d.ExpireJobs(ctx, 10); err != nil || len(js) != 2 { // b of acme, c of other
		t.Fatalf("expire: %d %v", len(js), err)
	}
	if got, err := d.Job(ctx, tn.ID, poll.ID); err != nil || !got.Summary.Invoice.IsZero() {
		t.Errorf("swept facts %+v %v", got.Summary.Invoice, err)
	}
}
