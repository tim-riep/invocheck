package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestShares(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	const job = "aaaaaaaaaaaaaaaaaaaaaaaaaa"
	if err := d.CreateJob(ctx, &Job{ID: job, TenantID: acme.ID, Mode: ModeSync, State: StateDone, HTML: true, ExpiresAt: now.Add(48 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	token, hash := NewShareToken()
	if !strings.HasPrefix(token, ShareTokenPrefix) || len(token) != len(ShareTokenPrefix)+52 || hash != ShareTokenHash(token) {
		t.Fatalf("token %q", token)
	}
	if _, err := d.CreateShare(ctx, beta.ID, job, "s0", hash, ShareHint(token), now.Add(time.Hour), "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other tenant's job: %v", err)
	}
	s, err := d.CreateShare(ctx, acme.ID, job, "s1", hash, ShareHint(token), now.Add(time.Hour), "owner@acme.test")
	if err != nil || s.ExpiresAt != now.Add(time.Hour) {
		t.Fatalf("create: %+v %v", s, err)
	}
	if _, err := d.OpenShare(ctx, beta.ID, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("open below beta: %v", err)
	}
	for _, bad := range []string{"", "x", token + "x", ShareTokenPrefix} {
		if _, err := d.OpenShare(ctx, acme.ID, bad); !errors.Is(err, ErrNotFound) {
			t.Fatalf("open %q: %v", bad, err)
		}
	}
	got, err := d.OpenShare(ctx, acme.ID, token)
	if err != nil || got.ID != "s1" || got.Views != 1 || got.LastView == nil || !got.LastView.Equal(now) {
		t.Fatalf("open: %+v %v", got, err)
	}
	ss, err := d.Shares(ctx, acme.ID, job)
	if err != nil || len(ss) != 1 || ss[0].CreatedBy != "owner@acme.test" || ss[0].Hint != ShareHint(token) {
		t.Fatalf("list: %v %v", ss, err)
	}
	if ss, _ := d.Shares(ctx, beta.ID, job); len(ss) != 0 {
		t.Fatalf("beta's list: %v", ss)
	}
	// At most MaxSharesPerJob live links.
	for i := 1; i < MaxSharesPerJob; i++ {
		_, h := NewShareToken()
		if _, err := d.CreateShare(ctx, acme.ID, job, "m"+string(rune('a'+i)), h, "", now.Add(time.Minute), ""); err != nil {
			t.Fatal(i, err)
		}
	}
	_, h := NewShareToken()
	if _, err := d.CreateShare(ctx, acme.ID, job, "over", h, "", now.Add(time.Hour), ""); !errors.Is(err, ErrTooManyShares) {
		t.Fatalf("over the limit: %v", err)
	}
	// Expired links do not count, open or list, and are swept.
	now = now.Add(2 * time.Minute)
	if _, err := d.CreateShare(ctx, acme.ID, job, "s2", h, "", now.Add(time.Hour), ""); err != nil {
		t.Fatal(err)
	}
	if ss, _ := d.Shares(ctx, acme.ID, job); len(ss) != 2 {
		t.Fatalf("list after expiry: %d", len(ss))
	}
	now = now.Add(time.Hour)
	if _, err := d.OpenShare(ctx, acme.ID, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired open: %v", err)
	}
	if n, err := d.DeleteExpiredShares(ctx, 10); err != nil || n != 2 {
		t.Fatalf("sweep: %d %v", n, err)
	}
	// Revoked, and gone with the job.
	now = now.Add(-2 * time.Hour)
	if _, err := d.CreateShare(ctx, acme.ID, job, "s3", hash, "", now.Add(time.Hour), ""); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteShare(ctx, beta.ID, job, "s3"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("beta revoke: %v", err)
	}
	if err := d.DeleteShare(ctx, acme.ID, job, "s3"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.OpenShare(ctx, acme.ID, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked open: %v", err)
	}
	if _, err := d.CreateShare(ctx, acme.ID, job, "s4", hash, "", now.Add(time.Hour), ""); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteJob(ctx, acme.ID, job); err != nil {
		t.Fatal(err)
	}
	if _, err := d.OpenShare(ctx, acme.ID, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("open after the job: %v", err)
	}
}
