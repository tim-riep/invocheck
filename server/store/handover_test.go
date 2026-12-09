package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// A user's open checks and sellers are counted and handed over to
// another enabled user, or to nobody; handled checks, other users' and
// other tenants' work stay; a disabled, unknown, other tenant's or the
// same user is refused before anything changes.
func TestHandOverWork(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	ann, _ := d.CreateUser(ctx, acme.ID, "ann@acme.test", "", RoleMember)
	bob, _ := d.CreateUser(ctx, acme.ID, "bob@acme.test", "", RoleOwner)
	cid, _ := d.CreateUser(ctx, acme.ID, "cid@acme.test", "", RoleMember)
	off, _ := d.CreateUser(ctx, acme.ID, "off@acme.test", "", RoleMember)
	d.SetUserEnabled(ctx, acme.ID, off.ID, false)
	eve, _ := d.CreateUser(ctx, beta.ID, "eve@beta.test", "", RoleOwner)
	for i, j := range []*Job{
		{ID: "a1", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
		{ID: "a2", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
		{ID: "a3", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
		{ID: "a4", TenantID: acme.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
		{ID: "b1", TenantID: beta.ID, Mode: ModeSync, State: StateDone, ExpiresAt: now.Add(time.Hour)},
	} {
		d.Now = func() time.Time { return now.Add(time.Duration(i) * time.Second) }
		if err := d.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	d.Now = func() time.Time { return now }
	for id, to := range map[string]string{"a1": "ann@acme.test", "a2": "ann@acme.test", "a3": "ann@acme.test", "a4": "cid@acme.test"} {
		if _, err := d.AssignJob(ctx, acme.ID, id, to, "bob@acme.test"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.AssignJob(ctx, beta.ID, "b1", "eve@beta.test", "eve@beta.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SetHandled(ctx, acme.ID, "a3", "ann@acme.test", ""); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"Zeta AG", "Alpha AG"} {
		if _, _, err := d.PutSellerContact(ctx, acme.ID, "c"+string(rune('1'+i)), SellerContactRow{Name: name, Assignee: "ann@acme.test"}, "bob@acme.test"); err != nil {
			t.Fatal(err)
		}
	}
	w, err := d.UsersWork(ctx, acme.ID)
	if err != nil || len(w) != 2 || w[ann.ID] != (Work{Open: 2, Sellers: 2}) || w[cid.ID] != (Work{Open: 1}) {
		t.Fatalf("UsersWork = %+v, %v", w, err)
	}
	for _, c := range []struct {
		from int64
		to   string
		want error
	}{
		{ann.ID, "off@acme.test", ErrBadAssignee},
		{ann.ID, "ann@acme.test", ErrBadAssignee},
		{ann.ID, "eve@beta.test", ErrBadAssignee},
		{ann.ID, "nobody@acme.test", ErrBadAssignee},
		{ann.ID, "x\x00", ErrBadAssignee},
		{eve.ID, "bob@acme.test", ErrNotFound},
		{12345, "", ErrNotFound},
	} {
		if _, err := d.HandOverWork(ctx, acme.ID, c.from, c.to, "bob@acme.test"); !errors.Is(err, c.want) {
			t.Errorf("%d to %q: %v, want %v", c.from, c.to, err, c.want)
		}
	}
	if w2, _ := d.UsersWork(ctx, acme.ID); w2[ann.ID] != w[ann.ID] {
		t.Fatalf("refused hand-over changed the work: %+v", w2)
	}
	// A disabled user's work is handed over as well.
	d.SetUserEnabled(ctx, acme.ID, ann.ID, false)
	now = now.Add(time.Hour)
	h, err := d.HandOverWork(ctx, acme.ID, ann.ID, " Bob@acme.test", "cid@acme.test")
	if err != nil || h.To == nil || h.To.ID != bob.ID || strings.Join(h.Jobs, ",") != "a1,a2" || h.Sellers != 2 {
		t.Fatalf("HandOverWork = %+v, %v", h, err)
	}
	for id, want := range map[string]string{"a1": "bob@acme.test", "a2": "bob@acme.test", "a3": "ann@acme.test", "a4": "cid@acme.test"} {
		j, err := d.Job(ctx, acme.ID, id)
		if err != nil || j.Assignee == nil || j.Assignee.Email != want {
			t.Fatalf("%s: %+v, %v", id, j.Assignee, err)
		}
		if want == "bob@acme.test" && (j.Assignee.By != "cid@acme.test" || !j.Assignee.At.Equal(now)) {
			t.Errorf("%s: %+v", id, j.Assignee)
		}
	}
	cs, _ := d.SellerContacts(ctx, acme.ID)
	for _, c := range cs {
		if c.AssigneeID != bob.ID || c.UpdatedBy != "cid@acme.test" {
			t.Errorf("contact %s: %d by %s", c.Name, c.AssigneeID, c.UpdatedBy)
		}
	}
	if j, _ := d.Job(ctx, beta.ID, "b1"); j.Assignee == nil || j.Assignee.UserID != eve.ID {
		t.Errorf("beta's check: %+v", j.Assignee)
	}
	// Nothing left: an empty hand-over.
	if h, err := d.HandOverWork(ctx, acme.ID, ann.ID, "bob@acme.test", "cid@acme.test"); err != nil || len(h.Jobs) != 0 || h.Sellers != 0 {
		t.Errorf("again: %+v, %v", h, err)
	}
	// To nobody.
	h, err = d.HandOverWork(ctx, acme.ID, bob.ID, "", "cid@acme.test")
	if err != nil || h.To != nil || len(h.Jobs) != 2 || h.Sellers != 2 {
		t.Fatalf("to nobody: %+v, %v", h, err)
	}
	if j, _ := d.Job(ctx, acme.ID, "a1"); j.Assignee != nil {
		t.Errorf("a1: %+v", j.Assignee)
	}
	if w, _ := d.UsersWork(ctx, acme.ID); len(w) != 1 || w[cid.ID].Open != 1 {
		t.Errorf("work after: %+v", w)
	}
}
