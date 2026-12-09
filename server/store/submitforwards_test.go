package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSubmitForwards(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	_, hash := NewSubmitToken()
	l, err := d.CreateSubmitLink(ctx, acme.ID, "l1", "Bolt GmbH", hash, "icu_x", now.Add(time.Hour), "owner@acme.test")
	if err != nil || l.ForwardTo != "" {
		t.Fatalf("create: %+v %v", l, err)
	}
	if err := d.SetSubmitLinkForward(ctx, beta.ID, "l1", "ap@acme.test"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other tenant's link: %v", err)
	}
	if err := d.SetSubmitLinkForward(ctx, acme.ID, "l1", "ap@acme.test"); err != nil {
		t.Fatal(err)
	}
	if l, err = d.SubmitLink(ctx, acme.ID, "l1"); err != nil || l.ForwardTo != "ap@acme.test" {
		t.Fatalf("link: %+v %v", l, err)
	}
	if _, err := d.SubmitLink(ctx, beta.ID, "l1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other tenant: %v", err)
	}
	if ls, _ := d.SubmitLinks(ctx, acme.ID); len(ls) != 1 || ls[0].ForwardTo != "ap@acme.test" {
		t.Fatalf("list: %+v", ls)
	}
	job := func(id string) {
		if err := d.CreateJob(ctx, &Job{ID: id, TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(48 * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	job("j1")
	job("j2")
	f, err := d.AddSubmitForward(ctx, acme.ID, "j1", l, l.ForwardTo, "")
	if err != nil || f.State != SubmitForwardPending {
		t.Fatalf("add: %+v %v", f, err)
	}
	if _, err := d.AddSubmitForward(ctx, acme.ID, "j2", l, l.ForwardTo, "forwarded before with check j1"); err != nil {
		t.Fatal(err)
	}
	if f, err := d.SubmitForwardOf(ctx, acme.ID, "j2"); err != nil || f.State != SubmitForwardSkipped || f.Error != "forwarded before with check j1" {
		t.Fatalf("skipped: %+v %v", f, err)
	}
	if _, err := d.SubmitForwardOf(ctx, beta.ID, "j1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other tenant's forward: %v", err)
	}
	due, err := d.DueSubmitForwards(ctx, 10)
	if err != nil || len(due) != 1 || due[0].JobID != "j1" || due[0].LinkName != "Bolt GmbH" || due[0].To != "ap@acme.test" {
		t.Fatalf("due: %+v %v", due, err)
	}
	// One claim wins; the forward is not due while claimed.
	if ok, err := d.ClaimSubmitForward(ctx, acme.ID, "j1", time.Minute); err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	if ok, _ := d.ClaimSubmitForward(ctx, acme.ID, "j1", time.Minute); ok {
		t.Fatal("claimed twice")
	}
	if due, _ := d.DueSubmitForwards(ctx, 10); len(due) != 0 {
		t.Fatalf("due while claimed: %+v", due)
	}
	if err := d.SubmitForwardFailed(ctx, acme.ID, "j1", "  connection\nrefused ", now.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	f, _ = d.SubmitForwardOf(ctx, acme.ID, "j1")
	if f.State != SubmitForwardPending || f.Attempts != 1 || f.Error != "connection refused" || !f.NextAt.Equal(now.Add(5*time.Minute)) {
		t.Fatalf("retry: %+v", f)
	}
	now = now.Add(5 * time.Minute)
	if ok, _ := d.ClaimSubmitForward(ctx, acme.ID, "j1", time.Minute); !ok {
		t.Fatal("not claimed when due")
	}
	if err := d.SubmitForwardSent(ctx, acme.ID, "j1"); err != nil {
		t.Fatal(err)
	}
	f, _ = d.SubmitForwardOf(ctx, acme.ID, "j1")
	if f.State != SubmitForwardSent || f.Attempts != 2 || f.Error != "" || f.SentAt == nil || !f.SentAt.Equal(now) {
		t.Fatalf("sent: %+v", f)
	}
	if ok, _ := d.ClaimSubmitForward(ctx, acme.ID, "j1", 0); ok {
		t.Fatal("a sent forward claimed")
	}
	// Failed for good.
	job("j3")
	d.AddSubmitForward(ctx, acme.ID, "j3", l, l.ForwardTo, "")
	if err := d.SubmitForwardFailed(ctx, acme.ID, "j3", "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	if f, _ := d.SubmitForwardOf(ctx, acme.ID, "j3"); f.State != SubmitForwardFailed || f.Error != "failed" {
		t.Fatalf("failed: %+v", f)
	}
	if fs, err := d.FailedSubmitForwards(ctx, acme.ID, now.Add(-time.Hour), 10); err != nil || len(fs) != 1 || fs[0].JobID != "j3" {
		t.Fatalf("failed: %+v %v", fs, err)
	}
	if fs, _ := d.FailedSubmitForwards(ctx, acme.ID, now.Add(time.Second), 10); len(fs) != 0 {
		t.Fatalf("failed since later: %+v", fs)
	}
	if fs, _ := d.FailedSubmitForwards(ctx, beta.ID, now.Add(-time.Hour), 10); len(fs) != 0 {
		t.Fatalf("another tenant's: %+v", fs)
	}
	// Pending forwards follow the link's new address; with none they are
	// skipped, and a failure recorded after leaves them so (review CA3).
	l2, _ := d.CreateSubmitLink(ctx, acme.ID, "l2", "Nut AG", "h2", "icu_y", now.Add(time.Hour), "owner@acme.test")
	job("j4")
	job("j5")
	d.AddSubmitForward(ctx, acme.ID, "j4", l, l.ForwardTo, "")
	d.AddSubmitForward(ctx, acme.ID, "j5", l2, "old@acme.test", "")
	if err := d.SetSubmitLinkForward(ctx, acme.ID, "l1", "ap2@acme.test"); err != nil {
		t.Fatal(err)
	}
	if f, _ := d.SubmitForwardOf(ctx, acme.ID, "j4"); f.State != SubmitForwardPending || f.To != "ap2@acme.test" {
		t.Fatalf("readdressed: %+v", f)
	}
	if f, _ := d.SubmitForwardOf(ctx, acme.ID, "j1"); f.To != "ap@acme.test" {
		t.Fatalf("a sent forward readdressed: %+v", f)
	}
	if f, _ := d.SubmitForwardOf(ctx, acme.ID, "j5"); f.To != "old@acme.test" {
		t.Fatalf("another link's forward readdressed: %+v", f)
	}
	if err := d.SetSubmitLinkForward(ctx, beta.ID, "l1", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other tenant clears: %v", err)
	}
	if ok, _ := d.ClaimSubmitForward(ctx, acme.ID, "j4", time.Minute); !ok {
		t.Fatal("not claimed")
	}
	if err := d.SetSubmitLinkForward(ctx, acme.ID, "l1", ""); err != nil {
		t.Fatal(err)
	}
	if err := d.SubmitForwardFailed(ctx, acme.ID, "j4", "timeout", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if f, _ := d.SubmitForwardOf(ctx, acme.ID, "j4"); f.State != SubmitForwardSkipped || f.Error != ForwardTurnedOff {
		t.Fatalf("turned off: %+v", f)
	}
	if f, _ := d.SubmitForwardOf(ctx, acme.ID, "j5"); f.State != SubmitForwardPending {
		t.Fatalf("another link's forward: %+v", f)
	}
	if f, _ := d.SubmitForwardOf(ctx, acme.ID, "j3"); f.State != SubmitForwardFailed {
		t.Fatalf("a failed forward: %+v", f)
	}

	// The forward goes with its job.
	if err := d.DeleteJob(ctx, acme.ID, "j3"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SubmitForwardOf(ctx, acme.ID, "j3"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after the job's deletion: %v", err)
	}
}
