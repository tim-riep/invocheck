package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReportMails(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	job := func(i int) string {
		id := fmt.Sprintf("job%023d", i)
		if err := d.CreateJob(ctx, &Job{ID: id, TenantID: acme.ID, Mode: ModeSync, State: StateDone, HTML: true, ExpiresAt: now.Add(48 * time.Hour)}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	j1 := job(1)
	if _, err := d.AddReportMail(ctx, beta.ID, j1, "m0", "s@x.test", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other tenant's job: %v", err)
	}
	m, err := d.AddReportMail(ctx, acme.ID, j1, "m1", "s@x.test", "owner@acme.test")
	if err != nil || m.SentAt != now || m.To != "s@x.test" {
		t.Fatalf("add: %+v %v", m, err)
	}
	now = now.Add(time.Second)
	if _, err := d.AddReportMail(ctx, acme.ID, j1, "m2", "t@x.test", "member@acme.test"); err != nil {
		t.Fatal(err)
	}
	if err := d.ReportMailFailed(ctx, acme.ID, "m2", "SMTP:\n 550 "+strings.Repeat("x", 400)); err != nil {
		t.Fatal(err)
	}
	if err := d.ReportMailFailed(ctx, beta.ID, "m1", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other tenant's mail: %v", err)
	}
	ms, err := d.ReportMails(ctx, acme.ID, j1)
	if err != nil || len(ms) != 2 || ms[0].ID != "m2" || ms[1].Error != "" || len(ms[0].Error) != maxMailError || !strings.HasPrefix(ms[0].Error, "SMTP: 550 x") {
		t.Fatalf("mails %+v %v", ms, err)
	}
	if ms, _ := d.ReportMails(ctx, beta.ID, j1); len(ms) != 0 {
		t.Fatalf("beta sees %d", len(ms))
	}

	// A job sends MaxReportMailsPerJob, failed ones too.
	for i := 3; i <= MaxReportMailsPerJob; i++ {
		if _, err := d.AddReportMail(ctx, acme.ID, j1, fmt.Sprintf("m%d", i), "s@x.test", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.AddReportMail(ctx, acme.ID, j1, "mx", "s@x.test", ""); !errors.Is(err, ErrTooManyReportMails) {
		t.Fatalf("job over its bound: %v", err)
	}
	// A tenant MaxReportMailsPerDay in 24 hours, over its jobs.
	n := MaxReportMailsPerJob
	for i := 2; n < MaxReportMailsPerDay; i++ {
		j := job(i)
		for k := 0; k < MaxReportMailsPerJob && n < MaxReportMailsPerDay; k++ {
			if _, err := d.AddReportMail(ctx, acme.ID, j, fmt.Sprintf("n%d-%d", i, k), "s@x.test", ""); err != nil {
				t.Fatal(err)
			}
			n++
		}
	}
	j9 := job(99)
	if _, err := d.AddReportMail(ctx, acme.ID, j9, "y", "s@x.test", ""); !errors.Is(err, ErrTooManyReportMails) {
		t.Fatalf("tenant over its bound: %v", err)
	}
	if _, err := d.AddReportMail(ctx, beta.ID, j9, "y", "s@x.test", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("beta: %v", err)
	}
	// Deleting the jobs that sent them does not lift the bound (review
	// BZ1).
	if err := d.DeleteJob(ctx, acme.ID, j1); err != nil {
		t.Fatal(err)
	}
	j10 := job(100)
	if _, err := d.AddReportMail(ctx, acme.ID, j10, "z", "s@x.test", ""); !errors.Is(err, ErrTooManyReportMails) {
		t.Fatalf("tenant over its bound after deleting a job: %v", err)
	}
	// A day later the tenant sends again.
	now = now.Add(24 * time.Hour)
	if _, err := d.AddReportMail(ctx, acme.ID, j9, "y", "s@x.test", ""); err != nil {
		t.Fatalf("a day later: %v", err)
	}
	var sends int
	if err := d.sql.QueryRowContext(ctx, `SELECT count(*) FROM report_mail_sends WHERE tenant_id = ?`, acme.ID).Scan(&sends); err != nil || sends != 1 {
		t.Fatalf("sends kept: %d %v", sends, err)
	}
	// The job's mails go with it.
	if err := d.DeleteJob(ctx, acme.ID, j9); err != nil {
		t.Fatal(err)
	}
	if ms, _ := d.ReportMails(ctx, acme.ID, j9); len(ms) != 0 {
		t.Fatalf("mails of a deleted job: %d", len(ms))
	}
}

// Mails at once keep the job's bound, also on PostgreSQL (review CA1).
func TestReportMailsConcurrent(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	acme, _ := d.CreateTenant(ctx, "acme", "")
	id := fmt.Sprintf("job%023d", 1)
	if err := d.CreateJob(ctx, &Job{ID: id, TenantID: acme.ID, Mode: ModeSync, State: StateDone, HTML: true, ExpiresAt: time.Now().Add(48 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	var sent atomic.Int32
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := range 4 {
				_, err := d.AddReportMail(ctx, acme.ID, id, fmt.Sprintf("m%d-%d", i, k), "s@x.test", "")
				switch {
				case err == nil:
					sent.Add(1)
				case !errors.Is(err, ErrTooManyReportMails):
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
	if n := sent.Load(); n != MaxReportMailsPerJob {
		t.Fatalf("%d mails recorded, want %d", n, MaxReportMailsPerJob)
	}
}

// ReportMailsAfter pages through all of a tenant's mails, oldest first,
// mails of the same second by id, and none of another tenant.
func TestReportMailsAfter(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	for i, tn := range []*Tenant{acme, beta} {
		id := fmt.Sprintf("job%023d", i)
		if err := d.CreateJob(ctx, &Job{ID: id, TenantID: tn.ID, Mode: ModeSync, State: StateDone, HTML: true, ExpiresAt: now.Add(48 * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	want := 0
	for i := range 7 {
		if i%3 == 0 {
			now = now.Add(time.Second)
		}
		if _, err := d.AddReportMail(ctx, acme.ID, fmt.Sprintf("job%023d", 0), fmt.Sprintf("m%02d", 10-i), "s@x.test", ""); err != nil {
			t.Fatal(err)
		}
		want++
	}
	if _, err := d.AddReportMail(ctx, beta.ID, fmt.Sprintf("job%023d", 1), "b1", "s@x.test", ""); err != nil {
		t.Fatal(err)
	}
	var got []*ReportMail
	var after *ReportMail
	for {
		ms, err := d.ReportMailsAfter(ctx, acme.ID, after, 2)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, ms...)
		if len(ms) < 2 {
			break
		}
		after = ms[len(ms)-1]
	}
	if len(got) != want {
		t.Fatalf("%d mails, want %d", len(got), want)
	}
	for i := 1; i < len(got); i++ {
		a, b := got[i-1], got[i]
		if a.TenantID != acme.ID || b.SentAt.Before(a.SentAt) || (b.SentAt.Equal(a.SentAt) && b.ID <= a.ID) {
			t.Fatalf("order at %d: %+v %+v", i, a, b)
		}
	}
}
