package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Each recorded attempt of a delivery is kept in its history, newest
// first, with its number, status, error, duration and the state after it;
// a redelivery counts from 1 again and keeps the attempts before; the
// newest MaxAttemptHistory are kept; another tenant sees none; the history
// goes with the job.
func TestDeliveryAttempts(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	tn, _ := d.CreateTenant(ctx, "acme", "")
	other, _ := d.CreateTenant(ctx, "other", "")
	const id = "cccccccccccccccccccccccccc"
	j := &Job{ID: id, TenantID: tn.ID, Mode: ModeCallback, State: StateQueued, ExpiresAt: now.Add(time.Hour), CallbackURL: "https://example.com/cb"}
	if err := d.CreateJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	if err := d.StartJob(ctx, tn.ID, id); err != nil {
		t.Fatal(err)
	}
	if err := d.FinishJob(ctx, tn.ID, id, "", Summary{Verdict: "valid", Key: "k"}, "", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	x, err := d.Delivery(ctx, tn.ID, id)
	if err != nil {
		t.Fatal(err)
	}
	if h, err := d.DeliveryAttempts(ctx, tn.ID, x.ID); err != nil || len(h) != 0 {
		t.Fatalf("before: %v %v", h, err)
	}
	if err := d.RecordAttempt(ctx, x.ID, 0, Attempt{Error: "connection refused", State: DeliveryPending, NextAt: now.Add(time.Minute), Duration: 15 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	if err := d.RecordAttempt(ctx, x.ID, 1, Attempt{Status: 200, State: DeliveryDelivered, NextAt: now, Duration: 1500 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	// A record that lost the race adds nothing.
	if err := d.RecordAttempt(ctx, x.ID, 1, Attempt{Status: 500, State: DeliveryFailed, NextAt: now}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stale record: %v", err)
	}
	h, err := d.DeliveryAttempts(ctx, tn.ID, x.ID)
	if err != nil || len(h) != 2 {
		t.Fatalf("history: %v %v", h, err)
	}
	if a := h[0]; a.Attempt != 2 || a.Status != 200 || a.Error != "" || a.State != DeliveryDelivered || a.Duration != 1500*time.Millisecond || !a.At.Equal(now) {
		t.Errorf("newest: %+v", a)
	}
	if a := h[1]; a.Attempt != 1 || a.Status != 0 || a.Error != "connection refused" || a.State != DeliveryPending || a.Duration != 15*time.Millisecond {
		t.Errorf("first: %+v", a)
	}
	if h, err := d.DeliveryAttempts(ctx, other.ID, x.ID); err != nil || len(h) != 0 {
		t.Errorf("other tenant: %v %v", h, err)
	}

	// Redelivered: counted from 1 again, the earlier attempts stay.
	if err := d.RedeliverJob(ctx, tn.ID, id); err != nil {
		t.Fatal(err)
	}
	if err := d.RecordAttempt(ctx, x.ID, 0, Attempt{Status: 503, Error: "answered 503 Service Unavailable", State: DeliveryPending, NextAt: now}); err != nil {
		t.Fatal(err)
	}
	h, _ = d.DeliveryAttempts(ctx, tn.ID, x.ID)
	if len(h) != 3 || h[0].Attempt != 1 || h[0].Status != 503 || h[1].Attempt != 2 {
		t.Fatalf("after redelivery: %+v", h)
	}

	// Only the newest MaxAttemptHistory are kept.
	for i := 1; i < MaxAttemptHistory+5; i++ {
		if err := d.RecordAttempt(ctx, x.ID, i, Attempt{Status: 500, Error: "answered 500", State: DeliveryPending, NextAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	h, _ = d.DeliveryAttempts(ctx, tn.ID, x.ID)
	if len(h) != MaxAttemptHistory || h[0].Attempt != MaxAttemptHistory+5 || h[len(h)-1].Attempt != 6 {
		t.Fatalf("bounded: %d attempts, newest %d, oldest %d", len(h), h[0].Attempt, h[len(h)-1].Attempt)
	}
	var n int
	d.sql.QueryRowContext(ctx, `SELECT count(*) FROM callback_attempts`).Scan(&n)
	if n != MaxAttemptHistory {
		t.Errorf("%d rows kept", n)
	}

	// Deleted with the job.
	if err := d.DeleteJob(ctx, tn.ID, id); err != nil {
		t.Fatal(err)
	}
	d.sql.QueryRowContext(ctx, `SELECT count(*) FROM callback_attempts`).Scan(&n)
	if n != 0 {
		t.Errorf("%d rows left after the job was deleted", n)
	}
}
