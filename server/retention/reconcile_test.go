package retention_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/blob/sftptest"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/retention"
	"github.com/tim-riep/invocheck/server/store"
)

// After a restore of main.db, the archives made after the backup have
// objects but no row: Reconcile records them, so they are served,
// exported and deleted at their date, and deletes a second copy of a job
// archived again under another key (AH1).
func TestReconcileAdoptsArchivesWithoutRows(t *testing.T) {
	noGrace(t)
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 10)
	e.tenant("beta", 0)
	put := func(key, body string) {
		t.Helper()
		if err := e.fs.Put(ctx, key, strings.NewReader(body), int64(len(body))); err != nil {
			t.Fatal(err)
		}
	}

	// kept: archived, its row lost by the restore, the job's row is back.
	kept := e.job(acme, "keptjobaaaaaaaaaaaaaaaaaaa", true)
	if err := e.m.Archive(ctx, kept); err != nil {
		t.Fatal(err)
	}
	a, err := e.db.ArchiveOfJob(ctx, acme.ID, kept.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.db.DeleteArchive(ctx, acme.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	// gone: archived 20 days ago by a job the backup does not have; past
	// the tenant's 10 days.
	put("acme/2026/10/15/gonejobaaaaaaaaaaaaaaaaaaa/invoice.xml", "<Invoice/>")
	put("acme/2026/10/15/gonejobaaaaaaaaaaaaaaaaaaa/report.json", "{}")
	// twice: archived (row) and an older copy under another day.
	twice := e.job(acme, "twicejobaaaaaaaaaaaaaaaaaa", false)
	if err := e.m.Archive(ctx, twice); err != nil {
		t.Fatal(err)
	}
	put("acme/2026/11/01/twicejobaaaaaaaaaaaaaaaaaa/invoice.xml", "<Invoice/>")
	// Not an archive's file: left alone.
	put("acme/notes.txt", "x")
	// A tenant with retention off: left, counted.
	put("beta/2026/11/01/betajobaaaaaaaaaaaaaaaaaaa/invoice.xml", "<Invoice/>")

	res, err := e.m.Reconcile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := retention.ReconcileResult{Adopted: 2, Duplicates: 1, Left: 1, Unknown: 1}
	if res != want {
		t.Errorf("reconcile: %+v, want %+v", res, want)
	}
	// kept is served again, with the job's data and its day.
	b, err := e.db.ArchiveOfJob(ctx, acme.ID, kept.ID)
	if err != nil {
		t.Fatal(err)
	}
	if b.KeyPrefix != a.KeyPrefix || !slices.Equal(b.Files, a.Files) || b.Size != a.Size || b.Verdict != "valid" || b.InputName != "in.xml" {
		t.Errorf("adopted %+v, was %+v", b, a)
	}
	if day := e.now.Truncate(24 * time.Hour); !b.CreatedAt.Equal(day) || !b.ExpiresAt.Equal(day.Add(10*24*time.Hour)) {
		t.Errorf("adopted created %v expires %v", b.CreatedAt, b.ExpiresAt)
	}
	rc, _, _, err := e.m.Open(ctx, acme.ID, b.ID, "invoice.xml")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(rc)
	rc.Close()
	if string(body) != "<Invoice/>" {
		t.Errorf("served %q", body)
	}
	if got := e.keys("acme/2026/11/01/"); len(got) != 0 {
		t.Errorf("the second copy is left: %v", got)
	}
	if got := e.keys("beta/"); len(got) != 1 {
		t.Errorf("beta's objects: %v", got)
	}
	// gone is past its date: the sweep deletes it.
	if _, err := e.db.ArchiveOfJob(ctx, acme.ID, "gonejobaaaaaaaaaaaaaaaaaaa"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.m.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.keys("acme/2026/10/15/"); len(got) != 0 {
		t.Errorf("the expired archive's objects are left: %v", got)
	}
	if _, err := e.db.ArchiveOfJob(ctx, acme.ID, "gonejobaaaaaaaaaaaaaaaaaaa"); err != store.ErrNotFound {
		t.Errorf("the expired archive's row: %v", err)
	}
	// A second run changes nothing.
	if res, err := e.m.Reconcile(ctx); err != nil || res != (retention.ReconcileResult{Left: 1, Unknown: 1}) {
		t.Errorf("second run: %+v, %v", res, err)
	}
}

// Below a slug another tenant had before, an archive without a record is
// adopted only if the job's row is the tenant's: the others may be the
// former tenant's (AH1).
func TestReconcileLeavesArchivesOfAFormerTenant(t *testing.T) {
	noGrace(t)
	e := setup(t)
	ctx := context.Background()
	old := e.tenant("acme", 10)
	if err := e.db.DeleteTenant(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	acme := e.tenant("acme", 10)
	for _, key := range []string{"acme/2026/11/02/oldjobaaaaaaaaaaaaaaaaaaaa/invoice.xml", "acme/2026/11/03/newjobaaaaaaaaaaaaaaaaaaaa/invoice.xml"} {
		if err := e.fs.Put(ctx, key, strings.NewReader("<Invoice/>"), 10); err != nil {
			t.Fatal(err)
		}
	}
	e.job(acme, "newjobaaaaaaaaaaaaaaaaaaaa", false)
	res, err := e.m.Reconcile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := (retention.ReconcileResult{Adopted: 1, Left: 1}); res != want {
		t.Errorf("reconcile: %+v, want %+v", res, want)
	}
	if _, err := e.db.ArchiveOfJob(ctx, acme.ID, "oldjobaaaaaaaaaaaaaaaaaaaa"); err != store.ErrNotFound {
		t.Errorf("the former tenant's archive adopted: %v", err)
	}
	if _, err := e.db.ArchiveOfJob(ctx, acme.ID, "newjobaaaaaaaaaaaaaaaaaaaa"); err != nil {
		t.Errorf("the tenant's own archive: %v", err)
	}
}

// The objects of an archive whose row names a provider no longer
// configured (renamed) are not taken for a second copy and deleted.
func TestReconcileKeepsTheOnlyCopy(t *testing.T) {
	noGrace(t)
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 10)
	key := "acme/2026/11/02/thejobaaaaaaaaaaaaaaaaaaaa/invoice.xml"
	if err := e.fs.Put(ctx, key, strings.NewReader("<Invoice/>"), 10); err != nil {
		t.Fatal(err)
	}
	a := &store.Archive{TenantID: acme.ID, JobID: "thejobaaaaaaaaaaaaaaaaaaaa", Provider: "renamed", KeyPrefix: "acme/2026/11/02/thejobaaaaaaaaaaaaaaaaaaaa/",
		Files: []string{"invoice.xml"}, Objects: 1, Size: 10, ExpiresAt: e.now.Add(time.Hour)}
	if err := e.db.CreateArchive(ctx, a); err != nil {
		t.Fatal(err)
	}
	res, err := e.m.Reconcile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := (retention.ReconcileResult{Left: 1}); res != want {
		t.Errorf("reconcile: %+v, want %+v", res, want)
	}
	if got := e.keys("acme/"); !slices.Equal(got, []string{key}) {
		t.Errorf("objects: %v", got)
	}
}

// noGrace lets Reconcile take the objects the test has just put.
func noGrace(t *testing.T) {
	old := retention.ReconcileGrace
	retention.ReconcileGrace = 0
	t.Cleanup(func() { retention.ReconcileGrace = old })
}

// An archive without a row whose objects are recent may be one a running
// server is putting, its row not yet recorded: Reconcile (run by the CLI,
// whose locks the server does not see) leaves it for a later run rather
// than recording the files put so far or deleting it as a second copy
// (AI1).
func TestReconcileLeavesRecentArchives(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 10)
	j := e.job(acme, "busyjobaaaaaaaaaaaaaaaaaaa", true)
	// The server has put two of the three files and not yet the row.
	for _, f := range []string{"invoice.xml", "report.json"} {
		if err := e.fs.Put(ctx, "acme/2026/11/04/busyjobaaaaaaaaaaaaaaaaaaa/"+f, strings.NewReader("x"), 1); err != nil {
			t.Fatal(err)
		}
	}
	// And a second copy of an archived job, just written.
	twice := e.job(acme, "twicejobaaaaaaaaaaaaaaaaaa", false)
	if err := e.m.Archive(ctx, twice); err != nil {
		t.Fatal(err)
	}
	if err := e.fs.Put(ctx, "acme/2026/11/01/twicejobaaaaaaaaaaaaaaaaaa/invoice.xml", strings.NewReader("x"), 1); err != nil {
		t.Fatal(err)
	}
	res, err := e.m.Reconcile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := (retention.ReconcileResult{Recent: 2}); res != want {
		t.Errorf("reconcile: %+v, want %+v", res, want)
	}
	if _, err := e.db.ArchiveOfJob(ctx, acme.ID, j.ID); err != store.ErrNotFound {
		t.Errorf("an archive in the making recorded: %v", err)
	}
	if got := e.keys("acme/2026/11/01/"); len(got) != 1 {
		t.Errorf("a recent second copy deleted: %v", got)
	}
	// The server ends the archiving: its row is its own, with all files.
	if err := e.m.Archive(ctx, j); err != nil {
		t.Fatal(err)
	}
	a, err := e.db.ArchiveOfJob(ctx, acme.ID, j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.Files, retention.Files) {
		t.Errorf("archive files %v", a.Files)
	}
	// Later, the second copy goes.
	noGrace(t)
	if res, err := e.m.Reconcile(ctx); err != nil || res != (retention.ReconcileResult{Duplicates: 1}) {
		t.Errorf("later run: %+v, %v", res, err)
	}
}

// With a shorter grace (the CLI's -grace, while the server is stopped),
// Reconcile records the archives it leaves for later by default.
func TestReconcileAfterShorterGrace(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 10)
	j := e.job(acme, "fresharchaaaaaaaaaaaaaaaaa", true)
	for _, f := range retention.Files {
		if err := e.fs.Put(ctx, "acme/2026/11/04/fresharchaaaaaaaaaaaaaaaaa/"+f, strings.NewReader("x"), 1); err != nil {
			t.Fatal(err)
		}
	}
	if res, err := e.m.Reconcile(ctx); err != nil || res != (retention.ReconcileResult{Recent: 1}) {
		t.Fatalf("reconcile with the default grace: %+v %v", res, err)
	}
	if res, err := e.m.ReconcileAfter(ctx, 0); err != nil || res != (retention.ReconcileResult{Adopted: 1}) {
		t.Fatalf("reconcile without grace: %+v %v", res, err)
	}
	a, err := e.db.ArchiveOfJob(ctx, acme.ID, j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if a.Objects != len(retention.Files) {
		t.Errorf("archive %+v", a)
	}
}

// A key in the form of an archive's whose job id is not one the server
// makes is a stranger's object, not an archive: its job id would go into
// the row, the panels' file names and the export (AJ1).
func TestReconcileTakesOnlyTheServersJobIDs(t *testing.T) {
	noGrace(t)
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 10)
	for _, key := range []string{
		`acme/2026/11/02/a" b/invoice.xml`,
		"acme/2026/11/02/JOBJOBAAAAAAAAAAAAAAAAAAAA/invoice.xml",
		"acme/2026/11/02/short/report.json",
	} {
		if err := e.fs.Put(ctx, key, strings.NewReader("x"), 1); err != nil {
			t.Fatal(err)
		}
	}
	res, err := e.m.Reconcile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := (retention.ReconcileResult{Unknown: 3}); res != want {
		t.Errorf("reconcile: %+v, want %+v", res, want)
	}
	if as, err := e.db.Archives(ctx, acme.ID, 100, 0); err != nil || len(as) != 0 {
		t.Errorf("archives: %v, %v", as, err)
	}
	if got := e.keys("acme/"); len(got) != 3 {
		t.Errorf("objects: %v", got)
	}
}

// Two provider names of one place (here two fs providers without a root,
// both data_dir/archive; likewise the same sftp server and directory with
// two logins) name the same objects: Reconcile took the archive's own
// objects, listed under the other name, for a second copy and deleted
// them, the only copy; Recount counted them twice (AK1).
func TestReconcileKeepsAnArchiveOfTwoNames(t *testing.T) {
	noGrace(t)
	ctx := context.Background()
	dir := t.TempDir()
	db, err := storetest.Open(t, filepath.Join(dir, "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	reg, err := blob.Open(config.Blob{Default: "new", Providers: map[string]config.BlobProvider{
		"new": {Type: "fs"}, "old": {Type: "fs", Root: filepath.Join(dir, "archive")},
	}}, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	m := retention.New(retention.Options{DB: db, Blobs: reg, BufferDir: filepath.Join(dir, "buffer")})
	acme, err := db.CreateTenant(ctx, "acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateTenantAdmin(ctx, acme.ID, store.TenantAdmin{Name: "acme", Enabled: true, RetentionDays: 10}); err != nil {
		t.Fatal(err)
	}
	old, _, _ := reg.Get("old")
	key := "acme/2026/11/02/thejobaaaaaaaaaaaaaaaaaaaa/invoice.xml"
	if err := old.Put(ctx, key, strings.NewReader("<Invoice/>"), 10); err != nil {
		t.Fatal(err)
	}
	a := &store.Archive{TenantID: acme.ID, JobID: "thejobaaaaaaaaaaaaaaaaaaaa", Provider: "old", KeyPrefix: "acme/2026/11/02/thejobaaaaaaaaaaaaaaaaaaaa/",
		Files: []string{"invoice.xml"}, Objects: 1, Size: 10, ExpiresAt: time.Now().Add(time.Hour)}
	if err := db.CreateArchive(ctx, a); err != nil {
		t.Fatal(err)
	}
	res, err := m.Reconcile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res != (retention.ReconcileResult{}) {
		t.Errorf("reconcile: %+v, want nothing", res)
	}
	if _, _, err := old.Get(ctx, key); err != nil {
		t.Fatalf("the archive's only copy: %v", err)
	}
	us, err := m.Recount(ctx)
	if err != nil || len(us) != 1 || us[0].Objects != 1 || us[0].Bytes != 10 {
		t.Errorf("recount: %+v, %v", us, err)
	}
}

// One place as two providers that Open cannot tell apart (one server by
// two host names): each archive is listed under the other name too, with
// the same key, sizes and times. Reconcile leaves it as the archive's own
// objects instead of deleting them as a second copy (AN3); a copy under
// the same key written at another time is still deleted.
func TestReconcileKeepsAnArchiveOfAnUntoldSecondName(t *testing.T) {
	noGrace(t)
	ctx := context.Background()
	dir := t.TempDir()
	db, err := storetest.Open(t, filepath.Join(dir, "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	one, err := blob.NewFS(filepath.Join(dir, "archive"))
	if err != nil {
		t.Fatal(err)
	}
	other, err := blob.NewFS(filepath.Join(dir, "archive"))
	if err != nil {
		t.Fatal(err)
	}
	apart, err := blob.NewFS(filepath.Join(dir, "apart"))
	if err != nil {
		t.Fatal(err)
	}
	reg, err := blob.NewRegistry(map[string]blob.Store{"one": one, "other": other, "apart": apart}, "one")
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	m := retention.New(retention.Options{DB: db, Blobs: reg, BufferDir: filepath.Join(dir, "buffer")})
	acme, err := db.CreateTenant(ctx, "acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateTenantAdmin(ctx, acme.ID, store.TenantAdmin{Name: "acme", Enabled: true, RetentionDays: 10}); err != nil {
		t.Fatal(err)
	}
	prefix := "acme/2026/11/02/thejobaaaaaaaaaaaaaaaaaaaa/"
	if err := one.Put(ctx, prefix+"invoice.xml", strings.NewReader("<Invoice/>"), 10); err != nil {
		t.Fatal(err)
	}
	a := &store.Archive{TenantID: acme.ID, JobID: "thejobaaaaaaaaaaaaaaaaaaaa", Provider: "one", KeyPrefix: prefix,
		Files: []string{"invoice.xml"}, Objects: 1, Size: 10, ExpiresAt: time.Now().Add(time.Hour)}
	if err := db.CreateArchive(ctx, a); err != nil {
		t.Fatal(err)
	}
	// A real second copy under the same key in another place, written
	// at another time.
	if err := apart.Put(ctx, prefix+"invoice.xml", strings.NewReader("<Invoice/>"), 10); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(dir, "apart", filepath.FromSlash(prefix), "invoice.xml"), old, old); err != nil {
		t.Fatal(err)
	}
	res, err := m.Reconcile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := (retention.ReconcileResult{Left: 1, Duplicates: 1}); res != want {
		t.Errorf("reconcile: %+v, want %+v", res, want)
	}
	if _, _, err := one.Get(ctx, prefix+"invoice.xml"); err != nil {
		t.Fatalf("the archive's only copy: %v", err)
	}
	if _, _, err := apart.Get(ctx, prefix+"invoice.xml"); err != blob.ErrNotFound {
		t.Errorf("the second copy: %v, want it deleted", err)
	}
}

// A place under two names of two providers that report the times of
// its objects in different precision: the fs provider to the
// nanosecond, SFTP to the second. The archive listed through the SFTP
// name is still taken for the archive's own objects, not for a second
// copy deleted with the only one.
func TestReconcileKeepsAnArchiveOfAnUntoldSecondNameOfOtherPrecision(t *testing.T) {
	noGrace(t)
	ctx := context.Background()
	dir := t.TempDir()
	db, err := storetest.Open(t, filepath.Join(dir, "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	srv := sftptest.New(t)
	root := filepath.Join(srv.Dir, "archive")
	local, err := blob.NewFS(root)
	if err != nil {
		t.Fatal(err)
	}
	remote, err := blob.NewSFTP(blob.SFTPOptions{Addr: srv.Addr, User: srv.User, Key: srv.ClientKey,
		HostKey: srv.HostKey, Root: filepath.ToSlash(root), Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	reg, err := blob.NewRegistry(map[string]blob.Store{"local": local, "remote": remote}, "local")
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	m := retention.New(retention.Options{DB: db, Blobs: reg, BufferDir: filepath.Join(dir, "buffer")})
	acme, err := db.CreateTenant(ctx, "acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpdateTenantAdmin(ctx, acme.ID, store.TenantAdmin{Name: "acme", Enabled: true, RetentionDays: 10}); err != nil {
		t.Fatal(err)
	}
	prefix := "acme/2026/11/02/thejobaaaaaaaaaaaaaaaaaaaa/"
	for _, f := range []string{"invoice.xml", "report.json"} {
		if err := local.Put(ctx, prefix+f, strings.NewReader("<Invoice/>"), 10); err != nil {
			t.Fatal(err)
		}
		// Written in the middle of a second, as nearly every file is.
		at := time.Now().Add(-time.Hour).Truncate(time.Second).Add(700 * time.Millisecond)
		if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(prefix), f), at, at); err != nil {
			t.Fatal(err)
		}
	}
	a := &store.Archive{TenantID: acme.ID, JobID: "thejobaaaaaaaaaaaaaaaaaaaa", Provider: "local", KeyPrefix: prefix,
		Files: []string{"invoice.xml", "report.json"}, Objects: 2, Size: 20, ExpiresAt: time.Now().Add(time.Hour)}
	if err := db.CreateArchive(ctx, a); err != nil {
		t.Fatal(err)
	}
	res, err := m.Reconcile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := (retention.ReconcileResult{Left: 1}); res != want {
		t.Errorf("reconcile: %+v, want %+v", res, want)
	}
	for _, f := range []string{"invoice.xml", "report.json"} {
		if _, _, err := local.Get(ctx, prefix+f); err != nil {
			t.Fatalf("the archive's only copy of %s: %v", f, err)
		}
	}
}
