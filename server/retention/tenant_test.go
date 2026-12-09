package retention_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/buffer"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/retention"
	"github.com/tim-riep/invocheck/server/store"
)

func TestExportAndDeleteTenant(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 10)
	beta := e.tenant("beta", 10)
	if _, err := e.db.CreateUser(ctx, acme.ID, "ann@acme.test", "secret-hash", store.RoleOwner); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.CreateAPIKey(ctx, acme.ID, "erp", "key-hash", "WXYZ", nil); err != nil {
		t.Fatal(err)
	}
	if err := e.db.SetTenantCallbackSecret(ctx, acme.ID, "callback-secret"); err != nil {
		t.Fatal(err)
	}
	if err := e.db.AddAudit(ctx, &store.AuditEvent{TenantID: acme.ID, Actor: "ann@acme.test", Action: store.AuditLogin}); err != nil {
		t.Fatal(err)
	}
	if err := e.db.AddAudit(ctx, &store.AuditEvent{TenantID: acme.ID, Actor: "admin@platform.test", Action: store.AuditTenantChange, IP: "203.0.113.9", ByAdmin: true}); err != nil {
		t.Fatal(err)
	}
	archived := e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", true)
	if err := e.m.Archive(ctx, archived); err != nil {
		t.Fatal(err)
	}
	e.job(acme, "bbbbbbbbbbbbbbbbbbbbbbbbbb", false) // in the buffer only
	if _, err := e.db.SetHandled(ctx, acme.ID, "bbbbbbbbbbbbbbbbbbbbbbbbbb", "ann@acme.test", "sent back to the supplier"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.AssignJob(ctx, acme.ID, "bbbbbbbbbbbbbbbbbbbbbbbbbb", "ann@acme.test", "ann@acme.test"); err != nil {
		t.Fatal(err)
	}
	other := e.job(beta, "cccccccccccccccccccccccccc", false)
	if err := e.m.Archive(ctx, other); err != nil {
		t.Fatal(err)
	}
	// The report mails, submission links and seller contacts of acme,
	// and those of beta, which acme's export leaves out.
	if _, err := e.db.AddReportMail(ctx, acme.ID, "bbbbbbbbbbbbbbbbbbbbbbbbbb", "m-acme", "billing@supplier.test", "ann@acme.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.AddReportMail(ctx, beta.ID, "cccccccccccccccccccccccccc", "m-other", "billing@other.test", "x@other.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.CreateSubmitLink(ctx, acme.ID, "l-acme", "Supplier Ltd", "link-token-hash", "isub_AB", e.now.Add(24*time.Hour), "ann@acme.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.CreateSubmitLink(ctx, beta.ID, "l-other", "Other Ltd", "link-hash-2", "isub_CD", e.now.Add(24*time.Hour), "x@other.test"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.db.PutSellerContact(ctx, acme.ID, "c-acme", store.SellerContactRow{Name: "Supplier Ltd", Email: "invoices@supplier.test", NoAutoMail: true, Assignee: "ann@acme.test"}, "ann@acme.test"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.db.PutSellerContact(ctx, beta.ID, "c-other", store.SellerContactRow{Name: "Other Ltd", Email: "invoices@other.test", NoAutoMail: false}, "x@other.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.AddComment(ctx, acme.ID, "bbbbbbbbbbbbbbbbbbbbbbbbbb", "k-acme", "ann@acme.test", "asked for a credit note"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.AddComment(ctx, beta.ID, "cccccccccccccccccccccccccc", "k-other", "x@other.test", "beta's comment"); err != nil {
		t.Fatal(err)
	}
	acme, _ = e.db.Tenant(ctx, acme.ID)

	var buf bytes.Buffer
	if err := e.m.Export(ctx, acme, &buf); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range z.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(b)
	}
	for _, name := range []string{
		"README.txt", "tenant.json", "users.json", "api_keys.json", "jobs.json", "archives.json", "audit.json",
		"report_mails.json", "submit_links.json", "seller_contacts.json", "comments.json",
		"buffer/aaaaaaaaaaaaaaaaaaaaaaaaaa/invoice.xml", "buffer/bbbbbbbbbbbbbbbbbbbbbbbbbb/report.json",
		"archive/aaaaaaaaaaaaaaaaaaaaaaaaaa/report.html",
	} {
		if _, ok := files[name]; !ok {
			t.Errorf("export lacks %s; has %v", name, keysOf(files))
		}
	}
	if files["archive/aaaaaaaaaaaaaaaaaaaaaaaaaa/invoice.xml"] != "<Invoice/>" {
		t.Errorf("archived invoice: %q", files["archive/aaaaaaaaaaaaaaaaaaaaaaaaaa/invoice.xml"])
	}
	if !strings.Contains(files["users.json"], "ann@acme.test") || !strings.Contains(files["audit.json"], `"login"`) || !strings.Contains(files["audit.json"], "admin@platform.test") ||
		!strings.Contains(files["api_keys.json"], "WXYZ") || !strings.Contains(files["jobs.json"], "bbbbbbbbbbbbbbbbbbbbbbbbbb") || !strings.Contains(files["jobs.json"], "sent back to the supplier") ||
		!strings.Contains(files["jobs.json"], `"assigned_to": "ann@acme.test"`) {
		t.Errorf("rows: %v", files)
	}
	if !strings.Contains(files["report_mails.json"], "billing@supplier.test") || !strings.Contains(files["submit_links.json"], "isub_AB") ||
		!strings.Contains(files["seller_contacts.json"], "invoices@supplier.test") || !strings.Contains(files["seller_contacts.json"], `"auto_mail": false`) ||
		!strings.Contains(files["seller_contacts.json"], `"assignee": "ann@acme.test"`) || !strings.Contains(files["comments.json"], "asked for a credit note") {
		t.Errorf("report mails, links or contacts: %v", files)
	}
	all := strings.Join(slices.Collect(func(yield func(string) bool) {
		for _, v := range files {
			if !yield(v) {
				return
			}
		}
	}), "\n")
	for _, secret := range []string{"secret-hash", "key-hash", "callback-secret", "cccccccccccccccccccccccccc", "beta", "203.0.113.9",
		"link-token-hash", "other.test", "Other Ltd"} {
		if strings.Contains(all, secret) {
			t.Errorf("the export holds %q", secret)
		}
	}

	if err := e.m.DeleteTenant(ctx, acme); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.TenantBySlug(ctx, "acme"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("tenant left: %v", err)
	}
	if ks := e.keys("acme/"); len(ks) != 0 {
		t.Errorf("objects left: %v", ks)
	}
	if ks := e.keys("beta/"); len(ks) != 2 {
		t.Errorf("beta's objects: %v", ks)
	}
	if _, err := os.Stat(filepath.Join(e.buffer, "acme")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("buffer left: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.buffer, "beta", "cccccccccccccccccccccccccc")); err != nil {
		t.Errorf("beta's buffer: %v", err)
	}
	if es, _ := e.db.AuditEvents(ctx, store.AuditFilter{AllTenants: true}); len(es) != 0 {
		t.Errorf("audit left: %+v", es)
	}
}

func keysOf(m map[string]string) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

// stallWriter signals its first write and blocks until release closes.
type stallWriter struct {
	started chan struct{}
	release chan struct{}
	once    bool
}

func (w *stallWriter) Write(b []byte) (int, error) {
	if !w.once {
		w.once = true
		close(w.started)
	}
	<-w.release
	return len(b), nil
}

// An export of a tenant runs once at a time, and at most MaxExports run:
// each copies a tenant's whole archive to the disk, and an owner who
// pressed the button again and again started a copy each time.
func TestExportOneAtATime(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 10)
	beta := e.tenant("beta", 10)
	gamma := e.tenant("gamma", 10)
	release := make(chan struct{})
	var done []chan error
	stall := func(tn *store.Tenant) {
		w := &stallWriter{started: make(chan struct{}), release: release}
		ch := make(chan error, 1)
		go func() { ch <- e.m.Export(ctx, tn, w) }()
		select {
		case <-w.started:
		case err := <-ch:
			t.Fatalf("export of %s ended early: %v", tn.Slug, err)
		}
		done = append(done, ch)
	}
	stall(acme)
	if err := e.m.Export(ctx, acme, io.Discard); !errors.Is(err, retention.ErrExportBusy) {
		t.Fatalf("second export of acme: %v", err)
	}
	stall(beta)
	if retention.MaxExports == 2 {
		if err := e.m.Export(ctx, gamma, io.Discard); !errors.Is(err, retention.ErrExportBusy) {
			t.Fatalf("a third export at once: %v", err)
		}
	}
	close(release)
	for _, ch := range done {
		if err := <-ch; err != nil {
			t.Fatal(err)
		}
	}
	if err := e.m.Export(ctx, acme, io.Discard); err != nil {
		t.Fatalf("export of acme after the first: %v", err)
	}
	if err := e.m.Export(ctx, gamma, io.Discard); err != nil {
		t.Fatalf("export of gamma: %v", err)
	}
}

// listHook runs during its first List, as a check might be recorded
// while a deletion works through the providers.
type listHook struct {
	blob.Store
	hook func()
}

func (s *listHook) List(ctx context.Context, prefix string) iter.Seq2[blob.Object, error] {
	if s.hook != nil {
		s.hook()
		s.hook = nil
	}
	return s.Store.List(ctx, prefix)
}

// A check recorded while the deletion runs (its request authorised
// before the tenant was disabled) left its files in the buffer without a
// row; a new tenant given the slug exported them.
func TestDeleteTenantRemovesLateBufferFiles(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 0)
	e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	hooked := &listHook{Store: e.fs, hook: func() { e.job(acme, "bbbbbbbbbbbbbbbbbbbbbbbbbb", false) }}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": hooked}, "default")
	m := retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer})
	if err := m.DeleteTenant(ctx, acme); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(e.buffer, "acme")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("buffer left: %v", err)
	}
	acme2 := e.tenant("acme", 0)
	var buf bytes.Buffer
	if err := m.Export(ctx, acme2, &buf); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "buffer/") {
			t.Errorf("the new acme's export holds the old acme's %s", f.Name)
		}
	}
}

// An export reads its rows a page at a time; every job, archive and
// entry of the audit log is in it once, also across the pages and with
// jobs created in the same second.
func TestExportPages(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 10)
	const jobs, archived, entries = 1105, 520, 1010
	id := func(i int) string {
		b := []byte(strings.Repeat("a", 26))
		for k := 25; i > 0; k-- {
			b[k] = byte('a' + i%26)
			i /= 26
		}
		return string(b)
	}
	for i := range jobs {
		j := e.job(acme, id(i), false)
		if i < archived {
			if err := e.m.Archive(ctx, j); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := range entries {
		if err := e.db.AddAudit(ctx, &store.AuditEvent{TenantID: acme.ID, Actor: "ann@acme.test", Action: store.AuditLogin, Detail: strconv.Itoa(i)}); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := e.m.Export(ctx, acme, &buf); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	read := func(name string, v any) {
		t.Helper()
		rc, err := z.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		if err := json.NewDecoder(rc).Decode(v); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var js []struct{ ID string }
	read("jobs.json", &js)
	var as []struct {
		JobID string `json:"job_id"`
	}
	read("archives.json", &as)
	var au []struct{ Detail string }
	read("audit.json", &au)
	distinct := func(n int, key func(int) string) int {
		m := map[string]bool{}
		for i := range n {
			m[key(i)] = true
		}
		return len(m)
	}
	if len(js) != jobs || distinct(len(js), func(i int) string { return js[i].ID }) != jobs {
		t.Errorf("jobs.json: %d jobs", len(js))
	}
	if len(as) != archived || distinct(len(as), func(i int) string { return as[i].JobID }) != archived {
		t.Errorf("archives.json: %d archives", len(as))
	}
	if len(au) != entries || distinct(len(au), func(i int) string { return au[i].Detail }) != entries {
		t.Errorf("audit.json: %d entries", len(au))
	}
	n := 0
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "archive/") {
			n++
		}
	}
	if n != 2*archived {
		t.Errorf("%d archived files, want %d", n, 2*archived)
	}

	// Files gone from the provider are listed in missing.txt, up to
	// a bound.
	for _, k := range e.keys("acme/") {
		if err := e.fs.Delete(ctx, k); err != nil {
			t.Fatal(err)
		}
	}
	buf.Reset()
	if err := e.m.Export(ctx, acme, &buf); err != nil {
		t.Fatal(err)
	}
	if z, err = zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len())); err != nil {
		t.Fatal(err)
	}
	rc, err := z.Open("missing.txt")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) != 1001 || lines[1000] != fmt.Sprintf("and %d more", 2*archived-1000) {
		t.Errorf("missing.txt: %d lines, last %q", len(lines), lines[len(lines)-1])
	}

	// An empty list is still an array. Files in the tenant's buffer
	// without a job (of an earlier tenant of the slug, after a restore)
	// are not the tenant's.
	beta := e.tenant("beta", 10)
	orphan := filepath.Join(e.buffer, "beta", id(5000))
	os.MkdirAll(orphan, 0o700)
	os.WriteFile(filepath.Join(orphan, "invoice.xml"), []byte("<Invoice/>"), 0o600)
	buf.Reset()
	if err := e.m.Export(ctx, beta, &buf); err != nil {
		t.Fatal(err)
	}
	if z, err = zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len())); err != nil {
		t.Fatal(err)
	}
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "buffer/") {
			t.Errorf("beta's export holds %s", f.Name)
		}
	}
	js = nil
	read("jobs.json", &js)
	if js == nil || len(js) != 0 {
		t.Errorf("empty jobs.json: %v", js)
	}
}

// The temporary file of an export that a crash left in the data
// directory is removed at the next start; other files stay.
func TestStartRemovesStaleExports(t *testing.T) {
	e := setup(t)
	dir := e.m.TempDir()
	stale := filepath.Join(dir, "export-123.zip.tmp")
	other := filepath.Join(dir, "export-notes.txt")
	for _, f := range []string{stale, other} {
		if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.m.Start(ctx)
	cancel()
	e.m.Wait()
	if _, err := os.Stat(stale); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stale export: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("other file: %v", err)
	}
}

// A tenant whose slug names the directory another provider's place lies
// in, inside an outer provider's, is not deleted, nothing changed: below
// its slug in the outer provider are the inner one's objects of every
// tenant (AM2).
func TestDeleteTenantRefusedOverAnInnerPlace(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := storetest.Open(t, filepath.Join(dir, "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	reg, err := blob.Open(config.Blob{Default: "outer", Providers: map[string]config.BlobProvider{
		"outer": {Type: "fs", Root: filepath.Join(dir, "archive")},
		"inner": {Type: "fs", Root: filepath.Join(dir, "archive", "acme", "inner")},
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
	beta, err := db.CreateTenant(ctx, "beta", "beta")
	if err != nil {
		t.Fatal(err)
	}
	inner, _, _ := reg.Get("inner")
	key := "beta/2026/11/02/thejobaaaaaaaaaaaaaaaaaaaa/invoice.xml"
	if err := inner.Put(ctx, key, strings.NewReader("<Invoice/>"), 10); err != nil {
		t.Fatal(err)
	}
	err = m.DeleteTenant(ctx, acme)
	if !errors.Is(err, retention.ErrShadowed) || !strings.Contains(err.Error(), `"inner"`) {
		t.Fatalf("delete: %v; want ErrShadowed naming the inner provider", err)
	}
	if got, err := db.Tenant(ctx, acme.ID); err != nil || !got.Enabled {
		t.Errorf("acme: %+v, %v; want it enabled, nothing changed", got, err)
	}
	if rc, _, err := inner.Get(ctx, key); err != nil {
		t.Errorf("beta's object in the inner provider: %v", err)
	} else {
		rc.Close()
	}
	// Another tenant is deleted as ever.
	if err := m.DeleteTenant(ctx, beta); err != nil {
		t.Fatal(err)
	}
}

// With an fs provider rooted at the data directory, the tenant "buffer"
// is not deleted: below its slug is every tenant's buffer (AM2).
func TestDeleteTenantRefusedOverTheBuffer(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := storetest.Open(t, filepath.Join(dir, "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	reg, err := blob.Open(config.Blob{Default: "data", Providers: map[string]config.BlobProvider{
		"data": {Type: "fs", Root: dir},
	}}, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	buf := filepath.Join(dir, "buffer")
	m := retention.New(retention.Options{DB: db, Blobs: reg, BufferDir: buf})
	tn, err := db.CreateTenant(ctx, "buffer", "buffer")
	if err != nil {
		t.Fatal(err)
	}
	job := filepath.Join(buf, "acme", "thejobaaaaaaaaaaaaaaaaaaaa", "invoice.xml")
	if err := os.MkdirAll(filepath.Dir(job), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(job, []byte("<Invoice/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteTenant(ctx, tn); !errors.Is(err, retention.ErrShadowed) {
		t.Fatalf("delete: %v; want ErrShadowed", err)
	}
	if _, err := os.Stat(job); err != nil {
		t.Errorf("acme's buffer: %v", err)
	}
}

// Two gateways on one database: a tenant's export slot taken on one is
// busy on the other until it is released, or until its lease ran out
// (the gateway died while it wrote the export).
func TestExportSlotAcrossGateways(t *testing.T) {
	e := setup(t)
	acme := e.tenant("acme", 10)
	beta := e.tenant("beta", 10)
	other := retention.New(retention.Options{DB: e.db, BufferDir: e.buffer})
	release, err := e.m.BeginExport(acme.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.BeginExport(acme.ID); !errors.Is(err, retention.ErrExportBusy) {
		t.Fatalf("acme's export on the other gateway: %v", err)
	}
	releaseBeta, err := other.BeginExport(beta.ID)
	if err != nil {
		t.Fatalf("beta's export on the other gateway: %v", err)
	}
	releaseBeta()
	release()
	release2, err := other.BeginExport(acme.ID)
	if err != nil {
		t.Fatalf("acme's export after the release: %v", err)
	}
	// The other gateway dies holding the slot: it is free once the lease
	// ran out.
	_ = release2
	if _, err := e.m.BeginExport(acme.ID); !errors.Is(err, retention.ErrExportBusy) {
		t.Fatalf("acme's export under the other's lease: %v", err)
	}
	e.now = e.now.Add(retention.ExportLease + time.Second)
	release3, err := e.m.BeginExport(acme.ID)
	if err != nil {
		t.Fatalf("acme's export after the lease ran out: %v", err)
	}
	release3()
	// A released export leaves no lease row behind (one a tenant ever
	// exported otherwise).
	ls, err := e.db.Leases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n := countExportLeases(ls); n != 0 {
		t.Fatalf("%d export leases after the releases: %+v", n, ls)
	}
}

func countExportLeases(ls []store.Lease) int {
	n := 0
	for _, l := range ls {
		if strings.HasPrefix(l.Name, "export:") {
			n++
		}
	}
	return n
}

// failSecondList is a buffer's store whose second listing runs hook and
// fails: the pass over the buffer after a tenant's rows are deleted.
type failSecondList struct {
	blob.Store
	lists int
	hook  func()
}

var errListFailed = errors.New("the buffer's provider is out of reach")

func (s *failSecondList) List(ctx context.Context, prefix string) iter.Seq2[blob.Object, error] {
	if s.lists++; s.lists == 2 {
		s.hook()
		return func(yield func(blob.Object, error) bool) { yield(blob.Object{}, errListFailed) }
	}
	return s.Store.List(ctx, prefix)
}

// A pass after a tenant's rows are deleted that fails does not skip the
// other (the objects a late archiving left still go), and the error says
// the tenant is gone (ErrLeftovers), so its deletion is recorded: the
// buffer's failure returned before the objects' pass, as a plain error
// the panel and the CLI took for a deletion that did not happen.
func TestDeleteTenantLeftovers(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 0)
	e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	fs, err := blob.NewFS(e.buffer)
	if err != nil {
		t.Fatal(err)
	}
	late := "acme/late/report.json"
	bs := &failSecondList{Store: fs, hook: func() {
		if err := e.fs.Put(ctx, late, strings.NewReader("{}"), 2); err != nil {
			t.Fatal(err)
		}
	}}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": e.fs}, "default")
	m := retention.New(retention.Options{DB: e.db, Blobs: reg, Buffer: buffer.New(bs, nil)})
	err = m.DeleteTenant(ctx, acme)
	if !errors.Is(err, retention.ErrLeftovers) || !errors.Is(err, errListFailed) {
		t.Fatalf("deletion with the buffer failing after the rows: %v, want ErrLeftovers", err)
	}
	if _, err := e.db.TenantBySlug(ctx, "acme"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the tenant's rows: %v, want deleted", err)
	}
	if _, _, err := e.fs.Get(ctx, late); !errors.Is(err, blob.ErrNotFound) {
		t.Errorf("the late object: %v, want deleted by the pass after the buffer's", err)
	}
}

// A provider failing past the tenant's rows does not keep the providers
// after it from being cleared of the objects a late archiving left: the
// deletion cannot be run again, and they stayed (review BF1).
func TestDeleteTenantLeftoversOtherProviders(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 0)
	dir := t.TempDir()
	fa, err := blob.NewFS(filepath.Join(dir, "a"))
	if err != nil {
		t.Fatal(err)
	}
	fb, err := blob.NewFS(filepath.Join(dir, "b"))
	if err != nil {
		t.Fatal(err)
	}
	late := "acme/late/report.json"
	a := &failSecondList{Store: fa, hook: func() {
		if err := fb.Put(ctx, late, strings.NewReader("{}"), 2); err != nil {
			t.Fatal(err)
		}
	}}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"a": a, "b": fb}, "a")
	m := retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer})
	err = m.DeleteTenant(ctx, acme)
	if !errors.Is(err, retention.ErrLeftovers) || !errors.Is(err, errListFailed) {
		t.Fatalf("deletion with provider a failing after the rows: %v, want ErrLeftovers", err)
	}
	if _, _, err := fb.Get(ctx, late); !errors.Is(err, blob.ErrNotFound) {
		t.Errorf("the late object in provider b: %v, want deleted", err)
	}
}
