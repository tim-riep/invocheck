package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

// The reminder of a user is off by default, turned on and off for a
// user of a tenant only; ReminderUsers lists the enabled ones who want
// it; OpenAssigned lists the user's own checks of its tenant, not
// handled and not expired, the oldest first, with the count of all.
func TestReminders(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	ann, _ := d.CreateUser(ctx, acme.ID, "ann@acme.test", "", RoleMember)
	bob, _ := d.CreateUser(ctx, acme.ID, "bob@acme.test", "", RoleOwner)
	off, _ := d.CreateUser(ctx, acme.ID, "off@acme.test", "", RoleMember)
	eve, _ := d.CreateUser(ctx, beta.ID, "eve@beta.test", "", RoleOwner)
	admin, _ := d.CreateUser(ctx, Platform, "root@platform.test", "", RoleAdmin)

	if level, err := d.UserReminder(ctx, acme.ID, ann.ID); err != nil || level != ReminderOff {
		t.Fatalf("default = %v, %v", level, err)
	}
	for _, u := range []*User{ann, off} {
		if err := d.SetUserReminder(ctx, acme.ID, u.ID, ReminderMine); err != nil {
			t.Fatal(err)
		}
	}
	d.SetUserReminder(ctx, beta.ID, eve.ID, ReminderMine)
	d.SetUserEnabled(ctx, acme.ID, off.ID, false)
	if err := d.SetUserReminder(ctx, beta.ID, ann.ID, ReminderMine); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant's user: %v", err)
	}
	if err := d.SetUserReminder(ctx, Platform, admin.ID, ReminderMine); !errors.Is(err, ErrNotFound) {
		t.Errorf("administrator: %v", err)
	}
	for _, bad := range []int{-1, 3} {
		if err := d.SetUserReminder(ctx, acme.ID, ann.ID, bad); !errors.Is(err, ErrBadReminder) {
			t.Errorf("level %d: %v", bad, err)
		}
	}
	if _, err := d.UserReminder(ctx, beta.ID, ann.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant's user read: %v", err)
	}
	us, err := d.ReminderUsers(ctx, acme.ID)
	if err != nil || len(us) != 1 || us[0].ID != ann.ID || us[0].Reminder != ReminderMine {
		t.Fatalf("ReminderUsers = %v, %v", us, err)
	}
	if level, _ := d.UserReminder(ctx, acme.ID, ann.ID); level != ReminderMine {
		t.Error("ann's reminder is off")
	}
	d.SetUserReminder(ctx, acme.ID, bob.ID, ReminderUnassigned)
	if us, _ := d.ReminderUsers(ctx, acme.ID); len(us) != 2 || us[1].ID != bob.ID || us[1].Reminder != ReminderUnassigned || us[1].Email != "bob@acme.test" {
		t.Fatalf("ReminderUsers with bob = %v", us)
	}

	for i, j := range []*Job{
		{ID: "a1", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
		{ID: "a2", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
		{ID: "a3", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
		{ID: "a4", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Minute)},
		{ID: "a5", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
		{ID: "a6", TenantID: acme.ID, Mode: ModePoll, State: StateQueued, ExpiresAt: now.Add(time.Hour)},
	} {
		now = time.Unix(1_800_000_000+int64(10-i), 0).UTC() // a6 is the oldest
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	now = time.Unix(1_800_000_000, 0).UTC()
	for _, id := range []string{"a1", "a2", "a3", "a4", "a6"} {
		if _, err := d.AssignJob(ctx, acme.ID, id, "ann@acme.test", "bob@acme.test"); err != nil {
			t.Fatal(err)
		}
	}
	d.AssignJob(ctx, acme.ID, "a5", "bob@acme.test", "bob@acme.test")
	if _, err := d.SetHandled(ctx, acme.ID, "a2", "ann@acme.test", ""); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute) // a4 is past its expiry
	js, total, err := d.OpenAssigned(ctx, acme.ID, ann.ID, 2)
	if err != nil || total != 3 || len(js) != 2 || js[0].ID != "a6" || js[1].ID != "a3" {
		t.Fatalf("OpenAssigned = %v, %d, %v", js, total, err)
	}
	if js, total, _ := d.OpenAssigned(ctx, beta.ID, ann.ID, 10); len(js) != 0 || total != 0 {
		t.Errorf("other tenant: %v, %d", js, total)
	}
	if js, total, _ := d.OpenAssigned(ctx, acme.ID, bob.ID, 10); len(js) != 1 || total != 1 || js[0].ID != "a5" {
		t.Errorf("bob: %v, %d", js, total)
	}
}

// OpenUnassigned lists the tenant's checks that ended invalid or
// rejected, assigned to nobody, not handled and not expired, the oldest
// first, with the count of all; not valid, unfinished, assigned,
// handled, expired or other tenants' checks.
func TestOpenUnassigned(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	d.CreateUser(ctx, acme.ID, "ann@acme.test", "", RoleMember)
	type spec struct {
		id      string
		tenant  int64
		state   string
		verdict string
		expires time.Duration
	}
	for i, s := range []spec{
		{"u1", acme.ID, StateDone, "invalid", time.Hour},
		{"u2", acme.ID, StateDone, "invalid", time.Hour},
		{"u3", acme.ID, StateDone, "invalid", time.Hour}, // assigned
		{"u4", acme.ID, StateDone, "invalid", time.Hour}, // handled
		{"u5", acme.ID, StateDone, "invalid", time.Minute},
		{"u6", acme.ID, StateDone, "valid", time.Hour},
		{"u7", acme.ID, StateDone, "reject", time.Hour},
		{"u8", acme.ID, StateQueued, "", time.Hour},
		{"u9", beta.ID, StateDone, "invalid", time.Hour},
		{"u0", acme.ID, StateDone, "invalid", time.Hour}, // the oldest
	} {
		now = time.Unix(1_800_000_000+int64(20-i), 0).UTC()
		if i == 9 {
			now = time.Unix(1_799_999_000, 0).UTC()
		}
		j := &Job{ID: s.id, TenantID: s.tenant, Mode: ModeSync, State: s.state, ExpiresAt: time.Unix(1_800_000_000, 0).Add(s.expires),
			Summary: Summary{Verdict: s.verdict}}
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	now = time.Unix(1_800_000_000, 0).UTC()
	if _, err := d.AssignJob(ctx, acme.ID, "u3", "ann@acme.test", "ann@acme.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SetHandled(ctx, acme.ID, "u4", "ann@acme.test", ""); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute) // u5 is past its expiry
	js, total, err := d.OpenUnassigned(ctx, acme.ID, 2)
	// A rejected check needs someone as much as an invalid one (review
	// CH1: it was left out).
	if err != nil || total != 4 || len(js) != 2 || js[0].ID != "u0" || js[1].ID != "u7" {
		t.Fatalf("OpenUnassigned = %v, %d, %v", js, total, err)
	}
	// The job list's filter VerdictProblem finds the same checks.
	l, err := d.Jobs(ctx, acme.ID, JobFilter{Verdict: VerdictProblem, Handled: HandledNone, Assignee: AssigneeNone, Limit: 10})
	var ids []string
	for _, j := range l {
		ids = append(ids, j.ID)
	}
	if err != nil || fmt.Sprint(ids) != "[u1 u2 u5 u7 u0]" {
		t.Errorf("VerdictProblem = %v, %v", ids, err)
	}
	if js, total, _ := d.OpenUnassigned(ctx, beta.ID, 0); len(js) != 0 || total != 1 {
		t.Errorf("beta: %v, %d", js, total)
	}
}
