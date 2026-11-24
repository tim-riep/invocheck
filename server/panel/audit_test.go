package panel

import (
	"context"
	"path/filepath"
	"testing"
	"time"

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
