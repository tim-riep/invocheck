package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestArchives(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	a1, _ := d.CreateTenant(ctx, "acme", "Acme")
	b1, _ := d.CreateTenant(ctx, "beta", "Beta")
	mk := func(tenant int64, job string, size int64, days int) *Archive {
		a := &Archive{TenantID: tenant, JobID: job, Provider: "default", KeyPrefix: "x/" + job + "/",
			Files: []string{"invoice.xml", "report.json"}, Objects: 2, Size: size, Mode: ModeSync, ExpiresAt: now.Add(time.Duration(days) * 24 * time.Hour)}
		if err := d.CreateArchive(ctx, a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	x := mk(a1.ID, "j1", 100, 10)
	mk(a1.ID, "j2", 50, 30)
	y := mk(b1.ID, "j3", 7, 1)
	if err := d.CreateArchive(ctx, &Archive{TenantID: a1.ID, JobID: "j1", ExpiresAt: now}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate: %v", err)
	}
	// Tenant scoping.
	if _, err := d.Archive(ctx, b1.ID, x.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other tenant's archive: %v", err)
	}
	got, err := d.Archive(ctx, a1.ID, x.ID)
	if err != nil || got.TenantSlug != "acme" || len(got.Files) != 2 || got.Size != 100 {
		t.Fatalf("%+v %v", got, err)
	}
	as, _ := d.Archives(ctx, a1.ID, 10, 0)
	if len(as) != 2 || as[0].JobID != "j2" {
		t.Fatalf("list %+v", as)
	}
	us, _ := d.Usages(ctx)
	if len(us) != 2 || us[0].Bytes != 150 || us[0].Objects != 4 || us[0].Archives != 2 || us[1].Bytes != 7 {
		t.Fatalf("usages %+v", us)
	}
	// Shorter days shorten.
	n, err := d.ShortenArchives(ctx, a1.ID, 5)
	if err != nil || n != 2 {
		t.Fatalf("shorten %d %v", n, err)
	}
	now = now.Add(6 * 24 * time.Hour)
	due, _ := d.DueArchives(ctx, 10)
	if len(due) != 3 || due[0].ID != y.ID {
		t.Fatalf("due %+v", due)
	}
	if err := d.DeleteArchive(ctx, b1.ID, x.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete other tenant's: %v", err)
	}
	if err := d.DeleteArchive(ctx, a1.ID, x.ID); err != nil {
		t.Fatal(err)
	}
	us, _ = d.Usages(ctx)
	if us[0].Bytes != 50 || us[0].Objects != 2 || us[0].Archives != 1 {
		t.Fatalf("usage after delete %+v", us[0])
	}
	if err := d.SetUsage(ctx, a1.ID, 1, 1); err != nil {
		t.Fatal(err)
	}
	us, _ = d.Usages(ctx)
	if us[0].Bytes != 1 || us[0].UpdatedAt == nil {
		t.Fatalf("set usage %+v", us[0])
	}
}

// An archive past its expiry is left out of the list by the query, so a
// page holds limit archives that can be served, also behind a run of
// expired ones the sweep has not deleted yet (their provider failed).
func TestArchivesLeaveOutExpired(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	a1, _ := d.CreateTenant(ctx, "acme", "Acme")
	mk := func(job string, exp time.Time) *Archive {
		a := &Archive{TenantID: a1.ID, JobID: job, Provider: "default", KeyPrefix: "x/" + job + "/",
			Files: []string{"invoice.xml"}, Objects: 1, Size: 1, Mode: ModeSync, ExpiresAt: exp}
		if err := d.CreateArchive(ctx, a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	live := mk("j1", now.Add(time.Hour))
	mk("j2", now.Add(-time.Hour))
	mk("j3", now) // expires now: not served any more
	as, err := d.Archives(ctx, a1.ID, 1, 0)
	if err != nil || len(as) != 1 || as[0].ID != live.ID {
		t.Fatalf("list %+v %v", as, err)
	}
	now = now.Add(time.Hour)
	if as, _ := d.Archives(ctx, a1.ID, 10, 0); len(as) != 0 {
		t.Fatalf("expired listed: %+v", as)
	}
}
