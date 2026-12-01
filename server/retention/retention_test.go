package retention_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/retention"
	"github.com/tim-riep/invocheck/server/store"
)

type env struct {
	t      *testing.T
	db     *store.DB
	m      *retention.Manager
	fs     *blob.FS
	buffer string
	now    time.Time
}

func setup(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	db, err := storetest.Open(t, filepath.Join(dir, "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	e := &env{t: t, db: db, buffer: filepath.Join(dir, "buffer"), now: time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)}
	db.Now = func() time.Time { return e.now }
	if e.fs, err = blob.NewFS(filepath.Join(dir, "archive")); err != nil {
		t.Fatal(err)
	}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": e.fs}, "default")
	t.Cleanup(func() { reg.Close() })
	e.m = retention.New(retention.Options{DB: db, Blobs: reg, BufferDir: e.buffer})
	return e
}

func (e *env) tenant(slug string, days int) *store.Tenant {
	ctx := context.Background()
	t, err := e.db.CreateTenant(ctx, slug, slug)
	if err != nil {
		e.t.Fatal(err)
	}
	e.setDays(t, days)
	return t
}

func (e *env) setDays(t *store.Tenant, days int) {
	if err := e.db.UpdateTenantAdmin(context.Background(), t.ID, store.TenantAdmin{Name: t.Name, Enabled: true, RetentionDays: days}); err != nil {
		e.t.Fatal(err)
	}
}

// job records a done job with its files in the buffer.
func (e *env) job(t *store.Tenant, id string, html bool) *store.Job {
	e.t.Helper()
	files := map[string]string{"invoice.xml": "<Invoice/>", "report.json": `{"valid":true}`}
	if html {
		files["report.html"] = "<html></html>"
	}
	dir := filepath.Join(e.buffer, t.Slug, id)
	os.MkdirAll(dir, 0o700)
	for n, b := range files {
		os.WriteFile(filepath.Join(dir, n), []byte(b), 0o600)
	}
	j := &store.Job{ID: id, TenantID: t.ID, TenantSlug: t.Slug, Mode: store.ModeSync, State: store.StateDone,
		ExpiresAt: e.now.Add(time.Hour), InputName: "in.xml", Summary: store.Summary{Verdict: "valid"}}
	if err := e.db.CreateJob(context.Background(), j); err != nil {
		e.t.Fatal(err)
	}
	return j
}

func (e *env) keys(prefix string) []string {
	var ks []string
	for o, err := range e.fs.List(context.Background(), prefix) {
		if err != nil {
			e.t.Fatal(err)
		}
		ks = append(ks, o.Key)
	}
	return ks
}

func (e *env) usage(slug string) store.Usage {
	us, err := e.db.Usages(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	for _, u := range us {
		if u.TenantSlug == slug {
			return u
		}
	}
	e.t.Fatalf("no usage of %s", slug)
	return store.Usage{}
}

func TestArchiveKeysAndExpiry(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 10)
	j := e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", true)
	if err := e.m.Archive(ctx, j); err != nil {
		t.Fatal(err)
	}
	// Twice is once.
	if err := e.m.Archive(ctx, j); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"acme/2026/11/04/aaaaaaaaaaaaaaaaaaaaaaaaaa/invoice.xml",
		"acme/2026/11/04/aaaaaaaaaaaaaaaaaaaaaaaaaa/report.html",
		"acme/2026/11/04/aaaaaaaaaaaaaaaaaaaaaaaaaa/report.json",
	}
	if got := e.keys(""); len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("keys %v", got)
	}
	as, _ := e.db.Archives(ctx, acme.ID, 10, 0)
	if len(as) != 1 || as[0].Size != int64(len("<Invoice/>")+len(`{"valid":true}`)+len("<html></html>")) ||
		as[0].Objects != 3 || as[0].Verdict != "valid" || !as[0].ExpiresAt.Equal(e.now.Add(240*time.Hour)) {
		t.Fatalf("archive %+v", as)
	}
	u := e.usage("acme")
	if u.Bytes != as[0].Size || u.Objects != 3 {
		t.Fatalf("usage %+v", u)
	}
	// Not due yet.
	if res, err := e.m.SweepNow(ctx); err != nil || res.Deleted != 0 {
		t.Fatalf("sweep %+v %v", res, err)
	}
	e.now = e.now.Add(241 * time.Hour)
	if res, err := e.m.SweepNow(ctx); err != nil || res.Deleted != 1 {
		t.Fatalf("sweep %+v %v", res, err)
	}
	if got := e.keys(""); len(got) != 0 {
		t.Fatalf("keys after expiry %v", got)
	}
	if u := e.usage("acme"); u.Bytes != 0 || u.Objects != 0 || u.Archives != 0 {
		t.Fatalf("usage after expiry %+v", u)
	}
	// The job is not archived again by the sweep (it finished longer
	// ago than the retention).
	if res, _ := e.m.SweepNow(ctx); res.Archived != 0 {
		t.Fatalf("re-archived %+v", res)
	}
}

func TestRetentionOffArchivesNothing(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 0)
	j := e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	if err := e.m.Archive(ctx, j); err != nil {
		t.Fatal(err)
	}
	if res, _ := e.m.SweepNow(ctx); res.Archived != 0 || len(e.keys("")) != 0 {
		t.Fatalf("archived with retention off: %+v", res)
	}
}

func TestSwitchOffKeepsAndShorterShortens(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 30)
	beta := e.tenant("beta", 30)
	e.m.Archive(ctx, e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false))
	e.m.Archive(ctx, e.job(beta, "bbbbbbbbbbbbbbbbbbbbbbbbbb", false))
	e.setDays(acme, 0) // off: kept until the date
	e.setDays(beta, 5) // shorter: shortened
	e.now = e.now.Add(6 * 24 * time.Hour)
	res, err := e.m.SweepNow(ctx)
	if err != nil || res.Shortened != 1 || res.Deleted != 1 {
		t.Fatalf("sweep %+v %v", res, err)
	}
	if got := e.keys("beta/"); len(got) != 0 {
		t.Fatalf("beta kept %v", got)
	}
	if got := e.keys("acme/"); len(got) != 2 {
		t.Fatalf("acme lost its archive: %v", got)
	}
	e.now = e.now.Add(25 * 24 * time.Hour)
	if res, _ := e.m.SweepNow(ctx); res.Deleted != 1 || len(e.keys("")) != 0 {
		t.Fatalf("acme not deleted at its date: %+v", res)
	}
}

func TestSweepArchivesMissedJobs(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 3)
	e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	res, err := e.m.SweepNow(ctx)
	if err != nil || res.Archived != 1 || len(e.keys("acme/")) != 2 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestOpenIsTenantScoped(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 3)
	beta := e.tenant("beta", 3)
	e.m.Archive(ctx, e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false))
	as, _ := e.db.Archives(ctx, acme.ID, 1, 0)
	rc, n, _, err := e.m.Open(ctx, acme.ID, as[0].ID, "invoice.xml")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if string(b) != "<Invoice/>" || n != int64(len(b)) {
		t.Fatalf("%q %d", b, n)
	}
	if _, _, _, err := e.m.Open(ctx, beta.ID, as[0].ID, "invoice.xml"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("beta opened acme's archive: %v", err)
	}
	for _, f := range []string{"report.html", "../../beta/x", "main.db"} {
		if _, _, _, err := e.m.Open(ctx, acme.ID, as[0].ID, f); !errors.Is(err, retention.ErrNoFile) {
			t.Fatalf("Open %q: %v", f, err)
		}
	}
	// Past its expiry, before the sweep has deleted it, it is gone.
	e.now = as[0].ExpiresAt
	if _, _, _, err := e.m.Open(ctx, acme.ID, as[0].ID, "invoice.xml"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("an expired archive opened: %v", err)
	}
}

func TestRecount(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 3)
	beta := e.tenant("beta", 3)
	e.m.Archive(ctx, e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", true))
	e.m.Archive(ctx, e.job(beta, "bbbbbbbbbbbbbbbbbbbbbbbbbb", false))
	want := map[string]store.Usage{"acme": e.usage("acme"), "beta": e.usage("beta")}
	// Drift: an object the database does not know, and a wrong count.
	e.fs.Put(ctx, "acme/stray", strings.NewReader("12345"), 5)
	e.db.SetUsage(ctx, beta.ID, 999, 9)
	us, err := e.m.Recount(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range us {
		w := want[u.TenantSlug]
		if u.TenantSlug == "acme" {
			w.Bytes += 5
			w.Objects++
		}
		if u.Bytes != w.Bytes || u.Objects != w.Objects {
			t.Errorf("%s: recount %d/%d, want %d/%d", u.TenantSlug, u.Bytes, u.Objects, w.Bytes, w.Objects)
		}
	}
}

func TestBackground(t *testing.T) {
	e := setup(t)
	acme := e.tenant("acme", 3)
	ctx, cancel := context.WithCancel(context.Background())
	e.m.Start(ctx)
	e.m.Enqueue(e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false))
	deadline := time.Now().Add(5 * time.Second)
	for len(e.keys("acme/")) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	e.m.Wait()
	if got := e.keys("acme/"); len(got) != 2 {
		t.Fatalf("keys %v", got)
	}
}

// downStore is a provider whose Put fails, counting the attempts.
type downStore struct {
	blob.Store
	puts int
}

func (d *downStore) Put(context.Context, string, io.Reader, int64) error {
	d.puts++
	return errors.New("connection refused")
}

// A provider that fails is tried once per sweep, not for each of its
// jobs, and does not keep the jobs of another provider from being
// archived; once it is back, the next sweep archives its jobs.
func TestSweepSkipsAProviderThatFailed(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	down := &downStore{Store: e.fs}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": e.fs, "remote": down}, "default")
	e.m = retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer})
	acme, beta := e.tenant("acme", 3), e.tenant("beta", 3)
	if err := e.db.UpdateTenantAdmin(ctx, beta.ID, store.TenantAdmin{Name: "beta", Enabled: true, RetentionDays: 3, BlobProvider: "remote"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"bbbbbbbbbbbbbbbbbbbbbbbbb1", "bbbbbbbbbbbbbbbbbbbbbbbbb2", "bbbbbbbbbbbbbbbbbbbbbbbbb3"} {
		e.job(beta, id, false)
	}
	e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	res, err := e.m.SweepNow(ctx)
	var pe *retention.ProviderError
	if !errors.As(err, &pe) || pe.Provider != "remote" {
		t.Fatalf("error %v", err)
	}
	if res.Archived != 1 || down.puts != 1 {
		t.Fatalf("archived %d, puts on the failed provider %d: want 1 and 1", res.Archived, down.puts)
	}
	// The provider is back.
	reg2, _ := blob.NewRegistry(map[string]blob.Store{"default": e.fs, "remote": e.fs}, "default")
	e.m = retention.New(retention.Options{DB: e.db, Blobs: reg2, BufferDir: e.buffer})
	if res, err := e.m.SweepNow(ctx); err != nil || res.Archived != 3 {
		t.Fatalf("after the provider is back: %+v %v", res, err)
	}
}

// stallStore is a provider whose first Put waits for release and then
// fails, as a transfer cut off by the network.
type stallStore struct {
	blob.Store
	once             sync.Once
	stalled, release chan struct{}
}

func (s *stallStore) Put(ctx context.Context, key string, r io.Reader, size int64) error {
	first := false
	s.once.Do(func() { first = true })
	if first {
		close(s.stalled)
		<-s.release
		return errors.New("connection reset")
	}
	return s.Store.Put(ctx, key, r, size)
}

// A job archived in the background while the sweep comes along is
// archived by one of them: the sweep does not archive it a second time,
// so the background's failure cannot delete the objects of an archive
// the sweep recorded.
func TestArchiveAndSweepOfOneJob(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	st := &stallStore{Store: e.fs, stalled: make(chan struct{}), release: make(chan struct{})}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": st}, "default")
	e.m = retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer})
	acme := e.tenant("acme", 3)
	j := e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	done := make(chan error, 1)
	go func() { done <- e.m.Archive(ctx, j) }()
	<-st.stalled
	res, err := e.m.SweepNow(ctx)
	if err != nil || res.Archived != 0 {
		t.Fatalf("sweep during the archiving: %+v %v", res, err)
	}
	close(st.release)
	if err := <-done; err == nil {
		t.Fatal("the stalled archiving did not fail")
	}
	check := func() {
		t.Helper()
		a, err := e.db.ArchiveOfJob(ctx, acme.ID, j.ID)
		if errors.Is(err, store.ErrNotFound) {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range a.Files {
			if rc, _, err := e.fs.Get(ctx, a.KeyPrefix+f); err != nil {
				t.Errorf("archive recorded, but %s is gone: %v", f, err)
			} else {
				rc.Close()
			}
		}
	}
	check()
	// The next sweep archives it.
	if res, err := e.m.SweepNow(ctx); err != nil || res.Archived != 1 {
		t.Fatalf("next sweep: %+v %v", res, err)
	}
	check()
	if _, err := e.db.ArchiveOfJob(ctx, acme.ID, j.ID); err != nil {
		t.Fatal(err)
	}
}

// failDeleteStore is a provider that can no longer list or delete.
type failDeleteStore struct {
	blob.Store
	calls int
}

func (d *failDeleteStore) List(ctx context.Context, prefix string) iter.Seq2[blob.Object, error] {
	return func(yield func(blob.Object, error) bool) {
		d.calls++
		yield(blob.Object{}, errors.New("connection refused"))
	}
}

func (d *failDeleteStore) Delete(context.Context, string) error {
	d.calls++
	return errors.New("connection refused")
}

// Expired archives of a provider that fails do not keep the expired
// archives of another provider, due later, from being deleted, however
// many there are; the failed provider is tried once per sweep.
func TestSweepDeletesPastAProviderThatFailed(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	down := &failDeleteStore{Store: e.fs}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": e.fs, "remote": down}, "default")
	e.m = retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer})
	acme, beta := e.tenant("acme", 3), e.tenant("beta", 3)
	for i := range 150 {
		a := &store.Archive{TenantID: beta.ID, JobID: fmt.Sprintf("b%025d", i), Provider: "remote",
			KeyPrefix: fmt.Sprintf("beta/2026/11/04/b%025d/", i), Files: []string{"invoice.xml"}, Objects: 1, Size: 1,
			CreatedAt: e.now, ExpiresAt: e.now.Add(time.Hour)}
		if err := e.db.CreateArchive(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	j := e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	if err := e.m.Archive(ctx, j); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(4 * 24 * time.Hour)
	res, err := e.m.SweepNow(ctx)
	if err == nil {
		t.Fatal("no error of the failed provider")
	}
	if res.Deleted != 1 || len(e.keys("acme/")) != 0 {
		t.Fatalf("deleted %d, acme keeps %v", res.Deleted, e.keys("acme/"))
	}
	if down.calls != 1 {
		t.Fatalf("%d calls to the failed provider, want 1", down.calls)
	}
}

// Done jobs of a provider that fails, more than one page of them, do not
// keep the missed jobs of other providers from being archived by the
// sweep.
func TestSweepArchivesPastAProviderThatFailed(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	down := &downStore{Store: e.fs}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": e.fs, "remote": down}, "default")
	e.m = retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer})
	acme, beta := e.tenant("acme", 3), e.tenant("beta", 3)
	if err := e.db.UpdateTenantAdmin(ctx, beta.ID, store.TenantAdmin{Name: "beta", Enabled: true, RetentionDays: 3, BlobProvider: "remote"}); err != nil {
		t.Fatal(err)
	}
	for i := range 1001 {
		e.job(beta, fmt.Sprintf("b%025d", i), false)
	}
	e.now = e.now.Add(time.Minute)
	e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	res, err := e.m.SweepNow(ctx)
	if err == nil {
		t.Fatal("no error of the failed provider")
	}
	if res.Archived != 1 || len(e.keys("acme/")) != 2 || down.puts != 1 {
		t.Fatalf("archived %d, acme has %v, %d puts on the failed provider", res.Archived, e.keys("acme/"), down.puts)
	}
}

// A done job of a tenant with retention on keeps its files in the buffer
// past its expiry until it is archived, so a provider that is down for
// longer than the buffer TTL loses nothing; a job older than the
// retention, or of a tenant without, expires as before.
func TestBufferKeepsJobsUntilArchived(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme, beta := e.tenant("acme", 3), e.tenant("beta", 0)
	j := e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	e.job(beta, "bbbbbbbbbbbbbbbbbbbbbbbbbb", false)
	e.now = e.now.Add(2 * time.Hour)
	expired, err := e.db.ExpireJobs(ctx, 100)
	if err != nil || len(expired) != 1 || expired[0].TenantID != beta.ID {
		t.Fatalf("expired %v %v: want beta's job only", expired, err)
	}
	if err := e.m.Archive(ctx, j); err != nil {
		t.Fatal(err)
	}
	if expired, err := e.db.ExpireJobs(ctx, 100); err != nil || len(expired) != 1 || expired[0].ID != j.ID {
		t.Fatalf("after the archive: %v %v", expired, err)
	}
	// Never archived: kept for the retention, not longer.
	k := e.job(acme, "cccccccccccccccccccccccccc", false)
	e.now = e.now.Add(2 * time.Hour)
	if expired, _ := e.db.ExpireJobs(ctx, 100); len(expired) != 0 {
		t.Fatalf("expired %v before the retention", expired)
	}
	e.now = e.now.Add(3 * 24 * time.Hour)
	if expired, _ := e.db.ExpireJobs(ctx, 100); len(expired) != 1 || expired[0].ID != k.ID {
		t.Fatalf("expired %v after the retention", expired)
	}
}

// stallListStore is a provider whose first List takes its listing and
// then waits for release before it hands it out, as a slow listing of a
// large bucket.
type stallListStore struct {
	blob.Store
	once             sync.Once
	stalled, release chan struct{}
}

func (s *stallListStore) List(ctx context.Context, prefix string) iter.Seq2[blob.Object, error] {
	first := false
	s.once.Do(func() { first = true })
	if !first {
		return s.Store.List(ctx, prefix)
	}
	return func(yield func(blob.Object, error) bool) {
		type item struct {
			o   blob.Object
			err error
		}
		var items []item
		for o, err := range s.Store.List(ctx, prefix) {
			items = append(items, item{o, err})
		}
		close(s.stalled)
		<-s.release
		for _, x := range items {
			if !yield(x.o, x.err) {
				return
			}
		}
	}
}

// An archive made in the background while a recount lists the tenant's
// objects is in the usage afterwards: the recount does not set the usage
// to a listing taken before the archive's objects were put, after the
// archive has added them.
func TestArchiveDuringRecount(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	st := &stallListStore{Store: e.fs, stalled: make(chan struct{}), release: make(chan struct{})}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": st}, "default")
	e.m = retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer})
	acme := e.tenant("acme", 3)
	j := e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", true)
	recounted := make(chan error, 1)
	go func() {
		_, err := e.m.Recount(ctx)
		recounted <- err
	}()
	<-st.stalled
	archived := make(chan error, 1)
	go func() { archived <- e.m.Archive(ctx, j) }()
	select {
	case err := <-archived:
		// Without the lock the archive is done before the listing.
		archived <- err
	case <-time.After(100 * time.Millisecond):
	}
	close(st.release)
	if err := <-recounted; err != nil {
		t.Fatal(err)
	}
	if err := <-archived; err != nil {
		t.Fatal(err)
	}
	var bytes, objects int64
	for o, err := range e.fs.List(ctx, "acme/") {
		if err != nil {
			t.Fatal(err)
		}
		bytes += o.Size
		objects++
	}
	if objects != 3 {
		t.Fatalf("%d objects archived, want 3", objects)
	}
	if u := e.usage("acme"); u.Bytes != bytes || u.Objects != objects {
		t.Errorf("usage %d bytes in %d objects, the provider holds %d in %d", u.Bytes, u.Objects, bytes, objects)
	}
}

// deletingStore deletes the tenant's rows at its first Put, as a `tenant
// delete` run by the CLI next to the server does while the server
// archives a job of the tenant.
type deletingStore struct {
	blob.Store
	once   sync.Once
	delete func()
}

func (s *deletingStore) Put(ctx context.Context, key string, r io.Reader, size int64) error {
	s.once.Do(s.delete)
	return s.Store.Put(ctx, key, r, size)
}

// An archive whose row cannot be recorded leaves no objects: a tenant
// deleted (by the CLI) while one of its jobs was archived left them below
// its slug, counted in the usage of the next tenant of the slug (AF2).
func TestArchiveNotRecordedLeavesNoObjects(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 30)
	j := e.job(acme, "j1", true)
	ds := &deletingStore{Store: e.fs, delete: func() {
		if err := e.db.DeleteTenant(ctx, acme.ID); err != nil {
			t.Error(err)
		}
	}}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": ds}, "default")
	defer reg.Close()
	m := retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer})
	if err := m.Archive(ctx, j); err == nil {
		t.Fatal("an archive of a tenant deleted meanwhile was recorded")
	}
	if ks := e.keys("acme/"); len(ks) > 0 {
		t.Errorf("objects left of an archive not recorded: %v", ks)
	}
}

// lateStore puts an object below the prefix at the end of its first
// listing, as a server's archiving does that ends while the CLI deletes
// the tenant.
type lateStore struct {
	blob.Store
	listed int
}

func (s *lateStore) List(ctx context.Context, prefix string) iter.Seq2[blob.Object, error] {
	return func(yield func(blob.Object, error) bool) {
		for o, err := range s.Store.List(ctx, prefix) {
			if !yield(o, err) {
				return
			}
		}
		if s.listed++; s.listed == 1 {
			s.Store.Put(ctx, prefix+"2026/11/04/late/invoice.xml", strings.NewReader("x"), 1)
		}
	}
}

// A tenant's deletion deletes its objects again after its rows: an
// archive recorded after the first pass lost its row with the tenant and
// kept its objects (AF2).
func TestDeleteTenantDeletesLateObjects(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 30)
	j := e.job(acme, "j1", false)
	if err := e.m.Archive(ctx, j); err != nil {
		t.Fatal(err)
	}
	ls := &lateStore{Store: e.fs}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": ls}, "default")
	defer reg.Close()
	m := retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer})
	if err := m.DeleteTenant(ctx, acme); err != nil {
		t.Fatal(err)
	}
	if ks := e.keys("acme/"); len(ks) > 0 {
		t.Errorf("objects left: %v", ks)
	}
}

// The temporary files a Put cut off by a crash or a lost connection
// leaves (fs and sftp providers) hold parts of invoices: they go with the
// archive at its date, with the tenant, and with a reconcile of the
// tenant's archives, which takes those of jobs never archived (AO2).
func TestTemporaryFilesGo(t *testing.T) {
	noGrace := retention.ReconcileGrace
	t.Cleanup(func() { retention.ReconcileGrace = noGrace })
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 10)
	e.tenant("beta", 10)
	root := e.fs.Dir()
	temp := func(dir, name string) string {
		t.Helper()
		d := filepath.Join(root, filepath.FromSlash(dir))
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, []byte("<Invoice>part of"), 0o600); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
		return p
	}
	gone := func(p string) {
		t.Helper()
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s left: %v", p, err)
		}
	}

	// At its date, with the archive.
	j := e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	if err := e.m.Archive(ctx, j); err != nil {
		t.Fatal(err)
	}
	beside := temp("acme/2026/11/04/aaaaaaaaaaaaaaaaaaaaaaaaaa", ".tmp-7-1")
	e.now = e.now.Add(241 * time.Hour)
	if res, err := e.m.SweepNow(ctx); err != nil || res.Deleted != 1 {
		t.Fatalf("sweep %+v %v", res, err)
	}
	gone(beside)
	if _, err := os.Stat(filepath.Join(root, "acme", "2026", "11", "04")); !os.IsNotExist(err) {
		t.Errorf("empty directory left: %v", err)
	}

	// With a reconcile, those of a job never archived; the other
	// tenant's go with its own reconcile, one being written stays.
	retention.ReconcileGrace = time.Minute
	never := temp("acme/2026/11/05/bbbbbbbbbbbbbbbbbbbbbbbbbb", ".tmp-7-2")
	writing := temp("acme/2026/11/05/cccccccccccccccccccccccccc", ".tmp-7-3")
	now := time.Now()
	if err := os.Chtimes(writing, now, now); err != nil {
		t.Fatal(err)
	}
	betas := temp("beta/2026/11/05/dddddddddddddddddddddddddd", ".tmp-7-4")
	res, err := e.m.Reconcile(ctx)
	if err != nil || res != (retention.ReconcileResult{Temps: 2}) {
		t.Fatalf("reconcile %+v %v", res, err)
	}
	gone(never)
	gone(betas)
	if _, err := os.Stat(writing); err != nil {
		t.Errorf("a temporary file being written: %v", err)
	}

	// With the tenant, all of them.
	if err := e.m.DeleteTenant(ctx, acme); err != nil {
		t.Fatal(err)
	}
	gone(writing)
	if _, err := os.Stat(filepath.Join(root, "acme")); !os.IsNotExist(err) {
		t.Errorf("the tenant's directory left: %v", err)
	}
}

// With Shared (several gateways on one database) the sweep runs only
// under the lease retention.sweep (HA milestone H6): while another
// gateway holds it, a missed job is not archived here; once it is given
// up, this gateway sweeps; stopping gives the lease up.
func TestSharedSweepUnderLease(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 3)
	e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	e.now = e.now.Add(retention.SweepGrace) // a job its gateway did not archive
	if _, held, err := e.db.HoldLease(ctx, retention.LeaseSweep, "other-gateway", time.Hour); err != nil || !held {
		t.Fatalf("the other gateway's lease: %v %v", held, err)
	}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": e.fs}, "default")
	m := retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer, Shared: true, Sweep: 20 * time.Millisecond})
	sctx, cancel := context.WithCancel(ctx)
	m.Start(sctx)
	time.Sleep(200 * time.Millisecond)
	if got := e.keys("acme/"); len(got) != 0 {
		t.Errorf("swept under another gateway's lease: %v", got)
	}
	if err := e.db.ReleaseLease(ctx, retention.LeaseSweep, "other-gateway"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(e.keys("acme/")) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	m.Wait()
	if got := e.keys("acme/"); len(got) != 2 {
		t.Fatalf("keys after the lease was free: %v", got)
	}
	if _, held, err := e.db.HoldLease(ctx, retention.LeaseSweep, "third-gateway", time.Hour); err != nil || !held {
		t.Errorf("the lease after the stop: %v %v", held, err)
	}
}

// With Shared the sweep leaves a job that finished less than SweepGrace
// ago to the gateway that ran it, which archives it itself: both would
// put the same objects at once, and the one whose provider failed midway
// deleted the other's objects of a recorded archive.
func TestSharedSweepLeavesFreshJobs(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	acme := e.tenant("acme", 3)
	e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", false)
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": e.fs}, "default")
	m := retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer, Shared: true})
	e.now = e.now.Add(retention.SweepGrace - time.Second)
	if res, err := m.SweepNow(ctx); err != nil || res.Archived != 0 {
		t.Fatalf("sweep of a fresh job: %+v %v", res, err)
	}
	if got := e.keys("acme/"); len(got) != 0 {
		t.Fatalf("a fresh job archived by the sweep: %v", got)
	}
	e.now = e.now.Add(time.Second)
	if res, err := m.SweepNow(ctx); err != nil || res.Archived != 1 {
		t.Fatalf("sweep after the grace: %+v %v", res, err)
	}
	if got := e.keys("acme/"); len(got) != 2 {
		t.Fatalf("keys: %v", got)
	}
}

// An archiving that fails midway after another gateway archived the same
// job and recorded it leaves the objects in its undo: they are the other
// gateway's (the same keys).
func TestUndoLeavesRecordedArchive(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	kilo := e.tenant("kilo", 3)
	j := e.job(kilo, "bbbbbbbbbbbbbbbbbbbbbbbbbb", false)
	hs := &hookStore{Store: e.fs, put: func(key string) error {
		if !strings.HasSuffix(key, "/report.json") {
			return nil
		}
		if err := e.m.Archive(ctx, j); err != nil { // the other gateway
			t.Error(err)
		}
		return errors.New("connection reset")
	}}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": hs}, "default")
	defer reg.Close()
	m := retention.New(retention.Options{DB: e.db, Blobs: reg, BufferDir: e.buffer, Shared: true})
	if err := m.Archive(ctx, j); err == nil {
		t.Fatal("no error of the failed put")
	}
	if _, err := e.db.ArchiveOfJob(ctx, kilo.ID, j.ID); err != nil {
		t.Fatalf("the other gateway's archive: %v", err)
	}
	if got := e.keys("kilo/"); len(got) != 2 {
		t.Fatalf("the other gateway's objects after the undo: %v", got)
	}
}

// hookStore calls put before each Put; its error fails the Put.
type hookStore struct {
	blob.Store
	put func(key string) error
}

func (s *hookStore) Put(ctx context.Context, key string, r io.Reader, size int64) error {
	if err := s.put(key); err != nil {
		return err
	}
	return s.Store.Put(ctx, key, r, size)
}
