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

// A valid check of an invoice marks the open invalid and rejected checks
// of the same invoice before it as handled by it; a check a user marked,
// a later one, another invoice's, another tenant's and a failed one stay
// as they are, and an invalid check marks nothing.
func TestHandledByCorrection(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	valid, invalid := true, false
	check := func(tenant int64, id, key, verdict string) {
		t.Helper()
		if err := d.CreateJob(ctx, &Job{ID: id, TenantID: tenant, Mode: ModePoll, State: StateQueued, ExpiresAt: now.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		if err := d.StartJob(ctx, tenant, id); err != nil {
			t.Fatal(err)
		}
		s := Summary{Verdict: verdict, Valid: &invalid, Key: key}
		if verdict == "valid" {
			s.Valid = &valid
		}
		if err := d.FinishJob(ctx, tenant, id, "", s, "", now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
	}
	check(acme.ID, "inv1", "k", "invalid")
	check(acme.ID, "rej", "k", "reject")
	check(acme.ID, "user", "k", "invalid")
	check(acme.ID, "other", "k2", "invalid")
	check(beta.ID, "beta", "k", "invalid")
	check(acme.ID, "inv2", "k", "invalid")
	if _, err := d.SetHandled(ctx, acme.ID, "user", "ann@acme.test", "called the supplier"); err != nil {
		t.Fatal(err)
	}
	if err := d.CreateJob(ctx, &Job{ID: "failed", TenantID: acme.ID, Mode: ModePoll, State: StateFailed, ExpiresAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"inv1", "rej", "inv2"} {
		if j, _ := d.Job(ctx, acme.ID, id); j.Handled != nil {
			t.Fatalf("%s marked by an invalid check: %+v", id, j.Handled)
		}
	}
	at := now
	check(acme.ID, "fix", "k", "valid")
	check(acme.ID, "later", "k", "invalid")
	for _, id := range []string{"inv1", "rej", "inv2"} {
		j, _ := d.Job(ctx, acme.ID, id)
		if j.Handled == nil || j.Handled.By != "check fix" || j.Handled.CorrectedBy() != "fix" || !j.Handled.At.Equal(at) || j.Handled.Note != "" {
			t.Errorf("%s: %+v", id, j.Handled)
		}
	}
	if j, _ := d.Job(ctx, acme.ID, "user"); j.Handled == nil || j.Handled.By != "ann@acme.test" || j.Handled.CorrectedBy() != "" {
		t.Errorf("user's mark: %+v", j.Handled)
	}
	for _, c := range []struct {
		tenant int64
		id     string
	}{{acme.ID, "other"}, {acme.ID, "later"}, {acme.ID, "fix"}, {acme.ID, "failed"}, {beta.ID, "beta"}} {
		if j, _ := d.Job(ctx, c.tenant, c.id); j.Handled != nil {
			t.Errorf("%s marked: %+v", c.id, j.Handled)
		}
	}
	// Synchronous checks are created done.
	for _, j := range []*Job{
		{ID: "sync1", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour), Summary: Summary{Verdict: "invalid", Valid: &invalid, Key: "k3"}},
		{ID: "sync2", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour), Summary: Summary{Verdict: "valid", Valid: &valid, Key: "k3"}, CreatedAt: now.Add(time.Second)},
	} {
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	if j, _ := d.Job(ctx, acme.ID, "sync1"); j.Handled.CorrectedBy() != "sync2" {
		t.Errorf("sync: %+v", j.Handled)
	}
	// Turned off by the tenant: the invalid check stays open.
	if err := d.SetTenantAutoHandle(ctx, acme.ID, false); err != nil {
		t.Fatal(err)
	}
	if tn, _ := d.Tenant(ctx, acme.ID); !tn.Settings.NoAutoHandle {
		t.Fatalf("settings %+v", tn.Settings)
	}
	check(acme.ID, "off1", "k4", "invalid")
	check(acme.ID, "off2", "k4", "valid")
	if j, _ := d.Job(ctx, acme.ID, "off1"); j.Handled != nil {
		t.Errorf("turned off: %+v", j.Handled)
	}
	if err := d.SetTenantAutoHandle(ctx, acme.ID, true); err != nil {
		t.Fatal(err)
	}
	if tn, _ := d.Tenant(ctx, acme.ID); tn.Settings.NoAutoHandle {
		t.Fatalf("settings on again %+v", tn.Settings)
	}
	check(acme.ID, "off3", "k4", "valid")
	if j, _ := d.Job(ctx, acme.ID, "off1"); j.Handled.CorrectedBy() != "off3" {
		t.Errorf("on again: %+v", j.Handled)
	}
}
