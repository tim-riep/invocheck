package store

import (
	"context"
	"errors"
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

	if on, err := d.UserReminder(ctx, acme.ID, ann.ID); err != nil || on {
		t.Fatalf("default = %v, %v", on, err)
	}
	for _, u := range []*User{ann, off} {
		if err := d.SetUserReminder(ctx, acme.ID, u.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	d.SetUserReminder(ctx, beta.ID, eve.ID, true)
	d.SetUserEnabled(ctx, acme.ID, off.ID, false)
	if err := d.SetUserReminder(ctx, beta.ID, ann.ID, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant's user: %v", err)
	}
	if err := d.SetUserReminder(ctx, Platform, admin.ID, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("administrator: %v", err)
	}
	if _, err := d.UserReminder(ctx, beta.ID, ann.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("other tenant's user read: %v", err)
	}
	us, err := d.ReminderUsers(ctx, acme.ID)
	if err != nil || len(us) != 1 || us[0].ID != ann.ID {
		t.Fatalf("ReminderUsers = %v, %v", us, err)
	}
	if on, _ := d.UserReminder(ctx, acme.ID, ann.ID); !on {
		t.Error("ann's reminder is off")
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
