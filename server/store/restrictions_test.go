package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// A restore keeps what the database it replaces shut after the backup:
// a key revoked because it leaked, a user or a tenant disabled, do not
// come back with the backup; one enabled again after the backup, or
// created after it, changes nothing (AF1). Nor does a single sign-on
// link removed after the backup (AK2), and one replaced after it is the
// new one again (AM1).
func TestKeepRestrictions(t *testing.T) {
	ctx := context.Background()
	cur := openLite(t) // backup and restore are SQLite features
	acme, err := cur.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	beta, err := cur.CreateTenant(ctx, "beta", "")
	if err != nil {
		t.Fatal(err)
	}
	leaked, err := cur.CreateAPIKey(ctx, acme.ID, "leaked", "h-leaked", "aaaa", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cur.CreateAPIKey(ctx, acme.ID, "fine", "h-fine", "bbbb", nil); err != nil {
		t.Fatal(err)
	}
	ann, err := cur.CreateUser(ctx, acme.ID, "ann@acme.test", "", "owner")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := cur.CreateUser(ctx, acme.ID, "bob@acme.test", "", "member")
	if err != nil {
		t.Fatal(err)
	}
	carl, err := cur.CreateUser(ctx, acme.ID, "carl@acme.test", "", "member")
	if err != nil {
		t.Fatal(err)
	}
	dave, err := cur.CreateUser(ctx, acme.ID, "dave@acme.test", "", "member")
	if err != nil {
		t.Fatal(err)
	}
	eve, err := cur.CreateUser(ctx, acme.ID, "eve@acme.test", "", "member")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []*User{carl, dave, eve} {
		if err := cur.SetOIDCSubject(ctx, acme.ID, u.ID, "sub-"+u.Email); err != nil {
			t.Fatal(err)
		}
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := cur.Backup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	// After the backup: carl's link removed (his account at the provider
	// passed on), dave's kept.
	if err := cur.ClearOIDCSubject(ctx, acme.ID, carl.ID, ""); err != nil {
		t.Fatal(err)
	}
	// After the backup: eve's link replaced by one to another account.
	if err := cur.ClearOIDCSubject(ctx, acme.ID, eve.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := cur.SetOIDCSubject(ctx, acme.ID, eve.ID, "sub-eve-new"); err != nil {
		t.Fatal(err)
	}
	// After the backup: the leaked key revoked, ann and beta disabled,
	// bob disabled and enabled again, a new key revoked.
	if err := cur.RevokeAPIKey(ctx, acme.ID, leaked.ID); err != nil {
		t.Fatal(err)
	}
	if err := cur.SetUserEnabled(ctx, acme.ID, ann.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := cur.SetUserEnabled(ctx, acme.ID, bob.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := cur.SetUserEnabled(ctx, acme.ID, bob.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := cur.SetTenantEnabled(ctx, beta.ID, false); err != nil {
		t.Fatal(err)
	}
	late, err := cur.CreateAPIKey(ctx, acme.ID, "late", "h-late", "cccc", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := cur.RevokeAPIKey(ctx, acme.ID, late.ID); err != nil {
		t.Fatal(err)
	}

	r, err := ReadRestrictions(ctx, cur.path)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Open(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	s := &Session{ID: "s-ann", TenantID: acme.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *ann}
	if err := restored.CreateSession(ctx, s, "", ""); err != nil {
		t.Fatal(err)
	}
	keys, users, tenants, err := restored.KeepRestrictions(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	if keys != 1 || users != 3 || tenants != 1 {
		t.Errorf("kept %d keys, %d users, %d tenants; want 1, 3, 1", keys, users, tenants)
	}
	if u, err := restored.UserByEmail(ctx, acme.ID, "eve@acme.test"); err != nil || u.OIDCSubject != "sub-eve-new" || !u.Enabled {
		t.Errorf("eve: %+v, %v; want her enabled with the new link, not the old", u, err)
	}
	if u, err := restored.UserByEmail(ctx, acme.ID, "carl@acme.test"); err != nil || u.OIDCSubject != "" || !u.Enabled {
		t.Errorf("carl: %+v, %v; want him enabled without a link", u, err)
	}
	if u, err := restored.UserByEmail(ctx, acme.ID, "dave@acme.test"); err != nil || u.OIDCSubject != "sub-dave@acme.test" {
		t.Errorf("dave: %+v, %v; want his link", u, err)
	}
	if k, err := restored.APIKeyByHash(ctx, acme.ID, "h-leaked"); err != nil || k.RevokedAt == nil {
		t.Errorf("the leaked key: %+v, %v; want it revoked", k, err)
	}
	if k, err := restored.APIKeyByHash(ctx, acme.ID, "h-fine"); err != nil || k.RevokedAt != nil {
		t.Errorf("the other key: %+v, %v; want it open", k, err)
	}
	if u, err := restored.UserByEmail(ctx, acme.ID, "ann@acme.test"); err != nil || u.Enabled {
		t.Errorf("ann: %+v, %v; want her disabled", u, err)
	}
	if u, err := restored.UserByEmail(ctx, acme.ID, "bob@acme.test"); err != nil || !u.Enabled {
		t.Errorf("bob: %+v, %v; want him enabled", u, err)
	}
	if b, err := restored.TenantBySlug(ctx, "beta"); err != nil || b.Enabled {
		t.Errorf("beta: %+v, %v; want it disabled", b, err)
	}
	if a, err := restored.TenantBySlug(ctx, "acme"); err != nil || !a.Enabled {
		t.Errorf("acme: %+v, %v; want it enabled", a, err)
	}
	if _, err := restored.SessionByID(ctx, "s-ann"); err != ErrNotFound {
		t.Errorf("the session of a disabled user: %v", err)
	}
	// A second run changes nothing.
	if keys, users, tenants, err := restored.KeepRestrictions(ctx, r); err != nil || keys+users+tenants != 0 {
		t.Errorf("second run: %d %d %d %v", keys, users, tenants, err)
	}
}

// The tenants deleted after the backup that the restore brings back are
// named by their id and slug (AG2).
func TestTenantsBack(t *testing.T) {
	ctx := context.Background()
	cur := openLite(t)
	gone, err := cur.CreateTenant(ctx, "gone", "")
	if err != nil {
		t.Fatal(err)
	}
	kept, err := cur.CreateTenant(ctx, "kept", "")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := cur.Backup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	if err := cur.DeleteTenant(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	r, err := ReadRestrictions(ctx, cur.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.DeletedTenants) != 1 || r.DeletedTenants[gone.ID] != "gone" {
		t.Errorf("deleted tenants %v", r.DeletedTenants)
	}
	restored, err := Open(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	back, err := restored.TenantsBack(ctx, r.DeletedTenants)
	if err != nil || len(back) != 1 || back[0] != "gone" {
		t.Errorf("back %v %v", back, err)
	}
	// Another slug under the id, or an id the database lacks, is not back.
	back, err = restored.TenantsBack(ctx, map[int64]string{kept.ID: "other", 999: "none"})
	if err != nil || len(back) != 0 {
		t.Errorf("back %v %v", back, err)
	}
}

// A link replaced since the backup is set again only where no other user
// of the tenant has it; else the user is left without a link (AM1).
func TestKeepRestrictionsTakenSubject(t *testing.T) {
	ctx := context.Background()
	db := open(t)
	acme, err := db.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	ann, err := db.CreateUser(ctx, acme.ID, "ann@acme.test", "", "member")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := db.CreateUser(ctx, acme.ID, "bob@acme.test", "", "member")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []*User{ann, bob} {
		if err := db.SetOIDCSubject(ctx, acme.ID, u.ID, "sub-"+u.Email); err != nil {
			t.Fatal(err)
		}
	}
	r := &Restrictions{Unlinked: []UserRef{
		{ID: ann.ID, TenantID: acme.ID, Email: ann.Email, Subject: "sub-bob@acme.test"},
		{ID: bob.ID, TenantID: acme.ID, Email: bob.Email, Subject: "sub-bob@acme.test"},
	}}
	if _, users, _, err := db.KeepRestrictions(ctx, r); err != nil || users != 1 {
		t.Fatalf("kept %d users, %v; want 1", users, err)
	}
	if u, err := db.UserByEmail(ctx, acme.ID, ann.Email); err != nil || u.OIDCSubject != "" {
		t.Errorf("ann: %+v, %v; want no link", u, err)
	}
	if u, err := db.UserByEmail(ctx, acme.ID, bob.Email); err != nil || u.OIDCSubject != "sub-bob@acme.test" {
		t.Errorf("bob: %+v, %v; want his link", u, err)
	}
}

// A link replaced since the backup under another issuer is not set again
// when the backup's tenant signs on at the old issuer: there the subject
// may be another person's account (V3); the user is left without a link
// (AN1). Under the same issuer and client id it is set again.
func TestKeepRestrictionsReplacedIssuer(t *testing.T) {
	ctx := context.Background()
	cur := openLite(t)
	acme, err := cur.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	ann, err := cur.CreateUser(ctx, acme.ID, "ann@acme.test", "", "member")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := cur.CreateUser(ctx, acme.ID, "bob@acme.test", "", "member")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &OIDCConfig{TenantID: acme.ID, Enabled: true, Issuer: "https://old.example", ClientID: "c1", ClientSecret: "s"}
	if err := cur.SetOIDCConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	for _, u := range []*User{ann, bob} {
		if err := cur.SetOIDCSubject(ctx, acme.ID, u.ID, "old-"+u.Email); err != nil {
			t.Fatal(err)
		}
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := cur.Backup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	// After the backup: the tenant moves to another issuer, and ann links
	// her account there.
	cfg.Issuer = "https://new.example"
	if err := cur.SetOIDCConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if err := cur.SetOIDCSubject(ctx, acme.ID, ann.ID, "42"); err != nil {
		t.Fatal(err)
	}
	r, err := ReadRestrictions(ctx, cur.Path())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Open(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if _, _, _, err := b.KeepRestrictions(ctx, r); err != nil {
		t.Fatal(err)
	}
	for _, u := range []*User{ann, bob} {
		got, err := b.UserByEmail(ctx, acme.ID, u.Email)
		if err != nil || got.OIDCSubject != "" {
			t.Errorf("%s: %+v, %v; want no link under the old issuer", u.Email, got, err)
		}
	}
	// The same issuer and client id as the replaced database: the new
	// link is set again.
	if err := b.SetOIDCConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if err := b.SetOIDCSubject(ctx, acme.ID, ann.ID, "41"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := b.KeepRestrictions(ctx, r); err != nil {
		t.Fatal(err)
	}
	if got, err := b.UserByEmail(ctx, acme.ID, ann.Email); err != nil || got.OIDCSubject != "42" {
		t.Errorf("ann: %+v, %v; want the link 42 again", got, err)
	}
}

// A restore keeps the data keys made after the backup: the objects
// sealed with them were lost with the key, and a tenant's first sealed
// object after the backup made one (review AY4).
func TestKeepDataKeys(t *testing.T) {
	ctx := context.Background()
	cur := openLite(t)
	acme, err := cur.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	beta, err := cur.CreateTenant(ctx, "beta", "")
	if err != nil {
		t.Fatal(err)
	}
	old := &DataKey{ID: "0000000000000001", TenantID: acme.ID, MasterID: "m", Wrapped: []byte("old")}
	if err := cur.CreateDataKey(ctx, old); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := cur.Backup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	// After the backup: acme's second key (keys rotate -data-keys),
	// beta's first, and a tenant the backup does not have.
	late := &DataKey{ID: "0000000000000002", TenantID: acme.ID, MasterID: "m", Wrapped: []byte("late")}
	first := &DataKey{ID: "0000000000000003", TenantID: beta.ID, MasterID: "m", Wrapped: []byte("first")}
	gamma, err := cur.CreateTenant(ctx, "gamma", "")
	if err != nil {
		t.Fatal(err)
	}
	other := &DataKey{ID: "0000000000000004", TenantID: gamma.ID, MasterID: "m", Wrapped: []byte("gamma")}
	for _, k := range []*DataKey{late, first, other} {
		if err := cur.CreateDataKey(ctx, k); err != nil {
			t.Fatal(err)
		}
	}
	r, err := ReadRestrictions(ctx, cur.path)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Open(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if n, err := restored.KeepDataKeys(ctx, r); err != nil || n != 2 {
		t.Fatalf("kept %d data keys, %v; want 2", n, err)
	}
	for _, k := range []*DataKey{old, late, first} {
		got, err := restored.DataKey(ctx, k.TenantID, k.ID)
		if err != nil || string(got.Wrapped) != string(k.Wrapped) || got.MasterID != "m" || !got.CreatedAt.Equal(k.CreatedAt) {
			t.Errorf("%s: %+v, %v", k.ID, got, err)
		}
	}
	if _, err := restored.DataKey(ctx, gamma.ID, other.ID); err != ErrNotFound {
		t.Errorf("the key of a tenant the backup lacks: %v", err)
	}
	if k, err := restored.CurrentDataKey(ctx, acme.ID); err != nil || k.ID != late.ID {
		t.Errorf("acme's current key: %+v, %v; want the newer one", k, err)
	}
	// A second run changes nothing.
	if n, err := restored.KeepDataKeys(ctx, r); err != nil || n != 0 {
		t.Errorf("second run: %d, %v", n, err)
	}
}

// A restore keeps the share and submission links deleted after the
// backup deleted: one given to the wrong person or leaked does not work
// again; the others stay (BY1).
func TestKeepLinks(t *testing.T) {
	ctx := context.Background()
	cur := openLite(t)
	acme, err := cur.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	const job = "aaaaaaaaaaaaaaaaaaaaaaaaaa"
	if err := cur.CreateJob(ctx, &Job{ID: job, TenantID: acme.ID, Mode: ModeSync, State: StateDone, HTML: true, ExpiresAt: cur.Now().Add(48 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	exp := cur.Now().Add(24 * time.Hour)
	share := func(id string) string {
		token, hash := NewShareToken()
		if _, err := cur.CreateShare(ctx, acme.ID, job, id, hash, ShareHint(token), exp, "x"); err != nil {
			t.Fatal(err)
		}
		return token
	}
	link := func(id string) string {
		token, hash := NewSubmitToken()
		if _, err := cur.CreateSubmitLink(ctx, acme.ID, id, "Bolt "+id, hash, SubmitHint(token), exp, "x"); err != nil {
			t.Fatal(err)
		}
		return token
	}
	keptShare, goneShare, keptLink, goneLink := share("s1"), share("s2"), link("l1"), link("l2")
	backup := filepath.Join(t.TempDir(), "backup.db")
	if err := cur.Backup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	if err := cur.DeleteShare(ctx, acme.ID, job, "s2"); err != nil {
		t.Fatal(err)
	}
	if _, err := cur.DeleteSubmitLink(ctx, acme.ID, "l2"); err != nil {
		t.Fatal(err)
	}
	share("s3") // after the backup: not in it anyway
	r, err := ReadRestrictions(ctx, cur.path)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Open(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	// Without the tables in the replaced database nothing goes.
	if n, err := restored.KeepLinks(ctx, &Restrictions{}); err != nil || n != 0 {
		t.Fatalf("no tables: %d %v", n, err)
	}
	if _, err := restored.OpenShare(ctx, acme.ID, goneShare); err != nil {
		t.Fatalf("the backup's share: %v", err)
	}
	n, err := restored.KeepLinks(ctx, r)
	if err != nil || n != 2 {
		t.Fatalf("kept links: %d %v", n, err)
	}
	if _, err := restored.OpenShare(ctx, acme.ID, goneShare); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted share: %v", err)
	}
	if _, err := restored.OpenSubmitLink(ctx, acme.ID, goneLink); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted submission link: %v", err)
	}
	if _, err := restored.OpenShare(ctx, acme.ID, keptShare); err != nil {
		t.Errorf("kept share: %v", err)
	}
	if _, err := restored.OpenSubmitLink(ctx, acme.ID, keptLink); err != nil {
		t.Errorf("kept submission link: %v", err)
	}
	if n, err := restored.KeepLinks(ctx, r); err != nil || n != 0 {
		t.Errorf("again: %d %v", n, err)
	}
}
