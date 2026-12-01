package store

import (
	"bytes"
	"context"
	"testing"
	"time"
)

// db copy (HA milestone H9): the rows of an SQLite main database go into
// an empty one on PostgreSQL, keys, blobs and flags as they were, and the
// identity sequences continue after the copied ids. A second copy into
// the filled database is refused.
func TestCopyToPostgres(t *testing.T) {
	ctx := context.Background()
	src := openLite(t)
	dst := openPG(t)
	tn, err := src.CreateTenant(ctx, "acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	beta, err := src.CreateTenant(ctx, "beta", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.CreateUser(ctx, tn.ID, "owner@acme.test", "hash", "owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.CreateAPIKey(ctx, tn.ID, "ci", "keyhash", "hint", nil); err != nil {
		t.Fatal(err)
	}
	wrapped := []byte{0, 1, 2, 0xff, 'x'}
	if err := src.CreateDataKey(ctx, &DataKey{ID: "dk1", TenantID: tn.ID, MasterID: "m1", Wrapped: wrapped}); err != nil {
		t.Fatal(err)
	}
	if err := src.CreateJob(ctx, &Job{ID: "job00000000000000000000001", TenantID: beta.ID, Mode: "poll", State: StateQueued,
		ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	// Text SQLite took that PostgreSQL refuses (a NUL, bytes that are not
	// UTF-8; written by an older version) is copied made valid, instead
	// of failing the copy.
	if _, err := src.sql.ExecContext(ctx, `UPDATE jobs SET input_name = ? WHERE id = ?`, "a\x00b\xff.xml", "job00000000000000000000001"); err != nil {
		t.Fatal(err)
	}
	if err := src.AddAudit(ctx, &AuditEvent{TenantID: tn.ID, Actor: "cli", Action: AuditSettings, Target: "acme"}); err != nil {
		t.Fatal(err)
	}
	counts, err := src.CopyTo(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	if counts["tenants"] != 2 || counts["users"] != 1 || counts["api_keys"] != 1 || counts["data_keys"] != 1 || counts["jobs"] != 1 {
		t.Errorf("counts %v", counts)
	}
	got, err := dst.TenantBySlug(ctx, "acme")
	if err != nil || got.ID != tn.ID || got.Name != "Acme" || got.KeyPrefix != tn.KeyPrefix {
		t.Errorf("acme on PostgreSQL: %+v, %v", got, err)
	}
	dk, err := dst.CurrentDataKey(ctx, tn.ID)
	if err != nil || !bytes.Equal(dk.Wrapped, wrapped) {
		t.Errorf("data key: %+v, %v", dk, err)
	}
	if j, err := dst.Job(ctx, beta.ID, "job00000000000000000000001"); err != nil || j.State != StateQueued || j.InputName != "ab\uFFFD.xml" {
		t.Errorf("job: %+v, %v", j, err)
	}
	// The sequences go on after the copied ids.
	gamma, err := dst.CreateTenant(ctx, "gamma", "")
	if err != nil || gamma.ID <= beta.ID {
		t.Errorf("a new tenant: %+v, %v", gamma, err)
	}
	if _, err := src.CopyTo(ctx, dst); err == nil {
		t.Error("a copy into a filled database: no error")
	}
	if _, err := dst.CopyTo(ctx, src); err == nil {
		t.Error("a copy from PostgreSQL: no error")
	}
}
