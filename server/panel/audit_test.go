package panel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/measure"
	"github.com/tim-riep/invocheck/server/retention"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// Sweep removes the entries of the audit log past AuditRetention.
func TestSweepPurgesTheAuditLog(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	db.Now = func() time.Time { return now }
	db.AddAudit(ctx, &store.AuditEvent{Actor: "old", Action: store.AuditLogin})
	now = now.Add(30 * 24 * time.Hour)
	db.AddAudit(ctx, &store.AuditEvent{Actor: "new", Action: store.AuditLogin})
	p := New(Options{DB: db, AuditRetention: 7 * 24 * time.Hour})
	done := make(chan struct{})
	go func() { p.Sweep(ctx, time.Millisecond); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		es, err := db.AuditEvents(ctx, store.AuditFilter{AllTenants: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(es) == 1 && es[0].Actor == "new" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not purged: %+v", es)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	// The sweep gave its lease up at its end, for another gateway.
	ls, err := db.Leases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range ls {
		if l.Name == "panel.sweep" && l.Until.After(now) {
			t.Errorf("the lease is still held after the sweep ended: %+v", l)
		}
	}
}

// While another gateway holds the lease of the sweep, this one does not
// purge; once that lease is given up, it does.
func TestSweepOnlyWithTheLease(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	db.Now = func() time.Time { return now }
	db.AddAudit(ctx, &store.AuditEvent{Actor: "old", Action: store.AuditLogin})
	now = now.Add(30 * 24 * time.Hour)
	if _, ok, err := db.HoldLease(ctx, "panel.sweep", "other-gateway", time.Hour); err != nil || !ok {
		t.Fatal(ok, err)
	}
	p := New(Options{DB: db, AuditRetention: 7 * 24 * time.Hour})
	done := make(chan struct{})
	go func() { p.Sweep(ctx, time.Millisecond); close(done) }()
	time.Sleep(100 * time.Millisecond)
	if es, _ := db.AuditEvents(ctx, store.AuditFilter{AllTenants: true}); len(es) != 1 {
		t.Fatalf("purged without the lease: %+v", es)
	}
	if err := db.ReleaseLease(ctx, "panel.sweep", "other-gateway"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		es, err := db.AuditEvents(ctx, store.AuditFilter{AllTenants: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(es) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not purged after the lease was given up: %+v", es)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
}

// exportProbe is a ResponseWriter that, at the first write of the body,
// tries another export of the tenant.
type exportProbe struct {
	*httptest.ResponseRecorder
	try  func() error
	errs []error
}

func (w *exportProbe) Write(b []byte) (int, error) {
	if w.errs == nil {
		w.errs = append(w.errs, w.try())
	}
	return w.ResponseRecorder.Write(b)
}

// The tenant's export slot is held while the export is handed out, not
// only while it is written: each export is a copy of the tenant's archive
// in the data directory, and an owner who started downloads one after the
// other, each read slowly, filled the disk (AE2).
func TestExportSlotHeldDuringTheDownload(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := storetest.Open(t, filepath.Join(dir, "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tn, err := db.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	buf := filepath.Join(dir, "buffer")
	os.MkdirAll(buf, 0o700)
	rm := retention.New(retention.Options{DB: db, BufferDir: buf})
	p := New(Options{DB: db, Retention: rm})
	w := &exportProbe{ResponseRecorder: httptest.NewRecorder(), try: func() error { return rm.Export(ctx, tn, io.Discard) }}
	r := httptest.NewRequest(http.MethodPost, "/panel/export", nil)
	if err := p.sendExport(w, r, tn); err != nil {
		t.Fatal(err)
	}
	if len(w.errs) != 1 || !errors.Is(w.errs[0], retention.ErrExportBusy) {
		t.Errorf("another export during the download: %v, want ErrExportBusy", w.errs)
	}
	if err := rm.Export(ctx, tn, io.Discard); err != nil {
		t.Errorf("an export after the download: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, retention.ExportTempPattern)); len(left) > 0 {
		t.Errorf("temporary files left: %v", left)
	}
}

// cancellingStore cancels the request at its first listing, as an
// administrator who leaves the page while the tenant is deleted.
type cancellingStore struct {
	blob.Store
	cancel context.CancelFunc
}

func (s *cancellingStore) List(ctx context.Context, prefix string) iter.Seq2[blob.Object, error] {
	s.cancel()
	return s.Store.List(context.WithoutCancel(ctx), prefix)
}

// A deletion in the admin panel is not cut off when the request ends: past
// the tenant's rows it cannot be run again (AF3).
func TestAdminDeleteOutlivesTheRequest(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := storetest.Open(t, filepath.Join(dir, "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tn, err := db.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	fs, err := blob.NewFS(filepath.Join(dir, "archive"))
	if err != nil {
		t.Fatal(err)
	}
	fs.Put(ctx, "acme/2026/11/04/j1/invoice.xml", strings.NewReader("x"), 1)
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": &cancellingStore{Store: fs, cancel: cancel}}, "default")
	defer reg.Close()
	buf := filepath.Join(dir, "buffer")
	os.MkdirAll(buf, 0o700)
	p := New(Options{DB: db, Retention: retention.New(retention.Options{DB: db, Blobs: reg, BufferDir: buf})})
	a := p.Admin(AdminOptions{})
	r := httptest.NewRequestWithContext(rctx, http.MethodPost, "/admin/tenants/acme/delete", strings.NewReader("confirm=acme"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.SetPathValue("slug", "acme")
	rq := &request{r: r, tenant: &tenancy.Tenant{ID: store.Platform}, session: &store.Session{User: store.User{Email: "root@platform.test"}}, lang: "en"}
	a.deleteTenant(httptest.NewRecorder(), r, rq)
	if _, err := db.Tenant(ctx, tn.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the tenant after a deletion whose request ended: %v", err)
	}
	for o := range fs.List(ctx, "acme/") {
		t.Errorf("left: %s", o.Key)
	}
}

// A deletion refused because another provider's place lies below the
// tenant's slug is shown to the administrator (409), not as an internal
// error (AM2).
func TestAdminDeleteShadowed(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := storetest.Open(t, filepath.Join(dir, "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tn, err := db.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	reg, err := blob.Open(config.Blob{Default: "outer", Providers: map[string]config.BlobProvider{
		"outer": {Type: "fs", Root: filepath.Join(dir, "archive")},
		"inner": {Type: "fs", Root: filepath.Join(dir, "archive", "acme")},
	}}, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reg.Close()
	p := New(Options{DB: db, Retention: retention.New(retention.Options{DB: db, Blobs: reg, BufferDir: filepath.Join(dir, "buffer")})})
	a := p.Admin(AdminOptions{})
	r := httptest.NewRequest(http.MethodPost, "/admin/tenants/acme/delete", strings.NewReader("confirm=acme"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.SetPathValue("slug", "acme")
	rq := &request{r: r, tenant: &tenancy.Tenant{ID: store.Platform}, session: &store.Session{User: store.User{Email: "root@platform.test"}}, lang: "en"}
	w := httptest.NewRecorder()
	a.deleteTenant(w, r, rq)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "Not deleted") {
		t.Errorf("status %d; want 409 with the reason", w.Code)
	}
	if got, err := db.Tenant(ctx, tn.ID); err != nil || !got.Enabled {
		t.Errorf("acme: %+v, %v; want it as it was", got, err)
	}
}

// failSecondList fails its second listing: the pass over the objects
// after the tenant's rows are deleted.
type failSecondList struct {
	blob.Store
	lists int
}

func (s *failSecondList) List(ctx context.Context, prefix string) iter.Seq2[blob.Object, error] {
	if s.lists++; s.lists == 2 {
		return func(yield func(blob.Object, error) bool) { yield(blob.Object{}, errors.New("out of reach")) }
	}
	return s.Store.List(ctx, prefix)
}

// A deletion that deleted the tenant's rows but left some of its files is
// recorded in the audit log and shown as done, with what is left to
// remove by hand: an internal error, no audit entry and a tenant gone
// all the same, it was not.
func TestAdminDeleteLeftovers(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := storetest.Open(t, filepath.Join(dir, "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tn, err := db.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	fs, err := blob.NewFS(filepath.Join(dir, "archive"))
	if err != nil {
		t.Fatal(err)
	}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": &failSecondList{Store: fs}}, "default")
	defer reg.Close()
	p := New(Options{DB: db, Retention: retention.New(retention.Options{DB: db, Blobs: reg, BufferDir: filepath.Join(dir, "buffer")})})
	a := p.Admin(AdminOptions{})
	r := httptest.NewRequest(http.MethodPost, "/admin/tenants/acme/delete", strings.NewReader("confirm=acme"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.SetPathValue("slug", "acme")
	rq := &request{r: r, tenant: &tenancy.Tenant{ID: store.Platform}, session: &store.Session{User: store.User{Email: "root@platform.test"}}, lang: "en"}
	w := httptest.NewRecorder()
	a.deleteTenant(w, r, rq)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "could not be removed") {
		t.Errorf("status %d: want 200 with the files left named; %.300s", w.Code, w.Body.String())
	}
	if _, err := db.Tenant(ctx, tn.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("acme: %v, want deleted", err)
	}
	es, err := db.AuditEvents(ctx, store.AuditFilter{AllTenants: true})
	if err != nil || len(es) != 1 || es[0].Action != store.AuditTenantDelete {
		t.Errorf("audit log %v %v: want the deletion", es, err)
	}
}

// An export whose owner left before it was written is answered 499 and
// logged at level INFO, not as the server's error (BN1): every panel's
// internal error of a request whose client has left is.
func TestExportOfAClientThatLeft(t *testing.T) {
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tn, err := db.CreateTenant(context.Background(), "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	rm := retention.New(retention.Options{DB: db, BufferDir: t.TempDir()})
	p := New(Options{DB: db, Retention: rm, Log: slog.New(slog.NewTextHandler(&logs, nil))})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/panel/export", nil)
	w := httptest.NewRecorder()
	p.export(w, r, &request{r: r, tenant: &tenancy.Tenant{ID: tn.ID, Slug: tn.Slug}, lang: "en"})
	if w.Code != StatusClientClosed {
		t.Errorf("status %d, want %d", w.Code, StatusClientClosed)
	}
	if strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "the client left") {
		t.Errorf("logs:\n%s", logs.String())
	}
}

// leavingStats is a statistics source whose client leaves while it is
// asked: it cancels the request's context and fails with it, as a
// measurement server's answer cut off by the request does.
type leavingStats struct{ cancel context.CancelFunc }

func (s leavingStats) Stats(ctx context.Context, _ measure.Query) ([]measure.Row, error) {
	s.cancel()
	<-ctx.Done()
	return nil, fmt.Errorf("measure: %w", ctx.Err())
}

// A statistics page whose browser left while the measurement server was
// asked is answered 499 and logged at level INFO, not 502 with an error
// (review BO1), in both panels.
func TestStatsOfAClientThatLeft(t *testing.T) {
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tn, err := db.CreateTenant(context.Background(), "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	p := New(Options{DB: db, Log: slog.New(slog.NewTextHandler(&logs, nil))})
	a := p.Admin(AdminOptions{})
	for name, page := range map[string]func(http.ResponseWriter, *http.Request, *request){
		"tenant": p.statsPage, "admin": a.statsPage,
	} {
		logs.Reset()
		ctx, cancel := context.WithCancel(context.Background())
		a.SetStats(leavingStats{cancel})
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/panel/stats", nil)
		w := httptest.NewRecorder()
		page(w, r, &request{r: r, tenant: &tenancy.Tenant{ID: tn.ID, Slug: tn.Slug}, lang: "en"})
		if w.Code != StatusClientClosed {
			t.Errorf("%s: status %d, want %d", name, w.Code, StatusClientClosed)
		}
		if strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "the client left") {
			t.Errorf("%s: logs:\n%s", name, logs.String())
		}
	}
}
