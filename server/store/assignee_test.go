package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// A check is assigned to an enabled user of its tenant, read back with
// the job, filtered by the user, nobody and anybody, assigned again and
// made nobody's; other tenants' users and checks, disabled and unknown
// users are refused.
func TestAssignJob(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	ann, err := d.CreateUser(ctx, acme.ID, "ann@acme.test", "", RoleMember)
	if err != nil {
		t.Fatal(err)
	}
	bob, _ := d.CreateUser(ctx, acme.ID, "bob@acme.test", "", RoleOwner)
	off, _ := d.CreateUser(ctx, acme.ID, "off@acme.test", "", RoleMember)
	if err := d.SetUserEnabled(ctx, acme.ID, off.ID, false); err != nil {
		t.Fatal(err)
	}
	d.CreateUser(ctx, beta.ID, "eve@beta.test", "", RoleOwner)
	for _, j := range []*Job{
		{ID: "a1", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
		{ID: "a2", TenantID: acme.ID, Mode: ModePoll, State: StateQueued, ExpiresAt: now.Add(time.Hour)},
		{ID: "a3", TenantID: acme.ID, Mode: ModePoll, State: StateFailed, ExpiresAt: now.Add(time.Hour)},
		{ID: "b1", TenantID: beta.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
	} {
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	a, err := d.AssignJob(ctx, acme.ID, "a1", " Ann@Acme.test ", "bob@acme.test")
	if err != nil || a.UserID != ann.ID || a.Email != "ann@acme.test" || a.By != "bob@acme.test" || !a.At.Equal(now) {
		t.Fatalf("AssignJob = %+v, %v", a, err)
	}
	j, err := d.Job(ctx, acme.ID, "a1")
	if err != nil || j.Assignee == nil || *j.Assignee != *a {
		t.Fatalf("job %+v, %v", j.Assignee, err)
	}
	// A queued check can be assigned as well.
	if _, err := d.AssignJob(ctx, acme.ID, "a2", "bob@acme.test", "api key erp (id 1)"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		job, email string
		want       error
	}{
		{"a3", "off@acme.test", ErrBadAssignee},
		{"a3", "eve@beta.test", ErrBadAssignee},
		{"a3", "nobody@acme.test", ErrBadAssignee},
		{"a3", "bad\x00@acme.test", ErrBadAssignee},
		{"b1", "ann@acme.test", ErrNotFound},
		{"nope", "ann@acme.test", ErrNotFound},
		{"nope\x00", "ann@acme.test", ErrNotFound},
	} {
		if _, err := d.AssignJob(ctx, acme.ID, c.job, c.email, "bob@acme.test"); !errors.Is(err, c.want) {
			t.Errorf("%s to %s: %v", c.job, c.email, err)
		}
	}
	if j, _ := d.Job(ctx, acme.ID, "a3"); j.Assignee != nil {
		t.Errorf("a3 assigned: %+v", j.Assignee)
	}
	list := func(assignee string) string {
		t.Helper()
		js, err := d.Jobs(ctx, acme.ID, JobFilter{Assignee: assignee, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, j := range js {
			ids = append(ids, j.ID)
		}
		return strings.Join(ids, ",")
	}
	for assignee, want := range map[string]string{
		"ann@acme.test": "a1", "BOB@acme.test": "a2", AssigneeNone: "a3", "off@acme.test": "", "eve@beta.test": "",
		"nobody@acme.test": "", "x\x00": "",
	} {
		if got := list(assignee); got != want {
			t.Errorf("assignee %q: %s, want %s", assignee, got, want)
		}
	}
	if got := list(AssigneeAny); got != "a1,a2" && got != "a2,a1" {
		t.Errorf("any: %s", got)
	}
	// Another tenant's filter by ann finds nothing of acme's.
	if js, _ := d.Jobs(ctx, beta.ID, JobFilter{Assignee: AssigneeAny, Limit: 10}); len(js) != 0 {
		t.Errorf("beta: %d", len(js))
	}
	// Assigned again: the newer assignee.
	now = now.Add(time.Minute)
	if a, err := d.AssignJob(ctx, acme.ID, "a1", "bob@acme.test", "ann@acme.test"); err != nil || a.UserID != bob.ID {
		t.Fatalf("again: %+v, %v", a, err)
	}
	if j, _ := d.Job(ctx, acme.ID, "a1"); j.Assignee.Email != "bob@acme.test" || j.Assignee.By != "ann@acme.test" || !j.Assignee.At.Equal(now) {
		t.Errorf("again: %+v", j.Assignee)
	}
	// Assigned to the same user again: who and when stay (review CF2).
	was := now
	now = now.Add(time.Hour)
	if a, err := d.AssignJob(ctx, acme.ID, "a1", "Bob@acme.test", "bob@acme.test"); err != nil || a.By != "ann@acme.test" || !a.At.Equal(was) {
		t.Fatalf("same user: %+v, %v", a, err)
	}
	if j, _ := d.Job(ctx, acme.ID, "a1"); j.Assignee.Email != "bob@acme.test" || j.Assignee.By != "ann@acme.test" || !j.Assignee.At.Equal(was) {
		t.Errorf("same user: %+v", j.Assignee)
	}
	if ok, err := d.UnassignJob(ctx, beta.ID, "a1"); ok || !errors.Is(err, ErrNotFound) {
		t.Errorf("unassign other tenant's: %v %v", ok, err)
	}
	if ok, err := d.UnassignJob(ctx, acme.ID, "a1"); !ok || err != nil {
		t.Errorf("unassign: %v %v", ok, err)
	}
	if ok, err := d.UnassignJob(ctx, acme.ID, "a1"); ok || err != nil {
		t.Errorf("unassign twice: %v %v", ok, err)
	}
	if j, _ := d.Job(ctx, acme.ID, "a1"); j.Assignee != nil {
		t.Errorf("unassigned: %+v", j.Assignee)
	}
	if got := list(AssigneeNone); got != "a3,a1" && got != "a1,a3" {
		t.Errorf("none after unassign: %s", got)
	}
	// A row naming another tenant's user (none is written so) does not
	// show that user's address.
	if _, err := d.sql.ExecContext(ctx, `UPDATE jobs SET assignee_id = ? WHERE id = ?`, ann.ID, "b1"); err != nil {
		t.Fatal(err)
	}
	if j, err := d.Job(ctx, beta.ID, "b1"); err != nil || j.Assignee == nil || j.Assignee.Email != "" {
		t.Errorf("beta's job with acme's user: %+v, %v", j.Assignee, err)
	}
}
