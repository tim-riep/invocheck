package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// A finished check is marked as handled with a note, read back with the
// job, filtered, opened again; queued ones, other tenants' and bad notes
// are refused.
func TestHandled(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	for _, j := range []*Job{
		{ID: "a1", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
		{ID: "a2", TenantID: acme.ID, Mode: ModePoll, State: StateFailed, ExpiresAt: now.Add(time.Hour)},
		{ID: "q", TenantID: acme.ID, Mode: ModePoll, State: StateQueued, ExpiresAt: now.Add(time.Hour)},
		{ID: "b1", TenantID: beta.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
	} {
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	h, err := d.SetHandled(ctx, acme.ID, "a1", "ann@acme.test", "  sent back to the supplier  ")
	if err != nil || h.Note != "sent back to the supplier" || !h.At.Equal(now) || h.By != "ann@acme.test" {
		t.Fatalf("SetHandled = %+v, %v", h, err)
	}
	j, err := d.Job(ctx, acme.ID, "a1")
	if err != nil || j.Handled == nil || *j.Handled != *h {
		t.Fatalf("job %+v, %v", j, err)
	}
	if _, err := d.SetHandled(ctx, acme.ID, "q", "ann@acme.test", ""); !errors.Is(err, ErrNotFinished) {
		t.Errorf("queued: %v", err)
	}
	if _, err := d.SetHandled(ctx, acme.ID, "b1", "ann@acme.test", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant's: %v", err)
	}
	if _, err := d.SetHandled(ctx, acme.ID, "nope\x00", "ann@acme.test", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("bad id: %v", err)
	}
	for _, note := range []string{strings.Repeat("x", MaxHandledNote+1), "a\x00b", "\xff"} {
		if _, err := d.SetHandled(ctx, acme.ID, "a2", "ann@acme.test", note); !errors.Is(err, ErrBadNote) {
			t.Errorf("note %q: %v", note[:1], err)
		}
	}
	list := func(handled string) string {
		t.Helper()
		js, err := d.Jobs(ctx, acme.ID, JobFilter{Handled: handled, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, j := range js {
			ids = append(ids, j.ID)
		}
		return strings.Join(ids, ",")
	}
	if got := list(HandledOnly); got != "a1" {
		t.Errorf("handled: %s", got)
	}
	if got := list(HandledNone); got != "q,a2" && got != "a2,q" {
		t.Errorf("open: %s", got)
	}
	// Marked again: the newer mark.
	now = now.Add(time.Minute)
	if h, err := d.SetHandled(ctx, acme.ID, "a1", "api key erp", ""); err != nil || h.By != "api key erp" {
		t.Fatalf("again: %+v, %v", h, err)
	}
	if j, _ := d.Job(ctx, acme.ID, "a1"); j.Handled.By != "api key erp" || j.Handled.Note != "" || !j.Handled.At.Equal(now) {
		t.Errorf("again: %+v", j.Handled)
	}
	if ok, err := d.ClearHandled(ctx, beta.ID, "a1"); ok || !errors.Is(err, ErrNotFound) {
		t.Errorf("clear other tenant's: %v %v", ok, err)
	}
	if ok, err := d.ClearHandled(ctx, acme.ID, "a1"); !ok || err != nil {
		t.Errorf("clear: %v %v", ok, err)
	}
	if ok, err := d.ClearHandled(ctx, acme.ID, "a1"); ok || err != nil {
		t.Errorf("clear twice: %v %v", ok, err)
	}
	if j, _ := d.Job(ctx, acme.ID, "a1"); j.Handled != nil {
		t.Errorf("cleared: %+v", j.Handled)
	}
	if got := list(HandledOnly); got != "" {
		t.Errorf("handled after clear: %s", got)
	}
}
