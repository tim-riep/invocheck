package retention_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
	archived := e.job(acme, "aaaaaaaaaaaaaaaaaaaaaaaaaa", true)
	if err := e.m.Archive(ctx, archived); err != nil {
		t.Fatal(err)
	}
	e.job(acme, "bbbbbbbbbbbbbbbbbbbbbbbbbb", false) // in the buffer only
	other := e.job(beta, "cccccccccccccccccccccccccc", false)
	if err := e.m.Archive(ctx, other); err != nil {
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
	if !strings.Contains(files["users.json"], "ann@acme.test") || !strings.Contains(files["audit.json"], `"login"`) ||
		!strings.Contains(files["api_keys.json"], "WXYZ") || !strings.Contains(files["jobs.json"], "bbbbbbbbbbbbbbbbbbbbbbbbbb") {
		t.Errorf("rows: %v", files)
	}
	all := strings.Join(slices.Collect(func(yield func(string) bool) {
		for _, v := range files {
			if !yield(v) {
				return
			}
		}
	}), "\n")
	for _, secret := range []string{"secret-hash", "key-hash", "callback-secret", "cccccccccccccccccccccccccc", "beta"} {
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
