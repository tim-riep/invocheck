package main

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

func TestBackupRestoreExportDelete(t *testing.T) {
	dir := t.TempDir()
	mustOK := func(args ...string) string {
		t.Helper()
		code, out, errs := cli(t, dir, "", args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errs)
		}
		return out
	}
	mustOK("tenant", "create", "acme")
	mustOK("tenant", "create", "beta")
	mustOK("user", "create", "acme", "ann@acme.test")
	mustOK("tenant", "set-limits", "-concurrent", "3", "beta")
	mustOK("apikey", "create", "beta")
	if out := mustOK("audit", "list", "-tenant", "beta", "-action", "tenant"); !strings.Contains(out, "limits:") {
		t.Errorf("set-limits not in the audit log:\n%s", out)
	}

	// A backup while the database is open elsewhere (a running server).
	ctx := context.Background()
	live, err := store.Open(ctx, filepath.Join(dir, "data", "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	// A session in the backup: the restore ends it (AE1), as it may have
	// ended after the backup was written.
	acme, err := live.TenantBySlug(ctx, "acme")
	if err != nil {
		t.Fatal(err)
	}
	ann, err := live.UserByEmail(ctx, acme.ID, "ann@acme.test")
	if err != nil {
		t.Fatal(err)
	}
	sess := &store.Session{ID: "s1", TenantID: acme.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *ann}
	if err := live.CreateSession(ctx, sess, "", ""); err != nil {
		t.Fatal(err)
	}
	// A submission link in the backup, deleted after it: the restore
	// keeps it deleted (BY1).
	linkToken, linkHash := store.NewSubmitToken()
	if _, err := live.CreateSubmitLink(ctx, acme.ID, "l1", "Bolt", linkHash, store.SubmitHint(linkToken), time.Now().Add(time.Hour), "ann@acme.test"); err != nil {
		t.Fatal(err)
	}
	// A name with characters of a URI: the backup, its check and the
	// restore read that file, not "backup" (AE4).
	backup := filepath.Join(dir, "backup#1?.db")
	if out := mustOK("db", "backup", backup); !strings.Contains(out, "database written to") {
		t.Errorf("backup: %q", out)
	}
	live.Close()
	// The measurement database of the data directory, likewise.
	ms, err := store.Open(ctx, filepath.Join(dir, "data", "measure.db"))
	if err != nil {
		t.Fatal(err)
	}
	ms.Close()
	if out := mustOK("db", "backup", "-db", "measure", filepath.Join(dir, "m.db")); !strings.Contains(out, "measure.db written") {
		t.Errorf("measure backup: %q", out)
	}
	if code, _, _ := cli(t, dir, "", "db", "backup", "-db", "nope", filepath.Join(dir, "n.db")); code != 2 {
		t.Errorf("unknown -db: exit %d", code)
	}
	if code, _, _ := cli(t, dir, "", "db", "backup", backup); code != 1 {
		t.Errorf("backup over a file: exit %d", code)
	}

	// A tenant created after the backup: its id stays taken once the
	// backup is restored.
	mustOK("tenant", "create", "gamma")
	// A key revoked after the backup stays revoked (AF1).
	mustOK("apikey", "revoke", "beta", "1")
	tenantID := func(slug string) int64 {
		t.Helper()
		db, err := store.Open(ctx, filepath.Join(dir, "data", "main.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		tn, err := db.TenantBySlug(ctx, slug)
		if err != nil {
			t.Fatalf("%s: %v", slug, err)
		}
		return tn.ID
	}
	gamma := tenantID("gamma")
	// beta's first sealed object after the backup made its data key: the
	// restore keeps it, or the object could not be read (AY4).
	beta := tenantID("beta")
	func() {
		db, err := store.Open(ctx, filepath.Join(dir, "data", "main.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if err := db.CreateDataKey(ctx, &store.DataKey{ID: "00000000000000be", TenantID: beta, MasterID: "m", Wrapped: []byte("w")}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.DeleteSubmitLink(ctx, acme.ID, "l1"); err != nil {
			t.Fatal(err)
		}
	}()

	// Export, then delete a tenant.
	export := filepath.Join(dir, "acme.zip")
	mustOK("tenant", "export", "acme", export)
	z, err := zip.OpenReader(export)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range z.File {
		names = append(names, f.Name)
	}
	z.Close()
	if !strings.Contains(strings.Join(names, " "), "users.json") {
		t.Errorf("export: %v", names)
	}
	if code, _, errs := cli(t, dir, "", "tenant", "delete", "acme"); code != 2 || !strings.Contains(errs, "-confirm acme") {
		t.Errorf("delete without confirmation: exit %d %s", code, errs)
	}
	mustOK("tenant", "delete", "-confirm", "acme", "acme")
	if out := mustOK("tenant", "list"); strings.Contains(out, "acme") {
		t.Errorf("acme left: %s", out)
	}
	out := mustOK("audit", "list")
	for _, s := range []string{"tenant.delete", "db.backup", "cli"} {
		if !strings.Contains(out, s) {
			t.Errorf("audit list lacks %q:\n%s", s, out)
		}
	}
	if strings.Contains(out, "ann@acme.test") {
		t.Errorf("acme's entries outlive it:\n%s", out)
	}
	if out := mustOK("audit", "list", "-tenant", "beta"); !strings.Contains(out, "tenant.create") || strings.Contains(out, "db.backup") {
		t.Errorf("beta's entries:\n%s", out)
	}

	// The restore brings acme back, disabled as it was deleted since (AF1),
	// and keeps the database it replaced.
	if code, _, errs := cli(t, dir, "", "db", "restore", backup); code != 2 || !strings.Contains(errs, "-yes") {
		t.Errorf("restore without -yes: exit %d %s", code, errs)
	}
	if out := mustOK("db", "restore", "-yes", backup); !strings.Contains(out, "kept as") || !strings.Contains(out, "1 tenants of the replaced database are not in the backup (gamma)") ||
		!strings.Contains(out, "1 API keys revoked, 0 users disabled or unlinked from single sign-on and 1 tenants disabled") ||
		!strings.Contains(out, "1 tenants deleted after the backup are back, disabled, with their rows but without their files (acme)") ||
		!strings.Contains(out, "run retention reconcile") ||
		!strings.Contains(out, "1 data keys made after the backup") ||
		!strings.Contains(out, "1 share or submission links deleted after the backup") {
		t.Errorf("restore: %q", out)
	}
	func() {
		db, err := store.Open(ctx, filepath.Join(dir, "data", "main.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if k, err := db.CurrentDataKey(ctx, beta); err != nil || k.ID != "00000000000000be" {
			t.Errorf("beta's data key after the restore: %+v, %v", k, err)
		}
		if ls, err := db.SubmitLinks(ctx, acme.ID); err != nil || len(ls) != 0 {
			t.Errorf("acme's submission links after the restore: %v, %v", ls, err)
		}
	}()
	if out := mustOK("tenant", "list"); !strings.Contains(out, "acme") {
		t.Errorf("acme not restored: %s", out)
	}
	if db, err := store.Open(ctx, filepath.Join(dir, "data", "main.db")); err != nil {
		t.Fatal(err)
	} else {
		if a, err := db.TenantBySlug(ctx, "acme"); err != nil || a.Enabled {
			t.Errorf("acme, deleted after the backup, restored enabled: %+v %v", a, err)
		}
		db.Close()
	}
	if db, err := store.Open(ctx, filepath.Join(dir, "data", "main.db")); err != nil {
		t.Fatal(err)
	} else {
		if _, err := db.SessionByID(ctx, "s1"); err != store.ErrNotFound {
			t.Errorf("a session of the backup outlives the restore: %v", err)
		}
		db.Close()
	}
	if lines := strings.Split(strings.TrimSpace(mustOK("apikey", "list", "beta")), "\n"); len(lines) != 2 || strings.HasSuffix(lines[1], "-") {
		t.Errorf("beta's revoked key is open again: %q", lines)
	}
	// The archives the providers hold without a record (AH1): none here.
	if out := mustOK("retention", "reconcile"); !strings.Contains(out, "0 archives without a record recorded") {
		t.Errorf("reconcile: %q", out)
	}
	if code, _, _ := cli(t, dir, "", "retention", "reconcile", "-grace", "-1s"); code != 2 {
		t.Errorf("reconcile -grace -1s: exit code %d", code)
	}
	if out := mustOK("retention", "reconcile", "-grace", "0s"); !strings.Contains(out, "0 archives without a record recorded") {
		t.Errorf("reconcile -grace 0s: %q", out)
	}
	mustOK("tenant", "create", "delta")
	if delta := tenantID("delta"); delta <= gamma {
		t.Errorf("a new tenant took the id %d of a tenant created after the backup (%d)", delta, gamma)
	}
	kept, _ := filepath.Glob(filepath.Join(dir, "data", "main.db.before-restore-*"))
	if len(kept) == 0 {
		t.Error("the replaced database is not kept")
	}
	bad := filepath.Join(dir, "bad.db")
	os.WriteFile(bad, []byte("no database"), 0o600)
	if code, _, _ := cli(t, dir, "", "db", "restore", "-yes", bad); code != 1 {
		t.Errorf("restore of a bad file: exit %d", code)
	}
	if out := mustOK("tenant", "list"); !strings.Contains(out, "acme") {
		t.Errorf("a bad restore changed the database: %s", out)
	}
}

// A backup of outbox.db on a worker (or measure.db on a measurement
// server) leaves no main.db behind in its data directory.
func TestBackupOfOutboxOpensNoMainDB(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	ob, err := store.Open(ctx, filepath.Join(dir, "data", "outbox.db"))
	if err != nil {
		t.Fatal(err)
	}
	ob.Close()
	code, out, errs := cli(t, dir, "", "db", "backup", "-db=outbox", filepath.Join(dir, "o.db"))
	if code != 0 || !strings.Contains(out, "outbox.db written") {
		t.Fatalf("outbox backup: exit %d: %s %s", code, out, errs)
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "main.db")); !os.IsNotExist(err) {
		t.Errorf("main.db made by a backup of outbox.db: %v", err)
	}
}

// A WAL left in the data directory without its main.db (the database
// moved away by hand, its -wal and -shm not) belongs to another
// database: the restore moves it aside with the database it replaces, as
// SQLite would otherwise replay its pages into the restored file.
func TestRestoreMovesAStrayWALAside(t *testing.T) {
	dir := t.TempDir()
	mustOK := func(args ...string) string {
		t.Helper()
		code, out, errs := cli(t, dir, "", args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errs)
		}
		return out
	}
	mustOK("tenant", "create", "acme")
	backup := filepath.Join(dir, "backup.db")
	mustOK("db", "backup", backup)

	// Another database with pages in its WAL: its -wal copied while it is
	// open, as the files a crash leaves.
	ctx := context.Background()
	data := filepath.Join(dir, "data")
	other, err := store.Open(ctx, filepath.Join(dir, "other.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	for _, s := range []string{"o1", "o2", "o3"} {
		if _, err := other.CreateTenant(ctx, s, s); err != nil {
			t.Fatal(err)
		}
	}
	wal, err := os.ReadFile(filepath.Join(dir, "other.db-wal"))
	if err != nil || len(wal) == 0 {
		t.Fatalf("no WAL of the other database: %v", err)
	}
	if err := os.Rename(filepath.Join(data, "main.db"), filepath.Join(dir, "moved.db")); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(data, "main.db-wal"))
	os.Remove(filepath.Join(data, "main.db-shm"))
	if err := os.WriteFile(filepath.Join(data, "main.db-wal"), wal, 0o600); err != nil {
		t.Fatal(err)
	}

	out := mustOK("db", "restore", "-yes", backup)
	if !strings.Contains(out, "without its database") {
		t.Errorf("the stray WAL is not named: %q", out)
	}
	if _, err := store.CheckBackup(ctx, filepath.Join(data, "main.db")); err != nil {
		t.Fatalf("restored database: %v", err)
	}
	list := mustOK("tenant", "list")
	if !strings.Contains(list, "acme") || strings.Contains(list, "o1") {
		t.Errorf("the restored database holds the stray WAL's pages:\n%s", list)
	}
	if kept, _ := filepath.Glob(filepath.Join(data, "main.db.before-restore-*-wal")); len(kept) != 1 {
		t.Errorf("the stray WAL is not kept aside: %v", kept)
	}
}

// A database file restored with its WAL beside it (the replaced database
// a restore kept after a crash, main.db.before-restore-{time} with its
// -wal) is restored as the check read it, WAL included: the file alone
// lacked the changes in the WAL, and a restore of it lost them.
func TestRestoreReadsTheWALBesideTheFile(t *testing.T) {
	dir := t.TempDir()
	mustOK := func(args ...string) string {
		t.Helper()
		code, out, errs := cli(t, dir, "", args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errs)
		}
		return out
	}
	mustOK("tenant", "create", "acme")
	// The files of a database that crashed: its changes in the WAL.
	ctx := context.Background()
	src := filepath.Join(dir, "src.db")
	db, err := store.Open(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.CreateTenant(ctx, "walonly", "walonly"); err != nil {
		t.Fatal(err)
	}
	crashed := filepath.Join(dir, "crashed.db")
	for _, suffix := range []string{"", "-wal"} {
		b, err := os.ReadFile(src + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(crashed+suffix, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mustOK("db", "restore", "-yes", crashed)
	if list := mustOK("tenant", "list"); !strings.Contains(list, "walonly") {
		t.Errorf("the restore lost the changes in the WAL beside the file:\n%s", list)
	}
}
