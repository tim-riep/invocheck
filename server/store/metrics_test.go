package store

import (
	"context"
	"testing"
	"time"
)

func TestMetricsQueries(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	tn, _ := d.CreateTenant(ctx, "acme", "Acme")
	if b, err := d.QueuedJobs(ctx); err != nil || b.Count != 0 || !b.Oldest.IsZero() {
		t.Fatalf("empty queue: %+v %v", b, err)
	}
	if b, err := d.PendingDeliveries(ctx); err != nil || b.Count != 0 || !b.Oldest.IsZero() {
		t.Fatalf("no deliveries: %+v %v", b, err)
	}
	for i, id := range []string{"aaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbb", "cccccccccccccccccccccccccc"} {
		now = now.Add(time.Minute)
		state := StateQueued
		if i == 2 {
			state = StateRunning
		}
		if err := d.CreateJob(ctx, &Job{ID: id, TenantID: tn.ID, Mode: ModeCallback, State: state, ExpiresAt: now.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	b, err := d.QueuedJobs(ctx)
	if err != nil || b.Count != 2 || !b.Oldest.Equal(time.Date(2026, 11, 4, 10, 1, 0, 0, time.UTC)) {
		t.Fatalf("queue: %+v %v", b, err)
	}
	// A queued callback job failed at its expiry gets a pending delivery.
	now = now.Add(time.Minute)
	if err := d.FailQueuedJob(ctx, tn.ID, "aaaaaaaaaaaaaaaaaaaaaaaaaa", "overdue", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if b, err := d.PendingDeliveries(ctx); err != nil || b.Count != 1 || !b.Oldest.Equal(now) {
		t.Fatalf("deliveries: %+v %v", b, err)
	}
	for i, p := range []string{"s3", "fs", "s3"} {
		a := &Archive{TenantID: tn.ID, JobID: string(rune('x' + i)), Provider: p, KeyPrefix: "k/", Files: []string{"invoice.xml"},
			Objects: 2, Size: int64(10 * (i + 1)), ExpiresAt: now.Add(time.Hour)}
		if err := d.CreateArchive(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	us, err := d.ProviderUsages(ctx)
	if err != nil || len(us) != 2 || us[0] != (ProviderUsage{"fs", 20, 2, 1}) || us[1] != (ProviderUsage{"s3", 40, 4, 2}) {
		t.Fatalf("provider usages: %+v %v", us, err)
	}
}
