package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAudit(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	add := func(tenant int64, action, actor string) {
		t.Helper()
		if err := d.AddAudit(ctx, &AuditEvent{TenantID: tenant, Actor: actor, Action: action, IP: "192.0.2.1"}); err != nil {
			t.Fatal(err)
		}
	}
	add(a.ID, AuditLogin, "ann@acme.test")
	add(a.ID, AuditLoginFailed, strings.Repeat("x", 1000))
	add(b.ID, AuditAPIKeyCreate, "bob@beta.test")
	now = now.Add(48 * time.Hour)
	add(Platform, AuditTenantCreate, "admin@example.test")
	add(a.ID, "loginx", "ann@acme.test") // no prefix match of "login"

	es, err := d.AuditEvents(ctx, AuditFilter{Tenant: a.ID})
	if err != nil || len(es) != 3 || es[0].Action != "loginx" || es[2].Action != AuditLogin || es[0].TenantSlug != "acme" {
		t.Fatalf("tenant a: %v %+v", err, es)
	}
	if len(es[1].Actor) > 210 || !strings.HasSuffix(es[1].Actor, "…") {
		t.Errorf("long actor not cut: %d bytes", len(es[1].Actor))
	}
	es, _ = d.AuditEvents(ctx, AuditFilter{Tenant: a.ID, Action: "login"})
	if len(es) != 2 {
		t.Errorf("action prefix login: %d events", len(es))
	}
	es, _ = d.AuditEvents(ctx, AuditFilter{Tenant: Platform})
	if len(es) != 1 || es[0].Action != AuditTenantCreate || es[0].TenantSlug != "" {
		t.Errorf("platform: %+v", es)
	}
	es, _ = d.AuditEvents(ctx, AuditFilter{AllTenants: true, Limit: 2})
	if len(es) != 2 {
		t.Fatalf("all, limit 2: %d", len(es))
	}
	more, _ := d.AuditEvents(ctx, AuditFilter{AllTenants: true, Before: es[1].ID})
	if len(more) != 3 {
		t.Errorf("next page: %d", len(more))
	}
	n, err := d.PurgeAudit(ctx, now.Add(-24*time.Hour))
	if err != nil || n != 3 {
		t.Errorf("purge: %d %v", n, err)
	}
	if err := d.DeleteTenant(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	es, _ = d.AuditEvents(ctx, AuditFilter{AllTenants: true})
	if len(es) != 1 || es[0].Action != AuditTenantCreate {
		t.Errorf("after deleting acme: %+v", es)
	}
}

func TestBackupAndDeleteTenant(t *testing.T) {
	ctx := context.Background()
	d := openLite(t) // the backup is a SQLite feature
	a, _ := d.CreateTenant(ctx, "acme", "")
	if _, err := d.CreateUser(ctx, a.ID, "ann@acme.test", "", RoleOwner); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateAPIKey(ctx, a.ID, "k", "hash", "hint", nil); err != nil {
		t.Fatal(err)
	}
	if err := d.AddTenantDomain(ctx, "acme.test", a.ID); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "backup.db")
	if err := d.Backup(ctx, dest); err != nil {
		t.Fatal(err)
	}
	if err := d.Backup(ctx, dest); err == nil {
		t.Error("backup over an existing file")
	}
	// The copy holds password and key hashes and secrets: the owner's
	// only, whatever the umask.
	if fi, err := os.Stat(dest); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("backup mode: %v %v", fi.Mode(), err)
	}
	v, err := CheckBackup(ctx, dest)
	want, _ := d.SchemaVersion(ctx)
	if err != nil || v != want {
		t.Fatalf("check: %d %v, want %d", v, err, want)
	}
	if err := d.DeleteTenant(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteTenant(ctx, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
	if _, err := d.UserByEmail(ctx, a.ID, "ann@acme.test"); !errors.Is(err, ErrNotFound) {
		t.Errorf("user left: %v", err)
	}
	if ms, _ := d.TenantDomains(ctx); len(ms) != 0 {
		t.Errorf("domains left: %+v", ms)
	}
	// The backup still has the tenant.
	b, err := Open(ctx, dest)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if _, err := b.TenantBySlug(ctx, "acme"); err != nil {
		t.Errorf("backup: %v", err)
	}
	// The id of a deleted tenant is not given again.
	c, err := d.CreateTenant(ctx, "gamma", "")
	if err != nil || c.ID <= a.ID {
		t.Errorf("new tenant after a deletion: %v %+v (deleted id %d)", err, c, a.ID)
	}
	if _, err := CheckBackup(ctx, filepath.Join(t.TempDir(), "missing.db")); err == nil {
		t.Error("check of a missing file")
	}
}

// The address of a failed login is the client's; its control characters
// (an escape sequence for the operator's terminal, a line break) are not
// stored.
func TestAuditControlCharacters(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	e := &AuditEvent{Actor: "x\x1b]0;owned\x07@evil.test\n", Action: AuditLoginFailed, Detail: "a\tb\u009bc"}
	if err := d.AddAudit(ctx, e); err != nil {
		t.Fatal(err)
	}
	es, err := d.AuditEvents(ctx, AuditFilter{AllTenants: true})
	if err != nil || len(es) != 1 {
		t.Fatal(es, err)
	}
	if es[0].Actor != "x?]0;owned?@evil.test?" || es[0].Detail != "a?b?c" {
		t.Errorf("stored %q %q", es[0].Actor, es[0].Detail)
	}
}
