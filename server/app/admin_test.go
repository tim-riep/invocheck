package app

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/panel"
	"github.com/tim-riep/invocheck/server/store"
)

// english returns a browser that asks for English pages.
func (f *panelFixture) english(t *testing.T) *browser {
	b := f.browser(t)
	b.lang = "en"
	return b
}

func (b *browser) adminLogin() {
	b.t.Helper()
	b.get("/admin/login")
	resp, body := b.post("/admin/login", url.Values{"email": {"admin@platform.test"}, "password": {testPassword}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/" {
		b.t.Fatalf("admin login: %s %s", resp.Status, body)
	}
	b.get("/admin/") // for the token
}

// apiStatus is the status of the tenant's job list with its key.
func (f *panelFixture) apiStatus(t *testing.T, slug string) int {
	t.Helper()
	req, _ := http.NewRequest("GET", f.URL+"/"+slug+"/api/v1/jobs", nil)
	req.Header.Set("Authorization", "Bearer "+f.keys[slug])
	resp, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestAdminSeparateFromTenants(t *testing.T) {
	f := newPanelServer(t, nil, true)

	b := f.english(t)
	resp, _ := b.get("/admin/")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/login" {
		t.Fatalf("logged out: %s %s", resp.Status, resp.Header.Get("Location"))
	}
	resp, body := b.get("/admin/login")
	wantStatus(t, "login page", resp, body, 200)
	if resp.Header.Get("X-Frame-Options") != "DENY" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Errorf("headers: %v", resp.Header)
	}
	resp, body = b.post("/admin/login", url.Values{"email": {"owner@acme.test"}, "password": {testPassword}})
	wantStatus(t, "an owner at the admin login", resp, body, 401)
	resp, body = b.post("/admin/login", url.Values{"email": {"admin@platform.test"}, "password": {testPassword}, "csrf": {"-"}})
	wantStatus(t, "admin login without token", resp, body, 403)

	// An administrator is no user of a tenant.
	resp, body = b.post("/acme/panel/login", url.Values{"email": {"admin@platform.test"}, "password": {testPassword}})
	wantStatus(t, "the admin at a tenant's login", resp, body, 401)
	b.adminLogin()
	resp, body = b.get("/admin/")
	wantStatus(t, "status page", resp, body, 200)
	resp, _ = b.get("/acme/panel/")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/acme/panel/login" {
		t.Errorf("the admin's session on a tenant panel: %s %s", resp.Status, resp.Header.Get("Location"))
	}
	resp, body = b.post("/acme/panel/users", url.Values{"email": {"x@acme.test"}})
	wantStatus(t, "the admin's token on a tenant panel", resp, body, 403)

	// An owner's session is no admin session.
	o := f.english(t)
	o.login("acme", "owner@acme.test")
	for _, path := range []string{"/admin/", "/admin/tenants", "/admin/domains", "/admin/tenants/acme"} {
		resp, _ = o.get(path)
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/login" {
			t.Errorf("owner on %s: %s %s", path, resp.Status, resp.Header.Get("Location"))
		}
	}
	resp, body = o.post("/admin/tenants", url.Values{"slug": {"evil"}})
	wantStatus(t, "owner's token on the admin panel", resp, body, 403)
	if _, err := f.db.TenantBySlug(context.Background(), "evil"); err == nil {
		t.Error("an owner created a tenant")
	}

	// A disabled administrator's session ends.
	admin := f.users["admin@platform.test"]
	f.db.SetUserEnabled(context.Background(), store.Platform, admin.ID, false)
	if resp, _ = b.get("/admin/"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("disabled admin: %s", resp.Status)
	}
}

func TestAdminCreateTenant(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.english(t)
	b.adminLogin()
	for _, tc := range []struct {
		slug   string
		status int
		text   string
	}{
		{"Upper", 400, "lower case letters"},
		{"-dash", 400, "lower case letters"},
		{"dash-", 400, "lower case letters"},
		{"under_score", 400, "lower case letters"},
		{strings.Repeat("a", 64), 400, "lower case letters"},
		{"", 400, "lower case letters"},
		{"admin", 400, "reserved"},
		{"shared", 400, "reserved"},
		{"healthz", 400, "reserved"},
		{"acme", 409, "exists already"},
	} {
		resp, body := b.post("/admin/tenants", url.Values{"slug": {tc.slug}, "name": {"X"}})
		wantStatus(t, "slug "+tc.slug, resp, body, tc.status)
		if !strings.Contains(body, tc.text) {
			t.Errorf("slug %q: no %q in %.300s", tc.slug, tc.text, body)
		}
	}
	resp, body := b.post("/admin/tenants", url.Values{"slug": {"gamma-2"}, "name": {"Gamma GmbH"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/tenants/gamma-2" {
		t.Fatalf("create: %s %s", resp.Status, body)
	}
	resp, body = b.get("/admin/tenants/gamma-2")
	wantStatus(t, "tenant page", resp, body, 200)
	if !strings.Contains(body, "Gamma GmbH") {
		t.Errorf("tenant page: %.500s", body)
	}
	resp, body = b.get("/admin/tenants")
	if !strings.Contains(body, `href="/admin/tenants/gamma-2"`) {
		t.Errorf("list: %.800s", body)
	}
	// The slug cannot be changed: a slug field is ignored.
	resp, body = b.post("/admin/tenants/gamma-2", url.Values{"slug": {"delta"}, "name": {"Gamma AG"}, "enabled": {"on"}, "password_login": {"on"}})
	wantStatus(t, "save", resp, body, 200)
	g, err := f.db.TenantBySlug(context.Background(), "gamma-2")
	if err != nil || g.Name != "Gamma AG" {
		t.Errorf("after save: %v %+v", err, g)
	}
	resp, body = b.get("/admin/tenants/nope")
	wantStatus(t, "unknown tenant", resp, body, 404)
}

func TestAdminDisableTenant(t *testing.T) {
	f := newPanelServer(t, nil, true)
	o := f.english(t)
	o.login("acme", "owner@acme.test")
	b := f.english(t)
	b.adminLogin()

	if s := f.apiStatus(t, "acme"); s != 200 {
		t.Fatalf("API before: %d", s)
	}
	resp, body := b.post("/admin/tenants/acme/disable", nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("disable: %s %s", resp.Status, body)
	}
	// At once, without a restart or a cache.
	if s := f.apiStatus(t, "acme"); s != 404 {
		t.Errorf("API of a disabled tenant: %d", s)
	}
	if s := f.apiStatus(t, "beta"); s != 200 {
		t.Errorf("API of beta: %d", s)
	}
	resp, body = o.get("/acme/panel/")
	wantStatus(t, "panel of a disabled tenant", resp, body, 404)
	_, body = b.get("/admin/tenants")
	if !strings.Contains(body, `action="/admin/tenants/acme/enable"`) {
		t.Errorf("list shows no enable button: %.800s", body)
	}

	resp, _ = b.post("/admin/tenants/acme/enable", nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("enable: %s", resp.Status)
	}
	if s := f.apiStatus(t, "acme"); s != 200 {
		t.Errorf("API enabled again: %d", s)
	}
	// Disabling ended the owner's session.
	if resp, _ = o.get("/acme/panel/"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("session after disable and enable: %s", resp.Status)
	}

	// The edit form disables too.
	resp, body = b.post("/admin/tenants/beta", url.Values{"name": {"Beta"}, "password_login": {"on"}})
	wantStatus(t, "save disabled", resp, body, 200)
	if s := f.apiStatus(t, "beta"); s != 404 {
		t.Errorf("API of beta disabled in the form: %d", s)
	}
	resp, body = b.post("/admin/tenants/beta/rename", nil)
	wantStatus(t, "unknown action", resp, body, 404)
}

func TestAdminTenantSettings(t *testing.T) {
	f := newPanelServer(t, func(c *config.Config) { c.Buffer.MaxTTL = config.Duration(10 * 24 * time.Hour) }, true)
	b := f.english(t)
	b.adminLogin()
	base := url.Values{"name": {"Acme"}, "enabled": {"on"}, "password_login": {"on"}}
	with := func(k, v string) url.Values {
		f := url.Values{}
		for a, b := range base {
			f[a] = b
		}
		f.Set(k, v)
		return f
	}
	for _, tc := range []struct {
		form url.Values
		text string
	}{
		{with("buffer_ttl_max", "soon"), "48h or 7d"},
		{with("buffer_ttl_max", "30s"), "48h or 7d"},
		{with("buffer_ttl_max", "11d"), "At most 10d"},
		{with("retention_days", "-1"), "0 to 3650"},
		{with("retention_days", "9999"), "0 to 3650"},
		{with("blob_provider", "ftp"), "Unknown storage"},
		{with("name", ""), "name of up to 100"},
	} {
		req := tc.form
		resp, body := b.post("/admin/tenants/acme", req)
		wantStatus(t, req.Encode(), resp, body, 400)
		if !strings.Contains(body, tc.text) {
			t.Errorf("%s: no %q in %.300s", req.Encode(), tc.text, body)
		}
	}
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	if acme.Settings.BufferTTLMax != 0 || acme.RetentionDays != 0 {
		t.Fatalf("a refused form was stored: %+v", acme)
	}

	resp, body := b.post("/admin/tenants/acme", url.Values{"name": {"Acme"}, "enabled": {"on"}, "oidc_allowed": {"on"},
		"buffer_ttl_max": {"2d"}, "retention_days": {"30"}, "blob_provider": {"s3"}})
	wantStatus(t, "save", resp, body, 200)
	acme, _ = f.db.TenantBySlug(ctx, "acme")
	if acme.Settings.BufferTTLMax != 48*time.Hour || acme.RetentionDays != 30 || acme.BlobProvider != "s3" ||
		!acme.Settings.OIDCAllowed || !acme.Settings.PasswordLoginOff || !acme.Enabled {
		t.Errorf("stored: %+v", acme)
	}
	if !strings.Contains(body, `value="2d"`) || !strings.Contains(body, `<option value="s3" selected>`) {
		t.Errorf("form after save: %.2000s", body)
	}

	// The password login of acme is off now.
	o := f.english(t)
	resp, body = o.get("/acme/panel/login")
	wantStatus(t, "login page", resp, body, 200)
	if strings.Contains(body, `name="password"`) || !strings.Contains(body, "turned off") {
		t.Errorf("login page with the password login off: %.800s", body)
	}
	resp, body = o.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {testPassword}})
	wantStatus(t, "password login off", resp, body, 403)
	o.get("/beta/panel/login")
	resp, body = o.post("/beta/panel/login", url.Values{"email": {"owner@beta.test"}, "password": {testPassword}})
	wantStatus(t, "beta's password login", resp, body, 303)

	// The owner cannot choose more than the cap.
	b.post("/admin/tenants/acme", url.Values{"name": {"Acme"}, "enabled": {"on"}, "password_login": {"on"}, "buffer_ttl_max": {"2d"}})
	o2 := f.english(t)
	o2.login("acme", "owner@acme.test")
	resp, body = o2.post("/acme/panel/settings", url.Values{"language": {"en"}, "buffer_ttl": {"3d"}})
	wantStatus(t, "owner above the cap", resp, body, 400)

	// A cap set while buffer.max_ttl was longer is shown as it applies,
	// so the form saved as shown is accepted.
	if err := f.db.UpdateTenantAdmin(ctx, acme.ID, store.TenantAdmin{Name: "Acme", Enabled: true, BufferTTLMax: 30 * 24 * time.Hour}); err != nil {
		t.Fatal(err)
	}
	_, body = b.get("/admin/tenants/acme")
	if !strings.Contains(body, `name="buffer_ttl_max" value="10d"`) {
		t.Fatalf("cap above buffer.max_ttl shown: %.3000s", body)
	}
	if !strings.Contains(body, `<a href="/admin/stats?tenant=acme">checks and documents of this tenant</a>`) {
		t.Error("the tenant's page does not link its statistics")
	}
	resp, body = b.post("/admin/tenants/acme", url.Values{"name": {"Acme"}, "password_login": {"on"}, "buffer_ttl_max": {"10d"}})
	wantStatus(t, "disable with the form as shown", resp, body, 200)
	if acme, _ = f.db.TenantBySlug(ctx, "acme"); acme.Enabled {
		t.Error("tenant still enabled")
	}
}

func TestAdminDomains(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.english(t)
	b.adminLogin()
	resp, body := b.post("/admin/domains", url.Values{"domain": {" @Acme.TEST. "}, "tenant": {"acme"}})
	wantStatus(t, "add", resp, body, 200)
	if !strings.Contains(body, "acme.test now belongs to acme") {
		t.Errorf("add: %.800s", body)
	}
	resp, body = b.post("/admin/domains", url.Values{"domain": {"acme.test"}, "tenant": {"beta"}})
	wantStatus(t, "a domain twice", resp, body, 409)
	for _, d := range []string{"", "localhost", "not a domain", "a..b", "-x.test", "x_y.test", "1.2.3.4"} {
		resp, body = b.post("/admin/domains", url.Values{"domain": {d}, "tenant": {"beta"}})
		wantStatus(t, "domain "+d, resp, body, 400)
	}
	resp, body = b.post("/admin/domains", url.Values{"domain": {"beta.test"}, "tenant": {"nope"}})
	wantStatus(t, "unknown tenant", resp, body, 400)
	b.post("/admin/domains", url.Values{"domain": {"beta.test"}, "tenant": {"beta"}})
	resp, body = b.get("/admin/domains")
	wantStatus(t, "list", resp, body, 200)
	if !strings.Contains(body, "<td>acme.test</td>") || !strings.Contains(body, "<td>beta.test</td>") {
		t.Errorf("list: %.1500s", body)
	}
	ms, _ := f.db.TenantDomains(context.Background())
	if len(ms) != 2 || ms[0].Slug != "acme" || ms[1].Slug != "beta" {
		t.Errorf("stored: %+v", ms)
	}
	resp, body = b.post("/admin/domains/acme.test/delete", nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Errorf("delete: %s %s", resp.Status, body)
	}
	// The removal is in the log of the tenant the domain was mapped to,
	// as the mapping is.
	acme, _ := f.db.TenantBySlug(context.Background(), "acme")
	if got := f.actions(t, store.AuditFilter{Tenant: acme.ID}); len(got) < 2 || got[len(got)-2] != "domain.change admin@platform.test acme.test" ||
		got[len(got)-1] != "domain.change admin@platform.test acme.test" {
		t.Errorf("acme's log: %q", got)
	}
	resp, body = b.post("/admin/domains/acme.test/delete", nil)
	wantStatus(t, "delete twice", resp, body, 404)
	resp, body = b.post("/admin/domains", url.Values{"domain": {"acme.test"}, "tenant": {"beta"}})
	wantStatus(t, "map again to another tenant", resp, body, 200)
}

func TestAdminCSRF(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.english(t)
	b.adminLogin()
	for _, path := range []string{"/admin/tenants", "/admin/tenants/acme", "/admin/tenants/acme/disable", "/admin/domains", "/admin/domains/x.test/delete", "/admin/logout"} {
		resp, body := b.post(path, url.Values{"csrf": {"-"}, "slug": {"x"}, "domain": {"x.test"}, "tenant": {"acme"}, "name": {"x"}})
		wantStatus(t, path+" without token", resp, body, 403)
		resp, body = b.post(path, url.Values{"csrf": {"wrong"}, "slug": {"x"}, "domain": {"x.test"}, "tenant": {"acme"}, "name": {"x"}})
		wantStatus(t, path+" with a wrong token", resp, body, 403)
	}
	if s := f.apiStatus(t, "acme"); s != 200 {
		t.Errorf("acme was changed without a token: %d", s)
	}
	// Logged out, a form is refused too.
	l := f.browser(t)
	resp, body := l.post("/admin/tenants", url.Values{"slug": {"x"}})
	wantStatus(t, "logged out", resp, body, 403)
}

func TestAdminStatusAndSubdomain(t *testing.T) {
	f := newPanelServer(t, func(c *config.Config) {
		c.Tenancy = config.Tenancy{Addressing: "subdomain", BaseDomain: "example.com"}
	}, true)
	b := f.english(t)
	b.host = "admin.example.com"
	resp, _ := b.get("/")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("logged out: %s %s", resp.Status, resp.Header.Get("Location"))
	}
	b.get("/login")
	resp, body := b.post("/login", url.Values{"email": {"admin@platform.test"}, "password": {testPassword}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/" {
		t.Fatalf("login: %s %s", resp.Status, body)
	}
	resp, body = b.get("/")
	wantStatus(t, "status", resp, body, 200)
	for _, want := range []string{`href="/static/panel.css"`, `href="/tenants"`, "Jobs waiting", "all-in-one"} {
		if !strings.Contains(body, want) {
			t.Errorf("status page has no %q: %.1500s", want, body)
		}
	}
	// In subdomain mode /admin on a tenant's host is the tenant's path.
	b.host = "acme.example.com"
	resp, _ = b.get("/admin/")
	if resp.StatusCode == http.StatusOK {
		t.Errorf("/admin/ on a tenant host: %s", resp.Status)
	}
}

func TestAdminCreateOwner(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.english(t)
	b.adminLogin()
	b.post("/admin/tenants", url.Values{"slug": {"gamma"}})
	resp, body := b.get("/admin/tenants/gamma")
	if !strings.Contains(body, "<code>/gamma/</code>") {
		t.Errorf("no address: %.1500s", body)
	}
	resp, body = b.post("/admin/tenants/gamma/owners", url.Values{"email": {"no address"}})
	wantStatus(t, "bad e-mail", resp, body, 400)
	resp, body = b.post("/admin/tenants/gamma/owners", url.Values{"email": {"Ann@Gamma.test"}})
	wantStatus(t, "owner", resp, body, 200)
	m := regexp.MustCompile(`<div class="secret"><code>([A-Za-z0-9]{20})</code>`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no password shown: %.1500s", body)
	}
	resp, body = b.post("/admin/tenants/gamma/owners", url.Values{"email": {"ann@gamma.test"}})
	wantStatus(t, "owner twice", resp, body, 409)

	// The owner logs in to gamma's panel with it, and only there.
	o := f.english(t)
	o.get("/gamma/panel/login")
	resp, body = o.post("/gamma/panel/login", url.Values{"email": {"ann@gamma.test"}, "password": {m[1]}})
	wantStatus(t, "owner's login", resp, body, 303)
	resp, body = o.get("/gamma/panel/users")
	wantStatus(t, "owner's users page", resp, body, 200)
	o.get("/acme/panel/login")
	resp, body = o.post("/acme/panel/login", url.Values{"email": {"ann@gamma.test"}, "password": {m[1]}})
	wantStatus(t, "gamma's owner at acme", resp, body, 401)
}

// The administrator's logout needs the token, removes the session row and
// clears the cookie; a copy of the old cookie opens nothing.
func TestAdminLogout(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.english(t)
	b.get("/admin/login")
	resp, body := b.post("/admin/login", url.Values{"email": {"admin@platform.test"}, "password": {testPassword}})
	wantStatus(t, "admin login", resp, body, 303)
	var session *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == panel.SessionCookie {
			session = c
		}
	}
	if session == nil {
		t.Fatalf("no session cookie: %v", resp.Header["Set-Cookie"])
	}
	b.get("/admin/") // for the token
	id := sessionIDOf(session.Value)
	if _, err := f.db.SessionByID(context.Background(), id); err != nil {
		t.Fatalf("session row: %v", err)
	}
	resp, body = b.post("/admin/logout", url.Values{"csrf": {"-"}})
	wantStatus(t, "logout without token", resp, body, 403)
	resp, body = b.post("/admin/logout", nil)
	wantStatus(t, "logout", resp, body, 303)
	if loc := resp.Header.Get("Location"); loc != "/admin/login" {
		t.Errorf("logout redirects to %q", loc)
	}
	cleared := false
	for _, c := range resp.Cookies() {
		cleared = cleared || (c.Name == panel.SessionCookie && c.Value == "" && c.MaxAge < 0)
	}
	if !cleared {
		t.Errorf("the session cookie is not cleared: %v", resp.Header["Set-Cookie"])
	}
	if _, err := f.db.SessionByID(context.Background(), id); err != store.ErrNotFound {
		t.Errorf("session row after logout: %v", err)
	}
	if resp, _ = b.get("/admin/"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("after logout: %s", resp.Status)
	}
	b2 := f.browser(t)
	u, _ := url.Parse(f.URL)
	b2.c.Jar.SetCookies(u, []*http.Cookie{{Name: panel.SessionCookie, Value: session.Value, Path: "/", Secure: true}})
	if resp, _ = b2.get("/admin/"); resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/admin/login" {
		t.Errorf("old cookie after logout: %s %s", resp.Status, resp.Header.Get("Location"))
	}
}

// The tenant's page counts its jobs by state; the verdict counts of the
// same query are not states and were shown as raw text keys.
func TestAdminTenantJobCountsAreStates(t *testing.T) {
	f := newPanelServer(t, nil, true)
	m := f.english(t)
	m.login("acme", "member@acme.test")
	uploadInvoice(t, m, "acme")
	b := f.english(t)
	b.adminLogin()
	resp, body := b.get("/admin/tenants/acme")
	wantStatus(t, "tenant page", resp, body, 200)
	if strings.Contains(body, "verdict:") || strings.Contains(body, "state.") {
		t.Errorf("tenant page shows a text key: %.4000s", body)
	}
	if !strings.Contains(body, "done 1") {
		t.Errorf("tenant page does not count the done job: %.4000s", body)
	}
}

// The status page names the database driver and the leases of the
// periodic tasks with their holders.
func TestAdminStatusDatabase(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.english(t)
	b.adminLogin()
	_, body := b.get("/admin/")
	if !strings.Contains(body, "No periodic task has run under a lease yet.") || !strings.Contains(body, "<dd>"+f.db.Driver()+"</dd>") {
		t.Fatalf("status page without the database tile:\n%s", body)
	}
	if _, ok, err := f.db.HoldLease(context.Background(), "panel.sweep", "gw-2/17/abc", time.Hour); err != nil || !ok {
		t.Fatal(ok, err)
	}
	_, body = b.get("/admin/")
	if !strings.Contains(body, "<td>panel.sweep</td><td><code>gw-2/17/abc</code></td>") {
		t.Fatalf("lease not listed:\n%s", body)
	}
}
