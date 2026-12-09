package store

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// The history of a check holds its own steps, the audit events of its
// actions in its tenant (not another tenant's with the same target, not
// other actions), the marks the server set itself, oldest first, without
// administrators' names.
func TestJobHistory(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	d.CreateUser(ctx, acme.ID, "ann@acme.test", "", RoleMember)
	started, finished := now.Add(-time.Minute), now.Add(-time.Minute) // CreateJob of a done check: at its creation
	j := &Job{ID: "a1", TenantID: acme.ID, Mode: ModePoll, State: StateDone, CreatedAt: now.Add(-time.Minute),
		StartedAt: &started, FinishedAt: &finished, ExpiresAt: now.Add(time.Hour), Summary: Summary{Verdict: "invalid"}}
	if err := d.CreateJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	add := func(tenant int64, actor, action, target, detail string, admin bool) {
		t.Helper()
		if err := d.AddAudit(ctx, &AuditEvent{TenantID: tenant, Actor: actor, Action: action, Target: target, Detail: detail, IP: "192.0.2.1", ByAdmin: admin}); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
	}
	add(acme.ID, "ann@acme.test", AuditJobAssign, "a1", "ann@acme.test", false)
	add(acme.ID, "api key erp (id 1)", AuditReportMail, "a1", "to=billing@seller.test", false)
	add(acme.ID, "ann@acme.test", AuditUserChange, "a1", "not a job's", false)
	add(beta.ID, "eve@beta.test", AuditJobHandled, "a1", "beta's", false)
	add(acme.ID, "root@platform.test", AuditJobUnassign, "a1", "ann@acme.test", true)
	add(acme.ID, "ann@acme.test", AuditJobHandled, "a2", "another check", false)
	add(acme.ID, "ann@acme.test", AuditJobHandled, "a1", "sent back", false)
	if _, err := d.AssignJob(ctx, acme.ID, "a1", "ann@acme.test", SellerAssignedPrefix+"ACME Supplies"); err != nil {
		t.Fatal(err)
	}
	j, err := d.Job(ctx, acme.ID, "a1")
	if err != nil {
		t.Fatal(err)
	}
	hs, err := d.JobHistory(ctx, acme.ID, j)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, h := range hs {
		got = append(got, fmt.Sprintf("%d %s %s %s %v", h.At.Unix()-1_800_000_000, h.Kind, h.Actor, h.Detail, h.Admin))
	}
	want := []string{
		"-60 received  poll false",
		"-60 started   false",
		"-60 finished  invalid false",
		"0 job.assign ann@acme.test ann@acme.test false",
		"1 report.mail api key erp (id 1) to=billing@seller.test false",
		"4 job.unassign  ann@acme.test true",
		"6 job.handled ann@acme.test sent back false",
		"7 seller_assigned  ann@acme.test (ACME Supplies) false",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("history\n%q\nwant\n%q", got, want)
	}

	// A check that failed, a synchronous one and one marked by a
	// correction; another tenant reads no audit events of acme.
	for _, c := range []struct {
		job  *Job
		want []string
	}{
		{&Job{ID: "f1", TenantID: acme.ID, Mode: ModeCallback, State: StateFailed, CreatedAt: now, FinishedAt: &now, Error: "too large", BatchID: "b9"},
			[]string{"received callback", "failed too large"}},
		{&Job{ID: "s1", TenantID: acme.ID, Mode: ModeSync, Origin: OriginLink, State: StateDone, CreatedAt: now, StartedAt: &now, FinishedAt: &now, Summary: Summary{Verdict: "valid"}},
			[]string{"received link", "finished valid"}},
		{&Job{ID: "c1", TenantID: acme.ID, Mode: ModePoll, Origin: OriginMail, State: StateDone, CreatedAt: now, Handled: &Handled{At: now, By: CorrectedPrefix + "s1"}},
			[]string{"received mail", "corrected s1"}},
	} {
		hs, err := d.JobHistory(ctx, acme.ID, c.job)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, h := range hs {
			got = append(got, h.Kind+" "+h.Detail)
		}
		if fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s: %q, want %q", c.job.ID, got, c.want)
		}
	}
	if hs, err := d.JobHistory(ctx, beta.ID, &Job{ID: "a1", TenantID: beta.ID, CreatedAt: now.Add(-time.Hour)}); err != nil || len(hs) != 2 || hs[1].Detail != "beta's" {
		t.Errorf("beta: %+v, %v", hs, err)
	}
}
