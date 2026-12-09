package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/blob/sftptest"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/panel"
	"github.com/tim-riep/invocheck/server/retention"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

// newRetentionServer is the panel fixture with retention over two fs
// providers, default and second; it returns second.
func newRetentionServer(t *testing.T) (*panelFixture, *retention.Manager, *blob.FS) {
	t.Helper()
	fs, err := blob.NewFS(filepath.Join(t.TempDir(), "archive"))
	if err != nil {
		t.Fatal(err)
	}
	f, rm := newRetentionServerWith(t, fs)
	return f, rm, fs
}

// newRetentionServerWith is newRetentionServer with the provider second.
func newRetentionServerWith(t *testing.T, second blob.Store) (*panelFixture, *retention.Manager) {
	t.Helper()
	return newRetentionServerEnc(t, second, false)
}

// newRetentionServerEnc is newRetentionServerWith, with encryption at
// rest if encrypt.
func newRetentionServerEnc(t *testing.T, second blob.Store, encrypt bool) (*panelFixture, *retention.Manager) {
	t.Helper()
	c := testConfig(nil)
	d, db, keys := testDeps(t, c, nil)
	clk := clockOf(db)
	def, err := blob.NewFS(filepath.Join(t.TempDir(), "default"))
	if err != nil {
		t.Fatal(err)
	}
	reg, _ := blob.NewRegistry(map[string]blob.Store{"default": def, "second": second}, "default")
	var sk *seal.Keys
	if encrypt {
		c.Blob.Encryption = config.BlobEncryption{Active: "k1", MasterKeys: map[string]config.MasterKey{"k1": {Key: seal.NewKey()}}}
		if sk, err = NewKeys(c, db); err != nil {
			t.Fatal(err)
		}
	}
	rm := retention.New(retention.Options{DB: db, Blobs: reg, Keys: sk, BufferDir: d.Jobs.Dir(), Log: d.Log})
	pn := panel.New(panel.Options{
		DB: db, Worker: d.Worker, Jobs: d.Jobs, InsecureCookies: c.HTTP.InsecureCookies, SyncTimeout: c.HTTP.SyncTimeout.D(),
		BufferTTL: c.Buffer.TTL.D(), BufferMaxTTL: c.Buffer.MaxTTL.D(), Password: cheap, Retention: rm, Log: d.Log,
	})
	// Report mails on, by an SMTP server nobody listens at, so the
	// isolation test walks their routes too.
	nt := notify.New(notify.Options{DB: db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: 1, Security: "plain", From: "invocheck@platform.test"}})
	pn.SetNotify(nt)
	d.Notify, d.ReportMails = nt, db
	d.Panel = pn
	d.Admin = NewAdmin(c, pn, d.Worker, d.Jobs)
	s := httptest.NewTLSServer(New(c, d))
	t.Cleanup(s.Close)
	f := &panelFixture{Server: s, db: db, jobs: d.Jobs, keys: keys, users: map[string]*store.User{}, clock: clk,
		pn: pn, admin: d.Admin.(*panel.Admin)}
	ctx := context.Background()
	for _, u := range []struct{ slug, email, role string }{
		{"acme", "member@acme.test", store.RoleMember},
		{"beta", "owner@beta.test", store.RoleOwner},
		{"", "admin@platform.test", store.RoleAdmin},
	} {
		tenantID := store.Platform
		if u.slug != "" {
			tn, _ := db.TenantBySlug(ctx, u.slug)
			tenantID = tn.ID
		}
		created, err := db.CreateUser(ctx, tenantID, u.email, auth.HashPassword(testPassword, cheap), u.role)
		if err != nil {
			t.Fatal(err)
		}
		f.users[u.email] = created
	}
	return f, rm
}

var archiveLink = regexp.MustCompile(`href="(/acme/panel/retention/(\d+)/invoice\.xml)"`)

func TestRetentionPanelAndUsage(t *testing.T) {
	f, rm, fs := newRetentionServer(t)
	ctx := context.Background()

	// The administrator switches retention on for acme, in the provider
	// "second".
	admin := f.english(t)
	admin.adminLogin()
	resp, body := admin.get("/admin/tenants/acme")
	if !strings.Contains(body, `<option value="second"`) {
		t.Fatalf("the configured providers are not offered:\n%.2000s", body)
	}
	resp, body = admin.post("/admin/tenants/acme", url.Values{"name": {"Acme"}, "enabled": {"on"}, "password_login": {"on"},
		"retention_days": {"7"}, "blob_provider": {"second"}})
	wantStatus(t, "save tenant", resp, body, 200)
	resp, body = admin.post("/admin/tenants/acme", url.Values{"name": {"Acme"}, "enabled": {"on"}, "password_login": {"on"},
		"retention_days": {"7"}, "blob_provider": {"fs"}})
	wantStatus(t, "unknown provider", resp, body, 400)

	m := f.english(t)
	m.login("acme", "member@acme.test")
	resp, body = m.get("/acme/panel/retention")
	wantStatus(t, "empty archive", resp, body, 200)
	if !strings.Contains(body, "archived for 7 days") || !strings.Contains(body, "Nothing archived") {
		t.Fatalf("archive page:\n%.2000s", body)
	}
	jobID := uploadInvoice(t, m, "acme")
	if _, err := rm.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	n := 0
	for o, err := range fs.List(ctx, "acme/") {
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(o.Key, "/"+jobID+"/") {
			t.Errorf("key %s", o.Key)
		}
		n++
	}
	if n < 2 { // invoice.xml, report.json and report.html if built
		t.Fatalf("%d objects archived", n)
	}

	resp, body = m.get("/acme/panel/retention")
	if !strings.Contains(body, "<td>synchronous</td>") {
		t.Errorf("archive page does not name the mode as the other pages do:\n%.3000s", body)
	}
	match := archiveLink.FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("no download link:\n%.3000s", body)
	}
	resp, body = m.get(match[1])
	wantStatus(t, "download", resp, body, 200)
	if !strings.Contains(body, "Invoice") || resp.Header.Get("Content-Type") != "application/xml" ||
		!strings.Contains(resp.Header.Get("Content-Disposition"), "attachment") ||
		!strings.Contains(resp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("download: %v %.200s", resp.Header, body)
	}
	resp, body = m.get("/acme/panel/retention/" + match[2] + "/main.db")
	wantStatus(t, "other file", resp, body, 404)
	resp, body = m.get("/acme/panel/retention/" + match[2] + "/..%2F..%2Fmain.db")
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("traversal: %s %.200s", resp.Status, body)
	}

	// beta cannot download acme's archive, neither at its own address
	// nor at acme's.
	b := f.english(t)
	b.login("beta", "owner@beta.test")
	resp, body = b.get("/beta/panel/retention/" + match[2] + "/invoice.xml")
	wantStatus(t, "beta at beta", resp, body, 404)
	resp, _ = b.get(match[1])
	if resp.StatusCode == http.StatusOK {
		t.Fatal("beta downloaded acme's archive at acme's address")
	}
	// Logged out: to the login.
	resp, _ = f.browser(t).get(match[1])
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("logged out download: %s", resp.Status)
	}

	// The administrator's storage page and the recount.
	resp, body = admin.get("/admin/usage")
	wantStatus(t, "usage", resp, body, 200)
	if !strings.Contains(body, `href="/admin/tenants/acme"`) || !strings.Contains(body, "<td>"+itoa(int64(n))+"</td>") {
		t.Fatalf("usage page:\n%.3000s", body)
	}
	// By provider: acme's one archive in "second"; "Acme" after the slug.
	if !strings.Contains(body, "By storage provider") || !strings.Contains(body, "<tr><td>second</td><td>1</td><td>"+itoa(int64(n))+"</td>") ||
		!strings.Contains(body, `acme</a> Acme</td>`) {
		t.Fatalf("usage by provider:\n%.4000s", body)
	}
	us, _ := f.db.Usages(ctx)
	f.db.SetUsage(ctx, us[0].TenantID, 1, 1)
	resp, body = admin.post("/admin/usage/recount", nil)
	wantStatus(t, "recount", resp, body, 200)
	after, _ := f.db.Usages(ctx)
	if after[0].Bytes != us[0].Bytes || after[0].Objects != int64(n) || !strings.Contains(body, "Recounted") {
		t.Fatalf("recount: %+v, want %+v", after[0], us[0])
	}
	resp, body = admin.post("/admin/usage/recount", url.Values{"csrf": {"-"}})
	wantStatus(t, "recount without token", resp, body, 403)
	// A tenant user does not reach the admin page.
	resp, _ = m.get("/admin/usage")
	if resp.StatusCode == http.StatusOK {
		t.Fatal("a tenant user sees the storage page")
	}

	// Past its 7 days, before a sweep has deleted it, the archive is
	// neither listed nor served.
	f.clock.Advance(7*24*time.Hour + time.Minute)
	m = f.english(t)
	m.login("acme", "member@acme.test")
	resp, body = m.get("/acme/panel/retention")
	wantStatus(t, "archive page after the expiry", resp, body, 200)
	if archiveLink.MatchString(body) {
		t.Fatalf("an expired archive is listed:\n%.3000s", body)
	}
	resp, body = m.get(match[1])
	wantStatus(t, "download after the expiry", resp, body, 404)
}

func TestRetentionEncryptedPanel(t *testing.T) {
	t.Run("fs", func(t *testing.T) {
		fs, err := blob.NewFS(filepath.Join(t.TempDir(), "archive"))
		if err != nil {
			t.Fatal(err)
		}
		testRetentionEncrypted(t, fs)
	})
	t.Run("sftp", func(t *testing.T) {
		srv := sftptest.New(t)
		st, err := blob.NewSFTP(blob.SFTPOptions{Addr: srv.Addr, User: srv.User, Key: srv.ClientKey,
			HostKey: srv.HostKey, Root: filepath.ToSlash(filepath.Join(srv.Dir, "upload")), Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		testRetentionEncrypted(t, st)
	})
}

// testRetentionEncrypted archives a check encrypted in fs and checks the
// stored objects, the panels and the download.
func testRetentionEncrypted(t *testing.T, fs blob.Store) {
	f, rm := newRetentionServerEnc(t, fs, true)
	ctx := context.Background()
	admin := f.english(t)
	admin.adminLogin()
	resp, body := admin.post("/admin/tenants/acme", url.Values{"name": {"Acme"}, "enabled": {"on"}, "password_login": {"on"},
		"retention_days": {"7"}, "blob_provider": {"second"}})
	wantStatus(t, "save tenant", resp, body, 200)
	m := f.english(t)
	m.login("acme", "member@acme.test")
	uploadInvoice(t, m, "acme")
	if _, err := rm.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	for o, err := range fs.List(ctx, "acme/") {
		if err != nil {
			t.Fatal(err)
		}
		rc, _, _ := fs.Get(ctx, o.Key)
		b, _ := io.ReadAll(rc)
		rc.Close()
		if !seal.IsSealed(b) || strings.Contains(string(b), "Invoice") {
			t.Fatalf("%s stored in the clear", o.Key)
		}
	}
	resp, body = m.get("/acme/panel/retention")
	wantStatus(t, "archive page", resp, body, 200)
	if !strings.Contains(body, "Encryption at rest is on: the archives are encrypted") {
		t.Fatalf("archive page:\n%.3000s", body)
	}
	match := archiveLink.FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("no download link:\n%.3000s", body)
	}
	resp, body = m.get(match[1])
	wantStatus(t, "download", resp, body, 200)
	if !strings.Contains(body, "Invoice") || resp.Header.Get("Content-Length") != itoa(int64(len(body))) {
		t.Fatalf("download: %v %.200s", resp.Header, body)
	}
	resp, body = admin.get("/admin/usage")
	wantStatus(t, "usage", resp, body, 200)
	if !strings.Contains(body, "Encryption at rest is on") || !strings.Contains(body, `<td class="encrypted">1</td>`) {
		t.Fatalf("usage page:\n%.3000s", body)
	}
}
