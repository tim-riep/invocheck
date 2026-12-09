package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// The checks due an automatic report mail: done, invalid, direct, in
// the buffer, made since the setting, not handled; claimed once.
func TestAutoMail(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")

	if err := d.SetTenantAutoMail(ctx, acme.ID, &AutoMail{Since: now.Unix(), SubmitLink: true, ReplyTo: "ap@acme.test"}); err != nil {
		t.Fatal(err)
	}
	tn, _ := d.Tenant(ctx, acme.ID)
	if a := tn.Settings.AutoMail; a == nil || a.Since != now.Unix() || !a.SubmitLink || a.ReplyTo != "ap@acme.test" {
		t.Fatalf("setting %+v", a)
	}

	job := func(tenant int64, id, state, verdict, origin string, created time.Time, expires time.Duration) {
		t.Helper()
		d.Now = func() time.Time { return created }
		j := &Job{ID: id, TenantID: tenant, Mode: ModeSync, State: state, Origin: origin, ExpiresAt: created.Add(expires)}
		j.Summary.Verdict = verdict
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
		d.Now = func() time.Time { return now }
	}
	later := now.Add(time.Minute)
	job(acme.ID, "old", StateDone, "invalid", "", now.Add(-time.Minute), time.Hour)
	job(acme.ID, "a1", StateDone, "invalid", "", later, time.Hour)
	job(acme.ID, "a2", StateDone, "invalid", "", later.Add(time.Second), time.Hour)
	job(acme.ID, "valid", StateDone, "valid", "", later, time.Hour)
	job(acme.ID, "mail", StateDone, "invalid", OriginMail, later, time.Hour)
	job(acme.ID, "link", StateDone, "invalid", OriginLink, later, time.Hour)
	job(acme.ID, "gone", StateDone, "invalid", "", later, time.Second)
	job(beta.ID, "b1", StateDone, "invalid", "", later, time.Hour)
	now = later.Add(time.Minute)

	ids := func() []string {
		js, err := d.AutoMailDue(ctx, acme.ID, later, 10)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, j := range js {
			out = append(out, j.ID)
		}
		return out
	}
	if got := ids(); len(got) != 2 || got[0] != "a1" || got[1] != "a2" {
		t.Fatalf("due %v", got)
	}
	if ok, err := d.ClaimAutoMail(ctx, acme.ID, "a1"); !ok || err != nil {
		t.Fatalf("claim %v %v", ok, err)
	}
	if ok, _ := d.ClaimAutoMail(ctx, acme.ID, "a1"); ok {
		t.Fatal("claimed twice")
	}
	if ok, _ := d.ClaimAutoMail(ctx, beta.ID, "a2"); ok {
		t.Fatal("another tenant's check claimed")
	}
	if got := ids(); len(got) != 1 || got[0] != "a2" {
		t.Fatalf("due after the claim %v", got)
	}
	if err := d.SetAutoMail(ctx, acme.ID, "a1", AutoMailSent); err != nil {
		t.Fatal(err)
	}
	if s, err := d.AutoMailOf(ctx, acme.ID, "a1"); s != AutoMailSent || err != nil {
		t.Fatalf("outcome %q %v", s, err)
	}
	if _, err := d.AutoMailOf(ctx, beta.ID, "a1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another tenant's outcome: %v", err)
	}
	// Handed back for another attempt.
	if err := d.SetAutoMail(ctx, acme.ID, "a1", ""); err != nil {
		t.Fatal(err)
	}
	if got := ids(); len(got) != 2 {
		t.Fatalf("due after handing back %v", got)
	}
	// A check marked as handled is not mailed (review CD1); opened
	// again, it is due again.
	if _, err := d.SetHandled(ctx, acme.ID, "a2", "member@acme.test", "called them"); err != nil {
		t.Fatal(err)
	}
	if got := ids(); len(got) != 1 || got[0] != "a1" {
		t.Fatalf("due with a2 handled %v", got)
	}
	if ok, _ := d.ClaimAutoMail(ctx, acme.ID, "a2"); ok {
		t.Fatal("a handled check claimed")
	}
	if _, err := d.ClearHandled(ctx, acme.ID, "a2"); err != nil {
		t.Fatal(err)
	}
	if got := ids(); len(got) != 2 {
		t.Fatalf("due after opening a2 again %v", got)
	}
	if _, err := d.AddReportMail(ctx, acme.ID, "a1", "m1", "s@x.test", AutoMailActor); err != nil {
		t.Fatal(err)
	}
	if err := d.ReportMailFailed(ctx, acme.ID, "m1", "550 no"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.AddReportMail(ctx, acme.ID, "a1", "m2", "s@x.test", "member@acme.test"); err != nil {
		t.Fatal(err)
	}
	if err := d.ReportMailFailed(ctx, acme.ID, "m2", "550 no"); err != nil {
		t.Fatal(err)
	}
	if n, err := d.AutoMailAttempts(ctx, acme.ID, "a1"); n != 1 || err != nil {
		t.Fatalf("attempts %d %v", n, err)
	}

	if err := d.SetTenantAutoMail(ctx, acme.ID, nil); err != nil {
		t.Fatal(err)
	}
	if tn, _ := d.Tenant(ctx, acme.ID); tn.Settings.AutoMail != nil {
		t.Fatalf("still on: %+v", tn.Settings.AutoMail)
	}
}
