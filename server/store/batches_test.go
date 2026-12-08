package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A batch with a callback URL gets its delivery when its last file ends,
// once; one without gets none; a delete takes the batch and its jobs.
func TestBatchEndAndDelivery(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	tn, _ := d.CreateTenant(ctx, "acme", "Acme")
	exp := d.Now().Add(time.Hour)
	mk := func(batch, cb string, n int) []string {
		b := &Batch{ID: batch, TenantID: tn.ID, CallbackURL: cb, ExpiresAt: exp, Skipped: []Skipped{{Name: "a.txt", Reason: "x"}}}
		if err := d.CreateBatch(ctx, b); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for i := range n {
			id := batch[:25] + string(rune('a'+i))
			if err := d.CreateJob(ctx, &Job{ID: id, TenantID: tn.ID, Mode: ModePoll, State: StateQueued, ExpiresAt: exp, BatchID: batch, BatchPos: i}); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		return ids
	}
	finish := func(id string) {
		t.Helper()
		if err := d.StartJob(ctx, tn.ID, id); err != nil {
			t.Fatal(err)
		}
		if err := d.FinishJob(ctx, tn.ID, id, "", Summary{Verdict: "valid", Key: "k"}, "", exp); err != nil {
			t.Fatal(err)
		}
	}
	const withCB = "bbbbbbbbbbbbbbbbbbbbbbbbbb"
	ids := mk(withCB, "https://example.com/cb", 2)
	finish(ids[0])
	// The files are not all written yet (files is 0): no end.
	finish(ids[1])
	if _, err := d.BatchDelivery(ctx, tn.ID, withCB); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delivery before the files are set: %v", err)
	}
	if err := d.SetBatchFiles(ctx, tn.ID, withCB, 2); err != nil {
		t.Fatal(err)
	}
	x, err := d.BatchDelivery(ctx, tn.ID, withCB)
	if err != nil || x.BatchID != withCB || x.JobID != "" || x.State != DeliveryPending {
		t.Fatalf("delivery: %+v %v", x, err)
	}
	b, err := d.Batch(ctx, tn.ID, withCB)
	if err != nil || b.EndedAt == nil || b.Files != 2 || len(b.Skipped) != 1 {
		t.Fatalf("batch: %+v %v", b, err)
	}
	due, err := d.DueDeliveries(ctx, 10, 0)
	if err != nil || len(due) != 1 || due[0].BatchID != withCB {
		t.Fatalf("due: %+v %v", due, err)
	}
	js, err := d.BatchJobs(ctx, tn.ID, withCB)
	if err != nil || len(js) != 2 || js[0].ID != ids[0] || js[1].Summary.Key != "k" {
		t.Fatalf("jobs: %+v %v", js, err)
	}

	// Without a callback URL: the batch ends without a delivery; the
	// end comes with its last file once the files are set.
	const noCB = "cccccccccccccccccccccccccc"
	ids = mk(noCB, "", 2)
	if err := d.SetBatchFiles(ctx, tn.ID, noCB, 2); err != nil {
		t.Fatal(err)
	}
	finish(ids[0])
	if b, _ := d.Batch(ctx, tn.ID, noCB); b.EndedAt != nil {
		t.Error("ended with a file running")
	}
	if err := d.FailQueuedJob(ctx, tn.ID, ids[1], "expired", exp); err != nil {
		t.Fatal(err)
	}
	if b, _ := d.Batch(ctx, tn.ID, noCB); b.EndedAt == nil {
		t.Error("not ended")
	}
	if _, err := d.BatchDelivery(ctx, tn.ID, noCB); !errors.Is(err, ErrNotFound) {
		t.Errorf("delivery without a callback URL: %v", err)
	}

	// A batch whose last open file is deleted ends with it.
	const deleted = "dddddddddddddddddddddddddd"
	ids = mk(deleted, "https://example.com/cb", 2)
	if err := d.SetBatchFiles(ctx, tn.ID, deleted, 2); err != nil {
		t.Fatal(err)
	}
	finish(ids[0])
	if err := d.DeleteJob(ctx, tn.ID, ids[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := d.BatchDelivery(ctx, tn.ID, deleted); err != nil {
		t.Errorf("delivery after the last open file was deleted: %v", err)
	}
	if err := d.DeleteJob(ctx, tn.ID, ids[1]); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting a deleted job: %v", err)
	}
	d.DeleteBatch(ctx, tn.ID, deleted)

	bs, err := d.Batches(ctx, tn.ID, "", 10)
	if err != nil || len(bs) != 2 {
		t.Fatalf("batches: %d %v", len(bs), err)
	}
	if err := d.DeleteBatch(ctx, tn.ID, withCB); err != nil {
		t.Fatal(err)
	}
	if js, _ := d.BatchJobs(ctx, tn.ID, withCB); len(js) != 0 {
		t.Errorf("jobs after the delete: %d", len(js))
	}
	if _, err := d.BatchDelivery(ctx, tn.ID, withCB); !errors.Is(err, ErrNotFound) {
		t.Errorf("delivery after the delete: %v", err)
	}
	// The other batch's row goes with the sweep once its jobs are gone.
	d.sql.ExecContext(ctx, `DELETE FROM jobs WHERE batch_id = ?`, noCB)
	if n, err := d.PurgeBatches(ctx, exp.Add(time.Second)); err != nil || n != 1 {
		t.Errorf("purge: %d %v", n, err)
	}
}
