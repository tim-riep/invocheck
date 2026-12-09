package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// Seller contacts: set by the seller's name compared by SellerKey,
// replaced, listed, found, deleted, bounded and kept per tenant.
func TestSellerContacts(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")

	if k := SellerKey("  ACME   GmbH\t"); k != "acme gmbh" {
		t.Fatalf("key %q", k)
	}
	c, added, err := d.PutSellerContact(ctx, acme.ID, "c1", SellerContactRow{Name: " Zeta  Supplies ", Email: "ar@zeta.test", NoAutoMail: false}, "ann@acme.test")
	if err != nil || !added || c.ID != "c1" || c.Name != "Zeta Supplies" {
		t.Fatalf("put %+v %v %v", c, added, err)
	}
	if _, _, err := d.PutSellerContact(ctx, acme.ID, "c2", SellerContactRow{Name: "Alpha AG", Email: "", NoAutoMail: true}, "ann@acme.test"); err != nil {
		t.Fatal(err)
	}
	// The same seller in other letters replaces the contact, keeping its id.
	c, added, err = d.PutSellerContact(ctx, acme.ID, "c3", SellerContactRow{Name: "zeta supplies", Email: "billing@zeta.test", NoAutoMail: true}, "bob@acme.test")
	if err != nil || added || c.ID != "c1" || c.Email != "billing@zeta.test" || !c.NoAutoMail {
		t.Fatalf("replace %+v %v %v", c, added, err)
	}
	if _, _, err := d.PutSellerContact(ctx, beta.ID, "b1", SellerContactRow{Name: "Zeta Supplies", Email: "other@zeta.test", NoAutoMail: false}, "x"); err != nil {
		t.Fatal(err)
	}
	cs, err := d.SellerContacts(ctx, acme.ID)
	if err != nil || len(cs) != 2 || cs[0].Name != "Alpha AG" || !cs[0].NoAutoMail || cs[1].Name != "zeta supplies" || cs[1].UpdatedBy != "bob@acme.test" {
		t.Fatalf("list %v %v", cs, err)
	}
	got, err := d.SellerContactOf(ctx, acme.ID, "ZETA SUPPLIES")
	if err != nil || got.ID != "c1" || got.Email != "billing@zeta.test" {
		t.Fatalf("of %+v %v", got, err)
	}
	if got, err := d.SellerContactOf(ctx, beta.ID, "zeta supplies"); err != nil || got.Email != "other@zeta.test" {
		t.Fatalf("beta %+v %v", got, err)
	}
	if _, err := d.SellerContactOf(ctx, acme.ID, "Nobody"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing %v", err)
	}
	if _, err := d.SellerContactOf(ctx, acme.ID, "  "); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty %v", err)
	}
	m, err := d.SellerContactsByKey(ctx, acme.ID)
	if err != nil || len(m) != 2 || m["alpha ag"].ID != "c2" {
		t.Fatalf("by key %v %v", m, err)
	}
	if _, err := d.SellerContact(ctx, beta.ID, "c1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other tenant's id %v", err)
	}
	if got := SellerContactAddress(m["alpha ag"], "inv@alpha.test"); got != "inv@alpha.test" {
		t.Fatalf("no address in the contact: %q", got)
	}
	if got := SellerContactAddress(m["zeta supplies"], "inv@zeta.test"); got != "billing@zeta.test" {
		t.Fatalf("the contact's address: %q", got)
	}
	if got := SellerContactAddress(nil, "inv@zeta.test"); got != "inv@zeta.test" {
		t.Fatalf("no contact: %q", got)
	}

	for _, bad := range []string{"", "   ", strings.Repeat("x", MaxSellerName+1), "a\x00b", "\xff"} {
		if _, _, err := d.PutSellerContact(ctx, acme.ID, "bad", SellerContactRow{Name: bad, Email: "", NoAutoMail: false}, "x"); !errors.Is(err, ErrBadSellerContact) {
			t.Fatalf("name %q: %v", bad, err)
		}
	}

	if _, err := d.DeleteSellerContact(ctx, beta.ID, "c1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete of another tenant %v", err)
	}
	if name, err := d.DeleteSellerContact(ctx, acme.ID, "c1"); err != nil || name != "zeta supplies" {
		t.Fatalf("delete %q %v", name, err)
	}
	if _, err := d.SellerContactOf(ctx, acme.ID, "Zeta Supplies"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted %v", err)
	}
}

// The bound of seller contacts holds for contacts added at once.
func TestSellerContactsBound(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	acme, _ := d.CreateTenant(ctx, "acme", "")
	for i := 0; i < MaxSellerContacts-5; i++ {
		if _, _, err := d.PutSellerContact(ctx, acme.ID, fmt.Sprintf("c%d", i), SellerContactRow{Name: fmt.Sprintf("Seller %d", i), Email: "", NoAutoMail: false}, "x"); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	added, refused := 0, 0
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, ok, err := d.PutSellerContact(ctx, acme.ID, fmt.Sprintf("n%d", i), SellerContactRow{Name: fmt.Sprintf("New %d", i), Email: "", NoAutoMail: false}, "x")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case errors.Is(err, ErrTooManySellerContacts):
				refused++
			case err != nil:
				t.Error(err)
			case ok:
				added++
			}
		}()
	}
	wg.Wait()
	if added != 5 || refused != 5 {
		t.Fatalf("added %d, refused %d", added, refused)
	}
	// Replacing one is not bounded.
	if _, ok, err := d.PutSellerContact(ctx, acme.ID, "z", SellerContactRow{Name: "seller 1", Email: "a@b.test", NoAutoMail: false}, "x"); err != nil || ok {
		t.Fatalf("replace at the bound: %v %v", ok, err)
	}
}

// An import sets many contacts at once: added, changed and unchanged
// counted, a later row of a seller wins, a bad row or one beyond the
// bound leaves every contact as it was, and other tenants are untouched.
func TestImportSellerContacts(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	n := 0
	newID := func() string { n++; return fmt.Sprintf("i%d", n) }
	if _, _, err := d.PutSellerContact(ctx, acme.ID, "c1", SellerContactRow{Name: "Zeta Supplies", Email: "ar@zeta.test", NoAutoMail: false}, "ann@acme.test"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.PutSellerContact(ctx, acme.ID, "c2", SellerContactRow{Name: "Alpha AG", Email: "a@alpha.test", NoAutoMail: false}, "ann@acme.test"); err != nil {
		t.Fatal(err)
	}
	res, err := d.ImportSellerContacts(ctx, acme.ID, []SellerContactRow{
		{Name: "zeta  SUPPLIES", Email: "billing@zeta.test", NoAutoMail: true},
		{Name: "Alpha AG", Email: "a@alpha.test"},
		{Name: "New Co", Email: "first@new.test"},
		{Name: "new co", Email: "second@new.test"},
	}, newID, "bob@acme.test")
	if err != nil || res != (SellerContactImport{Added: 1, Changed: 1, Unchanged: 1}) {
		t.Fatalf("import %+v %v", res, err)
	}
	m, _ := d.SellerContactsByKey(ctx, acme.ID)
	if len(m) != 3 || m["zeta supplies"].ID != "c1" || m["zeta supplies"].Email != "billing@zeta.test" || !m["zeta supplies"].NoAutoMail ||
		m["zeta supplies"].UpdatedBy != "bob@acme.test" || m["alpha ag"].UpdatedBy != "ann@acme.test" ||
		m["new co"].Email != "second@new.test" || m["new co"].Name != "new co" || m["new co"].ID != "i1" {
		t.Fatalf("after import %+v", m)
	}
	// A bad row: nothing changes.
	if _, err := d.ImportSellerContacts(ctx, acme.ID, []SellerContactRow{{Name: "Alpha AG", Email: "x@alpha.test"}, {Name: "  "}}, newID, "bob"); !errors.Is(err, ErrBadSellerContact) {
		t.Fatalf("bad row %v", err)
	}
	if c, _ := d.SellerContactOf(ctx, acme.ID, "alpha ag"); c.Email != "a@alpha.test" {
		t.Fatalf("bad row changed %+v", c)
	}
	// Beyond the bound: nothing is added, nothing changed.
	rows := []SellerContactRow{{Name: "Alpha AG", Email: "y@alpha.test"}}
	for i := 0; i < MaxSellerContacts-2; i++ {
		rows = append(rows, SellerContactRow{Name: fmt.Sprintf("Seller %d", i)})
	}
	if _, err := d.ImportSellerContacts(ctx, acme.ID, rows, newID, "bob"); !errors.Is(err, ErrTooManySellerContacts) {
		t.Fatalf("bound %v", err)
	}
	if cs, _ := d.SellerContacts(ctx, acme.ID); len(cs) != 3 {
		t.Fatalf("bound left %d", len(cs))
	}
	if c, _ := d.SellerContactOf(ctx, acme.ID, "alpha ag"); c.Email != "a@alpha.test" {
		t.Fatalf("bound changed %+v", c)
	}
	// Up to the bound it goes.
	res, err = d.ImportSellerContacts(ctx, acme.ID, rows[:MaxSellerContacts-3+1], newID, "bob")
	if err != nil || res.Added != MaxSellerContacts-3 || res.Changed != 1 {
		t.Fatalf("to the bound %+v %v", res, err)
	}
	if cs, _ := d.SellerContacts(ctx, beta.ID); len(cs) != 0 {
		t.Fatalf("beta %v", cs)
	}
	if res, err := d.ImportSellerContacts(ctx, beta.ID, nil, newID, "x"); err != nil || res != (SellerContactImport{}) {
		t.Fatalf("empty %+v %v", res, err)
	}
}

// A seller contact's responsible user: set by address, refused for
// unknown, disabled and other tenants' users, kept when not given and
// when disabled meanwhile; the seller's checks that end invalid or
// rejected are assigned to the user, valid ones, failed ones, other
// sellers', checks assigned already and those of a disabled user not.
func TestSellerAssignee(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	ann, _ := d.CreateUser(ctx, acme.ID, "ann@acme.test", "", RoleMember)
	bob, _ := d.CreateUser(ctx, acme.ID, "bob@acme.test", "", RoleMember)
	off, _ := d.CreateUser(ctx, acme.ID, "off@acme.test", "", RoleMember)
	d.SetUserEnabled(ctx, acme.ID, off.ID, false)
	d.CreateUser(ctx, beta.ID, "eve@beta.test", "", RoleOwner)

	c, _, err := d.PutSellerContact(ctx, acme.ID, "c1", SellerContactRow{Name: "Zeta Supplies", Assignee: " Ann@Acme.test"}, "bob@acme.test")
	if err != nil || c.AssigneeID != ann.ID || c.Assignee != "ann@acme.test" {
		t.Fatalf("put %+v %v", c, err)
	}
	if got, _ := d.SellerContact(ctx, acme.ID, "c1"); got.Assignee != "ann@acme.test" || got.AssigneeID != ann.ID {
		t.Fatalf("read %+v", got)
	}
	if !strings.Contains(SellerContactDetail(c), "assignee=ann@acme.test") {
		t.Errorf("detail %q", SellerContactDetail(c))
	}
	for _, bad := range []string{"off@acme.test", "eve@beta.test", "nobody@acme.test"} {
		var ae *AssigneeError
		_, _, err := d.PutSellerContact(ctx, acme.ID, "x", SellerContactRow{Name: "Zeta Supplies", Assignee: bad}, "x")
		if !errors.Is(err, ErrBadAssignee) || !errors.As(err, &ae) || ae.Email != bad {
			t.Fatalf("%s: %v", bad, err)
		}
	}
	// Not given, the contact keeps its user.
	if c, _, err := d.PutSellerContact(ctx, acme.ID, "x", SellerContactRow{Name: "zeta supplies", Email: "a@zeta.test", KeepAssignee: true}, "x"); err != nil || c.Assignee != "ann@acme.test" {
		t.Fatalf("keep %+v %v", c, err)
	}
	d.PutSellerContact(ctx, acme.ID, "c2", SellerContactRow{Name: "Alpha AG"}, "x")
	d.PutSellerContact(ctx, acme.ID, "c3", SellerContactRow{Name: "Gone GmbH", Assignee: "bob@acme.test"}, "x")
	d.PutSellerContact(ctx, beta.ID, "b1", SellerContactRow{Name: "Zeta Supplies"}, "x")

	valid, invalid := true, false
	finish := func(tenant int64, id, seller, verdict, errText string) *Job {
		t.Helper()
		if err := d.CreateJob(ctx, &Job{ID: id, TenantID: tenant, Mode: ModePoll, State: StateQueued, ExpiresAt: now.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		if err := d.StartJob(ctx, tenant, id); err != nil {
			t.Fatal(err)
		}
		s := Summary{Verdict: verdict, Valid: &invalid, Invoice: Invoice{Seller: seller}}
		if verdict == "valid" {
			s.Valid = &valid
		}
		if err := d.FinishJob(ctx, tenant, id, "", s, errText, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		j, err := d.Job(ctx, tenant, id)
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	assigned := func(j *Job) string {
		if j.Assignee == nil {
			return ""
		}
		return j.Assignee.Email
	}
	j := finish(acme.ID, "j1", "  ZETA supplies ", "invalid", "")
	if j.Assignee == nil || j.Assignee.UserID != ann.ID || j.Assignee.By != SellerAssignedPrefix+"zeta supplies" || !j.Assignee.At.Equal(now) {
		t.Fatalf("invalid: %+v", j.Assignee)
	}
	if j := finish(acme.ID, "j2", "Zeta Supplies", "reject", ""); assigned(j) != "ann@acme.test" {
		t.Fatalf("rejected: %+v", j.Assignee)
	}
	for _, c := range []struct{ id, seller, verdict, err string }{
		{"j3", "Zeta Supplies", "valid", ""},
		{"j4", "Zeta Supplies", "", "the check failed"},
		{"j5", "Alpha AG", "invalid", ""},
		{"j6", "Unknown Ltd", "invalid", ""},
		{"j7", "", "invalid", ""},
	} {
		if j := finish(acme.ID, c.id, c.seller, c.verdict, c.err); j.Assignee != nil {
			t.Errorf("%s assigned %+v", c.id, j.Assignee)
		}
	}
	if j := finish(beta.ID, "b1", "Zeta Supplies", "invalid", ""); j.Assignee != nil {
		t.Errorf("other tenant assigned %+v", j.Assignee)
	}
	// A synchronous check is assigned as it is stored.
	s := Summary{Verdict: "invalid", Valid: &invalid, Invoice: Invoice{Seller: "Zeta Supplies"}}
	if err := d.CreateJob(ctx, &Job{ID: "sync", TenantID: acme.ID, Mode: ModeSync, State: StateDone, Summary: s, ExpiresAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if j, _ := d.Job(ctx, acme.ID, "sync"); assigned(j) != "ann@acme.test" {
		t.Fatalf("sync %+v", j.Assignee)
	}
	// A disabled user gets no more checks, but stays responsible, and an
	// import naming the user again keeps it.
	d.SetUserEnabled(ctx, acme.ID, bob.ID, false)
	if j := finish(acme.ID, "j8", "Gone GmbH", "invalid", ""); j.Assignee != nil {
		t.Errorf("disabled user assigned %+v", j.Assignee)
	}
	n := 0
	newID := func() string { n++; return fmt.Sprintf("i%d", n) }
	res, err := d.ImportSellerContacts(ctx, acme.ID, []SellerContactRow{{Name: "Gone GmbH", Assignee: "bob@acme.test"},
		{Name: "Alpha AG", Assignee: "ann@acme.test"}, {Name: "zeta supplies", Email: "a@zeta.test", KeepAssignee: true},
		{Name: "New Ltd", Assignee: "ann@acme.test"}}, newID, "x")
	if err != nil || res != (SellerContactImport{Added: 1, Changed: 1, Unchanged: 2}) {
		t.Fatalf("import %+v %v", res, err)
	}
	m, _ := d.SellerContactsByKey(ctx, acme.ID)
	if m["gone gmbh"].Assignee != "bob@acme.test" || m["alpha ag"].Assignee != "ann@acme.test" || m["zeta supplies"].Assignee != "ann@acme.test" || m["new ltd"].AssigneeID != ann.ID {
		t.Fatalf("after import %+v %+v %+v %+v", m["gone gmbh"], m["alpha ag"], m["zeta supplies"], m["new ltd"])
	}
	// An unknown user leaves every contact as it was.
	_, err = d.ImportSellerContacts(ctx, acme.ID, []SellerContactRow{{Name: "Alpha AG"}, {Name: "Zeta Supplies", Assignee: "off@acme.test"}}, newID, "x")
	var ae *AssigneeError
	if !errors.As(err, &ae) || ae.Email != "off@acme.test" {
		t.Fatalf("import of a disabled user: %v", err)
	}
	if c, _ := d.SellerContactOf(ctx, acme.ID, "Alpha AG"); c.Assignee != "ann@acme.test" {
		t.Fatalf("rolled back %+v", c)
	}
	// Nobody again.
	if c, _, err := d.PutSellerContact(ctx, acme.ID, "x", SellerContactRow{Name: "Zeta Supplies"}, "x"); err != nil || c.AssigneeID != 0 || c.Assignee != "" {
		t.Fatalf("nobody %+v %v", c, err)
	}
	if j := finish(acme.ID, "j9", "Zeta Supplies", "invalid", ""); j.Assignee != nil {
		t.Errorf("assigned after the contact's user was removed %+v", j.Assignee)
	}
}
