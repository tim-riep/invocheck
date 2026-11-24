package app

import (
	"archive/zip"
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/store"
)

// actions are the audit log's actions of the filter, oldest first.
func (f *panelFixture) actions(t *testing.T, filter store.AuditFilter) []string {
	t.Helper()
	es, err := f.db.AuditEvents(context.Background(), filter)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for i := len(es) - 1; i >= 0; i-- {
		e := es[i]
		out = append(out, e.Action+" "+e.Actor+" "+e.Target)
	}
	return out
}

func TestAuditLog(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	beta, _ := f.db.TenantBySlug(ctx, "beta")

	b := f.english(t)
	b.get("/acme/panel/login")
	resp, body := b.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {"wrong password"}})
	wantStatus(t, "failed login", resp, body, 401)
	b.login("acme", "owner@acme.test")
	resp, body = b.post("/acme/panel/keys", url.Values{"name": {"erp"}})
	wantStatus(t, "create key", resp, body, 200)
	ks, _ := f.db.APIKeys(ctx, acme.ID)
	var id int64
	for _, k := range ks {
		if k.Name == "erp" {
			id = k.ID
		}
	}
	resp, body = b.post("/acme/panel/keys/"+itoa(id)+"/revoke", nil)
	wantStatus(t, "revoke key", resp, body, 303)
	b.get("/acme/panel/users")
	resp, body = b.post("/acme/panel/users", url.Values{"email": {"new@acme.test"}, "role": {"member"}})
	wantStatus(t, "create user", resp, body, 200)
	b.get("/acme/panel/settings")
	resp, body = b.post("/acme/panel/settings", url.Values{"language": {"en"}})
	wantStatus(t, "settings", resp, body, 200)

	want := []string{
		"login.failed owner@acme.test ",
		"login owner@acme.test ",
		"apikey.create owner@acme.test erp",
		"apikey.revoke owner@acme.test erp",
		"user.create owner@acme.test new@acme.test",
		"settings.change owner@acme.test ",
	}
	if got := f.actions(t, store.AuditFilter{Tenant: acme.ID}); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("acme's log:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Limit: 1})
	if es[0].IP == "" {
		t.Error("no client address")
	}

	// The owner's page shows the tenant's log; a member may not see it.
	resp, body = b.get("/acme/panel/audit")
	wantStatus(t, "audit page", resp, body, 200)
	if !strings.Contains(body, "apikey.revoke") || !strings.Contains(body, "new@acme.test") {
		t.Errorf("audit page:\n%.2000s", body)
	}
	resp, body = b.get("/acme/panel/audit?action=apikey")
	if strings.Contains(body, "login.failed") || !strings.Contains(body, "apikey.create") {
		t.Errorf("filtered page:\n%.2000s", body)
	}
	m := f.english(t)
	m.login("acme", "member@acme.test")
	resp, body = m.get("/acme/panel/audit")
	wantStatus(t, "member's audit page", resp, body, 403)

	// Another tenant's owner sees none of it.
	o := f.english(t)
	o.login("beta", "owner@beta.test")
	resp, body = o.get("/beta/panel/audit")
	wantStatus(t, "beta's audit page", resp, body, 200)
	if strings.Contains(body, "acme.test") {
		t.Errorf("beta sees acme's log:\n%.2000s", body)
	}

	// The administrator: logins on the platform, changes to a tenant in
	// the tenant's log, and everything on the admin page.
	a := f.english(t)
	a.get("/admin/login")
	resp, body = a.post("/admin/login", url.Values{"email": {"admin@platform.test"}, "password": {"nope nope nope"}})
	wantStatus(t, "failed admin login", resp, body, 401)
	a.adminLogin()
	resp, body = a.post("/admin/tenants/beta/disable", nil)
	wantStatus(t, "disable beta", resp, body, 303)
	if got := f.actions(t, store.AuditFilter{Tenant: store.Platform}); len(got) != 2 || got[0] != "login.failed admin@platform.test admin" || got[1] != "login admin@platform.test admin" {
		t.Errorf("platform log: %q", got)
	}
	if got := f.actions(t, store.AuditFilter{Tenant: beta.ID}); got[len(got)-1] != "tenant.change admin@platform.test beta" {
		t.Errorf("beta's log: %q", got)
	}
	resp, body = a.get("/admin/audit")
	wantStatus(t, "admin audit page", resp, body, 200)
	for _, s := range []string{"owner@acme.test", "tenant.change", "login.failed"} {
		if !strings.Contains(body, s) {
			t.Errorf("admin audit page lacks %q", s)
		}
	}
	resp, body = a.get("/admin/audit?tenant=-")
	if strings.Contains(body, "owner@acme.test") || !strings.Contains(body, "admin@platform.test") {
		t.Errorf("platform only:\n%.2000s", body)
	}
	resp, body = a.get("/admin/audit?tenant=nosuch")
	wantStatus(t, "unknown tenant", resp, body, http.StatusNotFound)

	// An administrator's change to acme is in acme's log with the
	// administrator's address, which acme's owners do not see.
	_, before := b.get("/acme/panel/audit")
	resp, body = a.post("/admin/tenants/acme/owners", url.Values{"email": {"ops@acme.test"}})
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("admin creates an owner: %d\n%.1000s", resp.StatusCode, body)
	}
	es, _ = f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Limit: 1})
	if len(es) != 1 || es[0].Actor != "admin@platform.test" || !es[0].ByAdmin || es[0].IP == "" {
		t.Fatalf("admin's entry: %+v", es[0])
	}
	resp, body = b.get("/acme/panel/audit")
	if !strings.Contains(body, "ops@acme.test") {
		t.Fatalf("owner's page lacks the admin's change:\n%.2000s", body)
	}
	if n, m := strings.Count(body, es[0].IP), strings.Count(before, es[0].IP); n != m {
		t.Errorf("the owner sees the administrator's address (%d times, was %d)", n, m)
	}
}

func TestAdminExportAndDeleteTenant(t *testing.T) {
	f, rm, fs := newRetentionServer(t)
	ctx := context.Background()
	admin := f.english(t)
	admin.adminLogin()
	resp, body := admin.post("/admin/tenants/acme", url.Values{"name": {"Acme"}, "enabled": {"on"}, "password_login": {"on"},
		"retention_days": {"7"}, "blob_provider": {"second"}})
	wantStatus(t, "save tenant", resp, body, 200)
	m := f.english(t)
	m.login("acme", "member@acme.test")
	jobID := uploadInvoice(t, m, "acme")
	if _, err := rm.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}

	admin.get("/admin/tenants/acme")
	resp, body = admin.post("/admin/tenants/acme/export", nil)
	wantStatus(t, "export", resp, body, 200)
	if resp.Header.Get("Content-Type") != "application/zip" || !strings.Contains(resp.Header.Get("Content-Disposition"), "invocheck-acme-") {
		t.Errorf("export headers: %v", resp.Header)
	}
	z, err := zip.NewReader(strings.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, zf := range z.File {
		names = append(names, zf.Name)
	}
	all := strings.Join(names, " ")
	if !strings.Contains(all, "archive/"+jobID+"/invoice.xml") || !strings.Contains(all, "buffer/"+jobID+"/") {
		t.Errorf("export: %v", names)
	}
	// A member may not export, nor anyone without the token.
	resp, body = m.post("/admin/tenants/acme/export", nil)
	wantStatus(t, "member export", resp, body, 403)

	// A tenant's owner exports the tenant's own data in its panel; a
	// member may not.
	o := f.english(t)
	o.login("beta", "owner@beta.test")
	resp, body = o.get("/beta/panel/export")
	wantStatus(t, "export page", resp, body, 200)
	resp, body = o.post("/beta/panel/export", nil)
	wantStatus(t, "owner export", resp, body, 200)
	if z, err := zip.NewReader(strings.NewReader(body), int64(len(body))); err != nil || len(z.File) < 5 {
		t.Errorf("owner's export: %v", err)
	} else {
		for _, zf := range z.File {
			if strings.Contains(zf.Name, jobID) {
				t.Errorf("beta's export holds acme's %s", zf.Name)
			}
		}
	}
	resp, body = m.post("/acme/panel/export", nil)
	wantStatus(t, "member's export", resp, body, 403)

	// While beta's export is being written, another is refused.
	beta, err := f.db.TenantBySlug(ctx, "beta")
	if err != nil {
		t.Fatal(err)
	}
	pr, pw := io.Pipe()
	running := make(chan error, 1)
	go func() { running <- rm.Export(ctx, beta, pw) }()
	first := make([]byte, 1)
	if _, err := io.ReadFull(pr, first); err != nil { // the export has begun
		t.Fatal(err)
	}
	resp, body = o.post("/beta/panel/export", nil)
	wantStatus(t, "export while one runs", resp, body, http.StatusConflict)
	go io.Copy(io.Discard, pr)
	if err := <-running; err != nil {
		t.Fatal(err)
	}
	pw.Close()

	resp, body = admin.post("/admin/tenants/acme/delete", url.Values{"confirm": {"acm"}})
	wantStatus(t, "delete without the slug", resp, body, 400)
	if _, err := f.db.TenantBySlug(ctx, "acme"); err != nil {
		t.Fatal("deleted without confirmation")
	}
	resp, body = admin.post("/admin/tenants/acme/delete", url.Values{"confirm": {"acme"}})
	wantStatus(t, "delete", resp, body, 200)
	if _, err := f.db.TenantBySlug(ctx, "acme"); err == nil {
		t.Error("acme left")
	}
	for o := range fs.List(ctx, "acme/") {
		t.Errorf("object left: %s", o.Key)
	}
	if _, err := os.Stat(filepath.Join(f.jobs.Dir(), "acme")); !os.IsNotExist(err) {
		t.Errorf("buffer left: %v", err)
	}
	resp, _ = m.get("/acme/panel/")
	if resp.StatusCode == http.StatusOK {
		t.Error("the member's session outlives the tenant")
	}
	if got := f.actions(t, store.AuditFilter{Tenant: store.Platform}); !strings.Contains(strings.Join(got, "\n"), "tenant.delete admin@platform.test acme") {
		t.Errorf("platform log: %q", got)
	}
}
