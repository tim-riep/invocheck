package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// An ended delivery of a job starts anew, with a full schedule, while the
// job is in the buffer; a pending one, one of an expired job and a job
// without a delivery are refused; the list shows the tenant's own.
func TestRedeliverJob(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	tn, _ := d.CreateTenant(ctx, "acme", "Acme")
	other, _ := d.CreateTenant(ctx, "other", "Other")
	exp := d.Now().Add(time.Hour)
	mk := func(tenantID int64, id, mode string, exp time.Time) {
		t.Helper()
		j := &Job{ID: id, TenantID: tenantID, Mode: mode, State: StateQueued, ExpiresAt: exp, InputName: id + ".xml"}
		if mode == ModeCallback {
			j.CallbackURL = "https://example.com/cb"
		}
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
		if err := d.StartJob(ctx, tenantID, id); err != nil {
			t.Fatal(err)
		}
		if err := d.FinishJob(ctx, tenantID, id, "", Summary{Verdict: "valid", Key: "k"}, "", exp); err != nil {
			t.Fatal(err)
		}
	}
	const cb, poll, old, foreign = "cccccccccccccccccccccccccc", "pppppppppppppppppppppppppp", "oooooooooooooooooooooooooo", "ffffffffffffffffffffffffff"
	mk(tn.ID, cb, ModeCallback, exp)
	mk(tn.ID, poll, ModePoll, exp)
	mk(other.ID, foreign, ModeCallback, exp)

	// Pending: refused.
	if err := d.RedeliverJob(ctx, tn.ID, cb); !errors.Is(err, ErrDeliveryPending) {
		t.Fatalf("pending: %v", err)
	}
	x, _ := d.Delivery(ctx, tn.ID, cb)
	for i := range 3 {
		state := DeliveryPending
		if i == 2 {
			state = DeliveryFailed
		}
		if err := d.RecordAttempt(ctx, x.ID, i, Attempt{Status: 500, Error: "answered 500", State: state, NextAt: d.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := d.FailedDeliveries(ctx, tn.ID); err != nil || n != 1 {
		t.Fatalf("failed: %d %v", n, err)
	}
	if err := d.RedeliverJob(ctx, tn.ID, cb); err != nil {
		t.Fatal(err)
	}
	x, _ = d.Delivery(ctx, tn.ID, cb)
	if x.State != DeliveryPending || x.Attempts != 0 || x.DoneAt != nil || x.LastStatus != 500 || x.NextAt.After(d.Now()) {
		t.Fatalf("after redeliver: %+v", x)
	}
	due, err := d.DueDeliveries(ctx, 10, 0)
	found := false
	for _, y := range due {
		found = found || y.JobID == cb
	}
	if err != nil || !found {
		t.Fatalf("due: %v %v", due, err)
	}
	// Delivered: may be sent again too.
	if err := d.RecordAttempt(ctx, x.ID, 0, Attempt{Status: 200, State: DeliveryDelivered}); err != nil {
		t.Fatal(err)
	}
	if err := d.RedeliverJob(ctx, tn.ID, cb); err != nil {
		t.Fatalf("delivered: %v", err)
	}

	// Another tenant's job, a job without a delivery, an unknown one.
	for _, id := range []string{foreign, poll, "nnnnnnnnnnnnnnnnnnnnnnnnnn"} {
		if err := d.RedeliverJob(ctx, tn.ID, id); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s: %v", id, err)
		}
	}

	// Past its expiry: gone.
	mk(tn.ID, old, ModeCallback, d.Now().Add(-time.Minute))
	y, _ := d.Delivery(ctx, tn.ID, old)
	if err := d.RecordAttempt(ctx, y.ID, 0, Attempt{Status: 200, State: DeliveryDelivered}); err != nil {
		t.Fatal(err)
	}
	if err := d.RedeliverJob(ctx, tn.ID, old); !errors.Is(err, ErrDeliveryGone) {
		t.Fatalf("expired: %v", err)
	}

	// The list: the tenant's own, newest first, by state, paged.
	all, err := d.Deliveries(ctx, tn.ID, "", 0, 10)
	if err != nil || len(all) != 2 || all[0].JobID != old || all[1].JobID != cb || all[1].InputName != cb+".xml" {
		t.Fatalf("list: %+v %v", all, err)
	}
	// The expired job's delivery is marked gone, the other is not (BU1).
	if !all[0].Gone || all[1].Gone {
		t.Fatalf("gone: %v %v", all[0].Gone, all[1].Gone)
	}
	if ds, err := d.Deliveries(ctx, tn.ID, DeliveryPending, 0, 10); err != nil || len(ds) != 1 || ds[0].JobID != cb {
		t.Fatalf("pending list: %+v %v", ds, err)
	}
	if ds, err := d.Deliveries(ctx, tn.ID, "", all[0].ID, 10); err != nil || len(ds) != 1 || ds[0].JobID != cb {
		t.Fatalf("next page: %+v %v", ds, err)
	}
	// A failed delivery of an expired job is not counted for the
	// overview: it cannot be delivered again (BU1).
	const oldFailed = "qqqqqqqqqqqqqqqqqqqqqqqqqq"
	mk(tn.ID, oldFailed, ModeCallback, d.Now().Add(-time.Minute))
	z, _ := d.Delivery(ctx, tn.ID, oldFailed)
	if err := d.RecordAttempt(ctx, z.ID, 0, Attempt{Status: 500, State: DeliveryFailed}); err != nil {
		t.Fatal(err)
	}
	if n, err := d.FailedDeliveries(ctx, tn.ID); err != nil || n != 0 {
		t.Fatalf("failed with an expired one: %d %v", n, err)
	}
}

// A batch's delivery starts anew while the batch is not past its expiry.
func TestRedeliverBatch(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	tn, _ := d.CreateTenant(ctx, "acme", "Acme")
	exp := d.Now().Add(time.Hour)
	const id = "bbbbbbbbbbbbbbbbbbbbbbbbbb"
	if err := d.CreateBatch(ctx, &Batch{ID: id, TenantID: tn.ID, CallbackURL: "https://example.com/cb", ExpiresAt: exp}); err != nil {
		t.Fatal(err)
	}
	if err := d.CreateJob(ctx, &Job{ID: id[:25] + "a", TenantID: tn.ID, Mode: ModePoll, State: StateQueued, ExpiresAt: exp, BatchID: id}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetBatchFiles(ctx, tn.ID, id, 1); err != nil {
		t.Fatal(err)
	}
	if err := d.RedeliverBatch(ctx, tn.ID, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("before its end: %v", err)
	}
	if err := d.StartJob(ctx, tn.ID, id[:25]+"a"); err != nil {
		t.Fatal(err)
	}
	if err := d.FinishJob(ctx, tn.ID, id[:25]+"a", "", Summary{Verdict: "valid", Key: "k"}, "", exp); err != nil {
		t.Fatal(err)
	}
	if err := d.RedeliverBatch(ctx, tn.ID, id); !errors.Is(err, ErrDeliveryPending) {
		t.Fatalf("pending: %v", err)
	}
	x, _ := d.BatchDelivery(ctx, tn.ID, id)
	if err := d.RecordAttempt(ctx, x.ID, 0, Attempt{Error: "no answer in time", State: DeliveryFailed}); err != nil {
		t.Fatal(err)
	}
	if err := d.RedeliverBatch(ctx, tn.ID, id); err != nil {
		t.Fatal(err)
	}
	if x, _ = d.BatchDelivery(ctx, tn.ID, id); x.State != DeliveryPending || x.Attempts != 0 {
		t.Fatalf("after: %+v", x)
	}
	if ds, err := d.Deliveries(ctx, tn.ID, "", 0, 10); err != nil || len(ds) != 1 || ds[0].BatchID != id || ds[0].InputName != "" || ds[0].Gone {
		t.Fatalf("list: %+v %v", ds, err)
	}
}
