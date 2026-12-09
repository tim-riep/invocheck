package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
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
	c, added, err := d.PutSellerContact(ctx, acme.ID, "c1", " Zeta  Supplies ", "ar@zeta.test", false, "ann@acme.test")
	if err != nil || !added || c.ID != "c1" || c.Name != "Zeta Supplies" {
		t.Fatalf("put %+v %v %v", c, added, err)
	}
	if _, _, err := d.PutSellerContact(ctx, acme.ID, "c2", "Alpha AG", "", true, "ann@acme.test"); err != nil {
		t.Fatal(err)
	}
	// The same seller in other letters replaces the contact, keeping its id.
	c, added, err = d.PutSellerContact(ctx, acme.ID, "c3", "zeta supplies", "billing@zeta.test", true, "bob@acme.test")
	if err != nil || added || c.ID != "c1" || c.Email != "billing@zeta.test" || !c.NoAutoMail {
		t.Fatalf("replace %+v %v %v", c, added, err)
	}
	if _, _, err := d.PutSellerContact(ctx, beta.ID, "b1", "Zeta Supplies", "other@zeta.test", false, "x"); err != nil {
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
		if _, _, err := d.PutSellerContact(ctx, acme.ID, "bad", bad, "", false, "x"); !errors.Is(err, ErrBadSellerContact) {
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
		if _, _, err := d.PutSellerContact(ctx, acme.ID, fmt.Sprintf("c%d", i), fmt.Sprintf("Seller %d", i), "", false, "x"); err != nil {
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
			_, ok, err := d.PutSellerContact(ctx, acme.ID, fmt.Sprintf("n%d", i), fmt.Sprintf("New %d", i), "", false, "x")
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
	if _, ok, err := d.PutSellerContact(ctx, acme.ID, "z", "seller 1", "a@b.test", false, "x"); err != nil || ok {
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
	if _, _, err := d.PutSellerContact(ctx, acme.ID, "c1", "Zeta Supplies", "ar@zeta.test", false, "ann@acme.test"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.PutSellerContact(ctx, acme.ID, "c2", "Alpha AG", "a@alpha.test", false, "ann@acme.test"); err != nil {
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
