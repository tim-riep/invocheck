package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// open opens a fresh database for a test: SQLite in a temporary
// directory, or, with INVOCHECK_TEST_PG set (a PostgreSQL DSN), a schema
// of its own on that server, dropped at the end.
func open(t *testing.T) *DB {
	t.Helper()
	if os.Getenv("INVOCHECK_TEST_PG") != "" {
		return openPG(t)
	}
	return openLite(t)
}

// openLite opens a fresh SQLite database, for the tests of SQLite-only
// features (backup and restore).
func openLite(t *testing.T) *DB {
	t.Helper()
	d, err := Open(context.Background(), filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestMigrateTwice(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "main.db")
	d, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Migrate(ctx); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	if _, err := d.CreateTenant(ctx, "acme", ""); err != nil {
		t.Fatal(err)
	}
	d.Close()
	d, err = Open(ctx, path) // a restart migrates again
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ms, _ := Migrations()
	v, err := d.SchemaVersion(ctx)
	if err != nil || v != ms[len(ms)-1].Version {
		t.Errorf("version %d, %v", v, err)
	}
	var n int
	d.sql.QueryRow(`SELECT count(*) FROM schema_version`).Scan(&n)
	if n != len(ms) {
		t.Errorf("%d rows in schema_version for %d migrations", n, len(ms))
	}
	if _, err := d.TenantBySlug(ctx, "acme"); err != nil {
		t.Errorf("data lost: %v", err)
	}
	var mode string
	d.sql.QueryRow(`PRAGMA journal_mode`).Scan(&mode)
	if mode != "wal" {
		t.Errorf("journal mode %q", mode)
	}
}

func TestTenants(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, err := d.CreateTenant(ctx, "acme", "Acme GmbH")
	if err != nil {
		t.Fatal(err)
	}
	if !a.Enabled || a.Name != "Acme GmbH" || len(a.KeyPrefix) != 8 || a.Language != "de" {
		t.Errorf("%+v", a)
	}
	if _, err := d.CreateTenant(ctx, "acme", ""); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate slug: %v", err)
	}
	b, _ := d.CreateTenant(ctx, "beta", "")
	if b.Name != "beta" || b.KeyPrefix == a.KeyPrefix {
		t.Errorf("%+v", b)
	}
	if err := d.SetTenantEnabled(ctx, a.ID, false); err != nil {
		t.Fatal(err)
	}
	got, _ := d.TenantBySlug(ctx, "acme")
	if got.Enabled {
		t.Error("still enabled")
	}
	ts, _ := d.Tenants(ctx)
	if len(ts) != 2 || ts[0].Slug != "acme" {
		t.Errorf("%v", ts)
	}
	if _, err := d.TenantBySlug(ctx, "gamma"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
	if err := d.SetTenantEnabled(ctx, 999, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id: %v", err)
	}
}

func TestUsersScopedByTenant(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	u, err := d.CreateUser(ctx, a.ID, " Ann@Example.com ", "h1", RoleOwner)
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "ann@example.com" || u.TenantID != a.ID {
		t.Errorf("%+v", u)
	}
	if _, err := d.CreateUser(ctx, a.ID, "ann@example.com", "h", RoleMember); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate: %v", err)
	}
	// The same address in another tenant and as administrator is another user.
	if _, err := d.CreateUser(ctx, b.ID, "ann@example.com", "h", RoleMember); err != nil {
		t.Error(err)
	}
	adm, err := d.CreateUser(ctx, Platform, "ann@example.com", "h", RoleAdmin)
	if err != nil || adm.TenantID != Platform {
		t.Errorf("%+v %v", adm, err)
	}
	if _, err := d.CreateUser(ctx, Platform, "x@example.com", "h", RoleOwner); err == nil {
		t.Error("owner without tenant")
	}
	if _, err := d.CreateUser(ctx, a.ID, "x@example.com", "h", RoleAdmin); err == nil {
		t.Error("admin in a tenant")
	}
	if err := d.UpgradePasswordHash(ctx, b.ID, u.ID, "h1", "h2"); !errors.Is(err, ErrNotFound) {
		t.Errorf("tenant b changed a user of a: %v", err)
	}
	if err := d.UpgradePasswordHash(ctx, a.ID, u.ID, "other", "h2"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a hash that is no longer the user's was replaced: %v", err)
	}
	if err := d.UpgradePasswordHash(ctx, a.ID, u.ID, "h1", "h2"); err != nil {
		t.Error(err)
	}
	got, _ := d.UserByEmail(ctx, a.ID, "ANN@example.com")
	if got.PasswordHash != "h2" {
		t.Errorf("%+v", got)
	}
	if err := d.TouchLogin(ctx, a.ID, u.ID); err != nil {
		t.Error(err)
	}
	us, _ := d.Users(ctx, a.ID)
	if len(us) != 1 || us[0].LastLoginAt == nil {
		t.Errorf("%v", us)
	}
}

func TestAPIKeysScopedByTenant(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	d.Now = func() time.Time { return now }
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	exp := now.Add(time.Hour)
	k, err := d.CreateAPIKey(ctx, a.ID, "ci", "hash1", "abcd", &exp)
	if err != nil {
		t.Fatal(err)
	}
	if !k.Usable(now) || k.Usable(exp) {
		t.Errorf("usable: %+v", k)
	}
	if _, err := d.APIKeyByHash(ctx, b.ID, "hash1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("tenant b found a's key: %v", err)
	}
	if err := d.RevokeAPIKey(ctx, b.ID, k.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("tenant b revoked a's key: %v", err)
	}
	if err := d.TouchAPIKey(ctx, a.ID, k.ID); err != nil {
		t.Error(err)
	}
	if err := d.RevokeAPIKey(ctx, a.ID, k.ID); err != nil {
		t.Error(err)
	}
	got, err := d.APIKeyByHash(ctx, a.ID, "hash1")
	if err != nil || got.RevokedAt == nil || got.LastUsedAt == nil || got.Usable(now) || got.ExpiresAt == nil || !got.ExpiresAt.Equal(exp) {
		t.Errorf("%+v %v", got, err)
	}
	ks, _ := d.APIKeys(ctx, a.ID)
	if len(ks) != 1 {
		t.Errorf("%v", ks)
	}
	if ks, _ := d.APIKeys(ctx, b.ID); len(ks) != 0 {
		t.Errorf("tenant b lists %v", ks)
	}
}

func TestRandomString(t *testing.T) {
	s := randomString(1000, Base62)
	seen := map[rune]bool{}
	for _, r := range s {
		seen[r] = true
	}
	if len(s) != 1000 || len(seen) < 60 {
		t.Errorf("%d characters, %d distinct", len(s), len(seen))
	}
}

func TestSessions(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	u, _ := d.CreateUser(ctx, a.ID, "u@acme.test", "x", RoleOwner)
	// A session can only be made for the user's own tenant.
	s := &Session{ID: "s1", TenantID: b.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *u}
	if err := d.CreateSession(ctx, s, "", ""); err != ErrNotFound {
		t.Fatalf("session of acme's user in beta: %v", err)
	}
	s.TenantID = a.ID
	if err := d.CreateSession(ctx, s, "127.0.0.1", "test"); err != nil {
		t.Fatal(err)
	}
	got, err := d.SessionByID(ctx, "s1")
	if err != nil || got.TenantID != a.ID || got.User.Email != "u@acme.test" || got.CSRFToken != "c" {
		t.Fatalf("%+v %v", got, err)
	}
	if n, _ := d.PurgeSessions(ctx, time.Now().Add(-time.Hour)); n != 0 {
		t.Fatal("a fresh session was purged")
	}
	if err := d.SetUserEnabled(ctx, b.ID, u.ID, false); err != ErrNotFound {
		t.Fatalf("disabling acme's user as beta: %v", err)
	}
	if err := d.SetUserEnabled(ctx, a.ID, u.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SessionByID(ctx, "s1"); err != ErrNotFound {
		t.Fatalf("session of a disabled user: %v", err)
	}
}

// A new issuer unlinks the tenant's users from their OIDC subjects: a
// subject is unique only at its issuer, so the new provider's "42" may be
// another person than the old one's. The same issuer keeps the links, and
// other tenants are not touched.
func TestOIDCIssuerChangeUnlinksSubjects(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	ua, _ := d.CreateUser(ctx, a.ID, "owner@acme.test", "", RoleOwner)
	ub, _ := d.CreateUser(ctx, b.ID, "owner@beta.test", "", RoleOwner)
	for _, x := range []struct{ tenant, user int64 }{{a.ID, ua.ID}, {b.ID, ub.ID}} {
		if err := d.SetOIDCConfig(ctx, &OIDCConfig{TenantID: x.tenant, Enabled: true, Issuer: "https://old.example", ClientID: "c"}); err != nil {
			t.Fatal(err)
		}
		if err := d.SetOIDCSubject(ctx, x.tenant, x.user, "42"); err != nil {
			t.Fatal(err)
		}
	}
	// The same issuer and client with other settings: the link stays.
	if err := d.SetOIDCConfig(ctx, &OIDCConfig{TenantID: a.ID, Enabled: false, Issuer: "https://old.example", ClientID: "c", Scopes: []string{"openid"}}); err != nil {
		t.Fatal(err)
	}
	if u, err := d.UserByOIDCSubject(ctx, a.ID, "42"); err != nil || u.ID != ua.ID {
		t.Fatalf("same issuer: %v %v", u, err)
	}
	// Another client at the same issuer (pairwise subjects differ per
	// client): unlinked.
	if err := d.SetOIDCConfig(ctx, &OIDCConfig{TenantID: b.ID, Enabled: true, Issuer: "https://old.example", ClientID: "other"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.UserByOIDCSubject(ctx, b.ID, "42"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("new client: the old subject still finds a user (%v)", err)
	}
	if err := d.SetOIDCSubject(ctx, b.ID, ub.ID, "42"); err != nil {
		t.Fatal(err)
	}
	if err := d.SetOIDCConfig(ctx, &OIDCConfig{TenantID: a.ID, Enabled: true, Issuer: "https://new.example", ClientID: "c"}); err != nil {
		t.Fatal(err)
	}
	if u, err := d.UserByOIDCSubject(ctx, a.ID, "42"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("new issuer: the old subject still finds %v (%v)", u, err)
	}
	if u, err := d.User(ctx, a.ID, ua.ID); err != nil || u.OIDCSubject != "" {
		t.Fatalf("new issuer: %+v %v", u, err)
	}
	if u, err := d.UserByOIDCSubject(ctx, b.ID, "42"); err != nil || u.ID != ub.ID {
		t.Fatalf("other tenant: %v %v", u, err)
	}
}

// Disabling a tenant ends its users' sessions in the same write, whether
// the CLI (SetTenantEnabled) or the admin form (UpdateTenantAdmin)
// disables it: enabled again, it has no session of before. Other tenants'
// sessions stay, and enabling ends none.
func TestDisablingTenantEndsSessions(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	ua, _ := d.CreateUser(ctx, a.ID, "u@acme.test", "x", RoleOwner)
	ub, _ := d.CreateUser(ctx, b.ID, "u@beta.test", "x", RoleOwner)
	session := func(id string, u *User) {
		t.Helper()
		s := &Session{ID: id, TenantID: u.TenantID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *u}
		if err := d.CreateSession(ctx, s, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	has := func(id string) bool {
		_, err := d.SessionByID(ctx, id)
		return err == nil
	}

	session("a1", ua)
	session("b1", ub)
	if err := d.SetTenantEnabled(ctx, a.ID, true); err != nil || !has("a1") {
		t.Fatalf("enabling an enabled tenant: %v, session kept %v", err, has("a1"))
	}
	if err := d.SetTenantEnabled(ctx, a.ID, false); err != nil {
		t.Fatal(err)
	}
	if err := d.SetTenantEnabled(ctx, a.ID, true); err != nil {
		t.Fatal(err)
	}
	if has("a1") || !has("b1") {
		t.Fatalf("after disabling acme: acme's session %v (want gone), beta's %v (want kept)", has("a1"), has("b1"))
	}

	session("a2", ua)
	if err := d.UpdateTenantAdmin(ctx, a.ID, TenantAdmin{Name: "Acme", Enabled: true}); err != nil || !has("a2") {
		t.Fatalf("saving an enabled tenant: %v, session kept %v", err, has("a2"))
	}
	if err := d.UpdateTenantAdmin(ctx, a.ID, TenantAdmin{Name: "Acme", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if has("a2") || !has("b1") {
		t.Fatalf("after the form disabled acme: acme's session %v (want gone), beta's %v (want kept)", has("a2"), has("b1"))
	}
	if err := d.SetTenantEnabled(ctx, 999, false); err != ErrNotFound {
		t.Fatalf("unknown tenant: %v", err)
	}
}

// A new password ends the user's sessions in the same transaction, all
// but the one kept (an owner's own request): the password and the end of
// the sessions it is to end cannot come apart (BN3). Another tenant's
// reset changes nothing, and other users' sessions stay.
func TestResetPasswordEndsSessions(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	u, _ := d.CreateUser(ctx, a.ID, "u@acme.test", "old", RoleOwner)
	other, _ := d.CreateUser(ctx, a.ID, "o@acme.test", "x", RoleMember)
	for _, x := range []struct {
		id string
		u  *User
	}{{"s1", u}, {"s2", u}, {"s3", u}, {"o1", other}} {
		s := &Session{ID: x.id, TenantID: a.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *x.u}
		if err := d.CreateSession(ctx, s, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	has := func(id string) bool {
		_, err := d.SessionByID(ctx, id)
		return err == nil
	}
	if err := d.ResetPassword(ctx, b.ID, u.ID, "new", ""); err != ErrNotFound {
		t.Fatalf("a reset of acme's user as beta: %v", err)
	}
	if !has("s1") || !has("s2") {
		t.Fatal("a refused reset ended sessions")
	}
	if err := d.ResetPassword(ctx, a.ID, u.ID, "new", "s1"); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.User(ctx, a.ID, u.ID); got == nil || got.PasswordHash != "new" {
		t.Fatalf("the password was not set: %+v", got)
	}
	if !has("s1") || has("s2") || has("s3") || !has("o1") {
		t.Errorf("after the reset keeping s1: s1 %v (want kept), s2 %v, s3 %v (want gone), another user's %v (want kept)",
			has("s1"), has("s2"), has("s3"), has("o1"))
	}
	if err := d.ResetPassword(ctx, a.ID, u.ID, "newer", ""); err != nil {
		t.Fatal(err)
	}
	if has("s1") || !has("o1") {
		t.Errorf("after a reset keeping none: s1 %v (want gone), another user's %v (want kept)", has("s1"), has("o1"))
	}
}

// A session is made only for the password hash its login verified: a
// login that read the user before an owner set a new password, which
// ended the user's sessions, starts none after it (BN5).
func TestSessionNotAfterANewPassword(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	u, _ := d.CreateUser(ctx, a.ID, "u@acme.test", "old", RoleOwner)
	if err := d.ResetPassword(ctx, a.ID, u.ID, "new", ""); err != nil {
		t.Fatal(err)
	}
	s := &Session{ID: "late", TenantID: a.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *u}
	if err := d.CreateSession(ctx, s, "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a session for the old password: %v, want ErrNotFound", err)
	}
	fresh, err := d.User(ctx, a.ID, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	s.User = *fresh
	if err := d.CreateSession(ctx, s, "", ""); err != nil {
		t.Fatalf("a session for the new password: %v", err)
	}
}

// Nor is a session made for a single sign-on link the user no longer
// has: an OIDC login that read the user before an owner unlinked it,
// which ended the user's sessions, starts none after it (BN5).
func TestSessionNotAfterAnUnlink(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	u, _ := d.CreateUser(ctx, a.ID, "u@acme.test", "", RoleMember)
	if err := d.SetOIDCSubject(ctx, a.ID, u.ID, "sub-1"); err != nil {
		t.Fatal(err)
	}
	linked, err := d.UserByOIDCSubject(ctx, a.ID, "sub-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.ClearOIDCSubject(ctx, a.ID, u.ID, ""); err != nil {
		t.Fatal(err)
	}
	s := &Session{ID: "late", TenantID: a.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *linked}
	if err := d.CreateSession(ctx, s, "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a session for the removed link: %v, want ErrNotFound", err)
	}
}

// Nor is a session made for a user an owner disabled after the login read
// it: disabling ended the user's sessions, and a session made after it
// came back when the user was enabled again (BQ1).
func TestSessionNotForADisabledUser(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	u, _ := d.CreateUser(ctx, a.ID, "u@acme.test", "pw", RoleMember)
	if err := d.SetUserEnabled(ctx, a.ID, u.ID, false); err != nil {
		t.Fatal(err)
	}
	s := &Session{ID: "late", TenantID: a.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *u}
	if err := d.CreateSession(ctx, s, "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a session for the disabled user: %v, want ErrNotFound", err)
	}
	if err := d.SetUserEnabled(ctx, a.ID, u.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SessionByID(ctx, "late"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the late session after the user was enabled again: %v, want ErrNotFound", err)
	}
	if err := d.CreateSession(ctx, s, "", ""); err != nil {
		t.Fatalf("a session for the enabled user: %v", err)
	}
}

// Nor for a user of a tenant an administrator disabled after the login
// read the user: the session came back when the tenant was enabled again
// (BQ1). The platform's administrators have no tenant to be disabled.
func TestSessionNotInADisabledTenant(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	u, _ := d.CreateUser(ctx, a.ID, "u@acme.test", "pw", RoleOwner)
	if err := d.SetTenantEnabled(ctx, a.ID, false); err != nil {
		t.Fatal(err)
	}
	s := &Session{ID: "late", TenantID: a.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *u}
	if err := d.CreateSession(ctx, s, "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a session in the disabled tenant: %v, want ErrNotFound", err)
	}
	if err := d.SetTenantEnabled(ctx, a.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SessionByID(ctx, "late"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the late session after the tenant was enabled again: %v, want ErrNotFound", err)
	}
	if err := d.CreateSession(ctx, s, "", ""); err != nil {
		t.Fatalf("a session in the enabled tenant: %v", err)
	}
	admin, err := d.CreateUser(ctx, Platform, "admin@platform.test", "pw", RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	as := &Session{ID: "admin", TenantID: Platform, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *admin}
	if err := d.CreateSession(ctx, as, "", ""); err != nil {
		t.Fatalf("a session of the platform's administrator: %v", err)
	}
}

// An OIDC login links its subject only under the configuration it used:
// an owner who moved the tenant to another issuer or client id meanwhile
// removed the links, and the old issuer's subject must not be set after
// that, where the new issuer's subject of the same value would log in as
// the user (BP1).
func TestLinkOIDCSubjectUnderItsConfiguration(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	u, _ := d.CreateUser(ctx, a.ID, "u@acme.test", "", RoleMember)
	v, _ := d.CreateUser(ctx, a.ID, "v@acme.test", "", RoleMember)
	if err := d.LinkOIDCSubject(ctx, a.ID, u.ID, "42", "https://old.example", "c"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("without a configuration: %v, want ErrNotFound", err)
	}
	cfg := &OIDCConfig{TenantID: a.ID, Enabled: true, Issuer: "https://old.example", ClientID: "c"}
	if err := d.SetOIDCConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	// The login read the old configuration; the owner changes the issuer
	// before it links.
	cfg.Issuer = "https://new.example"
	if err := d.SetOIDCConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if err := d.LinkOIDCSubject(ctx, a.ID, u.ID, "42", "https://old.example", "c"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("under a replaced issuer: %v, want ErrNotFound", err)
	}
	if err := d.LinkOIDCSubject(ctx, a.ID, u.ID, "42", "https://new.example", "other"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("under a replaced client id: %v, want ErrNotFound", err)
	}
	if _, err := d.UserByOIDCSubject(ctx, a.ID, "42"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("subject 42 is linked: %v", err)
	}
	// Under the configuration in force it links, a second login of the
	// same subject is no error, another subject is a conflict.
	if err := d.LinkOIDCSubject(ctx, a.ID, u.ID, "42", "https://new.example", "c"); err != nil {
		t.Fatal(err)
	}
	if err := d.LinkOIDCSubject(ctx, a.ID, u.ID, "42", "https://new.example", "c"); err != nil {
		t.Fatalf("the same subject again: %v", err)
	}
	if err := d.LinkOIDCSubject(ctx, a.ID, u.ID, "43", "https://new.example", "c"); !errors.Is(err, ErrConflict) {
		t.Fatalf("another subject for a linked user: %v, want ErrConflict", err)
	}
	if err := d.LinkOIDCSubject(ctx, a.ID, v.ID, "42", "https://new.example", "c"); !errors.Is(err, ErrConflict) {
		t.Fatalf("a subject linked to another user: %v, want ErrConflict", err)
	}
	if got, err := d.UserByOIDCSubject(ctx, a.ID, "42"); err != nil || got.ID != u.ID {
		t.Fatalf("subject 42: %+v, %v; want user %d", got, err, u.ID)
	}
	// A configuration switched off meanwhile links nobody.
	cfg.Enabled = false
	if err := d.SetOIDCConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if err := d.LinkOIDCSubject(ctx, a.ID, v.ID, "44", "https://new.example", "c"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("under a configuration switched off: %v, want ErrNotFound", err)
	}
	// Another tenant's user is not found.
	b, _ := d.CreateTenant(ctx, "beta", "")
	if err := d.SetOIDCConfig(ctx, &OIDCConfig{TenantID: b.ID, Enabled: true, Issuer: "https://new.example", ClientID: "c"}); err != nil {
		t.Fatal(err)
	}
	if err := d.LinkOIDCSubject(ctx, b.ID, v.ID, "45", "https://new.example", "c"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a user of another tenant: %v, want ErrNotFound", err)
	}
}

// A user is found by an OIDC login's subject only under the configuration
// the login used (BP2).
func TestUserByOIDCLoginUnderItsConfiguration(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	u, _ := d.CreateUser(ctx, a.ID, "u@acme.test", "", RoleMember)
	cfg := &OIDCConfig{TenantID: a.ID, Enabled: true, Issuer: "https://new.example", ClientID: "c"}
	if err := d.SetOIDCConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if err := d.LinkOIDCSubject(ctx, a.ID, u.ID, "42", cfg.Issuer, cfg.ClientID); err != nil {
		t.Fatal(err)
	}
	if got, err := d.UserByOIDCLogin(ctx, a.ID, "42", cfg.Issuer, cfg.ClientID); err != nil || got.ID != u.ID {
		t.Fatalf("under its configuration: %+v, %v", got, err)
	}
	for _, x := range []struct{ issuer, client string }{{"https://old.example", "c"}, {cfg.Issuer, "other"}} {
		if got, err := d.UserByOIDCLogin(ctx, a.ID, "42", x.issuer, x.client); !errors.Is(err, ErrNotFound) {
			t.Errorf("under %s %s: %+v, %v; want ErrNotFound", x.issuer, x.client, got, err)
		}
	}
	cfg.Enabled = false
	if err := d.SetOIDCConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if got, err := d.UserByOIDCLogin(ctx, a.ID, "42", cfg.Issuer, cfg.ClientID); !errors.Is(err, ErrNotFound) {
		t.Errorf("switched off: %+v, %v; want ErrNotFound", got, err)
	}
}

// Two owners disabling each other at once were both disabled, and the
// tenant was left without an owner who could log in (BR1): a change on
// behalf of a user holds only while that user is still enabled and its
// session alive.
func TestChangesByAnActorNeedItsSession(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	ann, _ := d.CreateUser(ctx, a.ID, "ann@acme.test", "pw", RoleOwner)
	bob, _ := d.CreateUser(ctx, a.ID, "bob@acme.test", "pw", RoleOwner)
	eve, _ := d.CreateUser(ctx, b.ID, "eve@beta.test", "pw", RoleOwner)
	session := func(id string, u *User) Actor {
		s := &Session{ID: id, TenantID: u.TenantID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *u}
		if err := d.CreateSession(ctx, s, "", ""); err != nil {
			t.Fatal(err)
		}
		return Actor{UserID: u.ID, Session: id}
	}
	byAnn, byBob, byEve := session("ann", ann), session("bob", bob), session("eve", eve)
	// Another tenant's user is no actor, nor is a user of another tenant
	// found; a session not the actor's is none.
	if err := d.DisableUserBy(ctx, a.ID, bob.ID, byEve); !errors.Is(err, ErrActorGone) {
		t.Fatalf("another tenant's actor: %v, want ErrActorGone", err)
	}
	if err := d.DisableUserBy(ctx, b.ID, bob.ID, byEve); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another tenant's user: %v, want ErrNotFound", err)
	}
	if err := d.DisableUserBy(ctx, a.ID, bob.ID, Actor{UserID: ann.ID, Session: "bob"}); !errors.Is(err, ErrActorGone) {
		t.Fatalf("another user's session: %v, want ErrActorGone", err)
	}
	// Bob sets Ann's password, which ends Ann's session: her disable of
	// Bob, sent before, is refused.
	if err := d.ResetPasswordBy(ctx, a.ID, ann.ID, "new", byBob); err != nil {
		t.Fatal(err)
	}
	if err := d.DisableUserBy(ctx, a.ID, bob.ID, byAnn); !errors.Is(err, ErrActorGone) {
		t.Fatalf("a disable by an owner whose session ended: %v, want ErrActorGone", err)
	}
	if err := d.ClearOIDCSubjectBy(ctx, a.ID, bob.ID, byAnn); !errors.Is(err, ErrActorGone) {
		t.Fatalf("an unlink by an owner whose session ended: %v, want ErrActorGone", err)
	}
	byAnn = session("ann2", &User{ID: ann.ID, TenantID: a.ID, PasswordHash: "new"})
	// Her own password keeps her session; then she disables Bob, whose
	// password reset of hers is refused after it.
	if err := d.ResetPasswordBy(ctx, a.ID, ann.ID, "newer", byAnn); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SessionByID(ctx, "ann2"); err != nil {
		t.Fatalf("the owner's own session after her own new password: %v", err)
	}
	if err := d.DisableUserBy(ctx, a.ID, bob.ID, byAnn); err != nil {
		t.Fatal(err)
	}
	if err := d.ResetPasswordBy(ctx, a.ID, ann.ID, "x", byBob); !errors.Is(err, ErrActorGone) {
		t.Fatalf("a new password by a disabled owner: %v, want ErrActorGone", err)
	}
	if err := d.DisableUserBy(ctx, a.ID, ann.ID, byBob); !errors.Is(err, ErrActorGone) {
		t.Fatalf("a disable by a disabled owner: %v, want ErrActorGone", err)
	}
	if u, _ := d.User(ctx, a.ID, ann.ID); u == nil || !u.Enabled || u.PasswordHash != "newer" {
		t.Fatalf("a disabled owner changed the other one: %+v", u)
	}
}

// At once, exactly one of two owners disabling each other, or one
// disabling the other while that one sets the first one's password,
// succeeds.
func TestChangesByActorsOfEachOtherAtOnce(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	for i := range 20 {
		var us [2]*User
		var by [2]Actor
		for k, name := range []string{"ann", "bob"} {
			u, _ := d.CreateUser(ctx, a.ID, fmt.Sprintf("%s%d@acme.test", name, i), "pw", RoleOwner)
			id := fmt.Sprintf("%s%d", name, i)
			if err := d.CreateSession(ctx, &Session{ID: id, TenantID: a.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *u}, "", ""); err != nil {
				t.Fatal(err)
			}
			us[k], by[k] = u, Actor{UserID: u.ID, Session: id}
		}
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for k := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if k == 1 && i%2 == 1 {
					errs[k] = d.ResetPasswordBy(ctx, a.ID, us[0].ID, "new", by[1])
					return
				}
				errs[k] = d.DisableUserBy(ctx, a.ID, us[1-k].ID, by[k])
			}()
		}
		wg.Wait()
		ok := 0
		for _, err := range errs {
			switch {
			case err == nil:
				ok++
			case !errors.Is(err, ErrActorGone):
				t.Fatal(err)
			}
		}
		if ok != 1 {
			t.Fatalf("round %d: %d changes succeeded, want 1 (%v)", i, ok, errs)
		}
	}
}

// An owner whose session ended (disabled) while its request ran adds no
// user, key or single sign-on configuration, which would have kept it a
// way in (BR1).
func TestCreationsByAnActorNeedItsSession(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	ann, _ := d.CreateUser(ctx, a.ID, "ann@acme.test", "pw", RoleOwner)
	eve, _ := d.CreateUser(ctx, b.ID, "eve@beta.test", "pw", RoleOwner)
	if err := d.CreateSession(ctx, &Session{ID: "ann", TenantID: a.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *ann}, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := d.CreateSession(ctx, &Session{ID: "eve", TenantID: b.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *eve}, "", ""); err != nil {
		t.Fatal(err)
	}
	by := Actor{UserID: ann.ID, Session: "ann"}
	cfg := &OIDCConfig{TenantID: a.ID, Enabled: true, Issuer: "https://idp.test", ClientID: "c", Scopes: []string{"openid"}, EmailClaim: "email"}
	if _, err := d.CreateUserBy(ctx, a.ID, "carl@acme.test", "pw", RoleOwner, by); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateUserBy(ctx, a.ID, "carl@acme.test", "pw", RoleOwner, by); !errors.Is(err, ErrConflict) {
		t.Fatalf("a second carl: %v, want ErrConflict", err)
	}
	if _, err := d.CreateAPIKeyBy(ctx, a.ID, "k1", "h1", "x", nil, by); err != nil {
		t.Fatal(err)
	}
	if err := d.SetOIDCConfigBy(ctx, cfg, by); err != nil {
		t.Fatal(err)
	}
	if err := d.SetTenantCallbackSecretBy(ctx, a.ID, "s1", by); err != nil {
		t.Fatal(err)
	}
	// Another tenant's owner acts for no tenant but its own.
	byEve := Actor{UserID: eve.ID, Session: "eve"}
	if _, err := d.CreateUserBy(ctx, a.ID, "mallory@acme.test", "pw", RoleOwner, byEve); !errors.Is(err, ErrActorGone) {
		t.Fatalf("a user by another tenant's owner: %v, want ErrActorGone", err)
	}
	if err := d.SetUserEnabled(ctx, a.ID, ann.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateUserBy(ctx, a.ID, "mallory@acme.test", "pw", RoleOwner, by); !errors.Is(err, ErrActorGone) {
		t.Fatalf("a user by a disabled owner: %v, want ErrActorGone", err)
	}
	if _, err := d.CreateAPIKeyBy(ctx, a.ID, "k2", "h2", "x", nil, by); !errors.Is(err, ErrActorGone) {
		t.Fatalf("a key by a disabled owner: %v, want ErrActorGone", err)
	}
	if err := d.SetTenantCallbackSecretBy(ctx, a.ID, "s2", by); !errors.Is(err, ErrActorGone) {
		t.Fatalf("a callback secret by a disabled owner: %v, want ErrActorGone", err)
	}
	evil := *cfg
	evil.Issuer = "https://evil.test"
	if err := d.SetOIDCConfigBy(ctx, &evil, by); !errors.Is(err, ErrActorGone) {
		t.Fatalf("single sign-on by a disabled owner: %v, want ErrActorGone", err)
	}
	if _, err := d.UserByEmail(ctx, a.ID, "mallory@acme.test"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the disabled owner's user: %v, want ErrNotFound", err)
	}
	if ks, _ := d.APIKeys(ctx, a.ID); len(ks) != 1 {
		t.Fatalf("%d keys, want 1", len(ks))
	}
	if s, err := d.TenantCallbackSecret(ctx, a.ID); err != nil || s != "s1" {
		t.Fatalf("the callback secret after a disabled owner's change: %q, %v", s, err)
	}
	if c, err := d.OIDCConfig(ctx, a.ID); err != nil || c.Issuer != "https://idp.test" {
		t.Fatalf("the configuration after a disabled owner's change: %+v, %v", c, err)
	}
}
