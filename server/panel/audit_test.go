package panel

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/retention"
	"github.com/tim-riep/invocheck/server/store"
)

// Sweep removes the entries of the audit log past AuditRetention.
func TestSweepPurgesTheAuditLog(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "main.db"))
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
	db, err := store.Open(ctx, filepath.Join(dir, "main.db"))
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
