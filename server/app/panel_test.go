package app

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/panel"
	"github.com/tim-riep/invocheck/server/store"
)

// cheap are password parameters that keep the tests fast.
var cheap = auth.Params{Memory: 1024, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}

const testPassword = "correct horse battery"

// panelFixture is a TLS server with the panel and users in acme (owner,
// member) and beta (owner).
type panelFixture struct {
	*httptest.Server
	db    *store.DB
	jobs  *jobs.Manager
	cb    *callback.Deliverer
	keys  map[string]string
	users map[string]*store.User // by e-mail address
	clock *clock
	logs  *syncBuffer // the server's log
	pn    *panel.Panel
	admin *panel.Admin
}

// syncBuffer is a bytes.Buffer safe for concurrent writes.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func newPanelServer(t *testing.T, mod func(*config.Config), tls bool) *panelFixture {
	t.Helper()
	return newPanelServerWith(t, mod, tls, nil)
}

// newPanelServerWith is newPanelServer with the worker w (nil: the local
// worker).
func newPanelServerWith(t *testing.T, mod func(*config.Config), tls bool, w checker.Worker) *panelFixture {
	t.Helper()
	return newPanelServerDeps(t, mod, tls, w, nil)
}

// newPanelServerDeps is newPanelServerWith with the dependencies changed
// by deps (if not nil) before the server is made.
func newPanelServerDeps(t *testing.T, mod func(*config.Config), tls bool, w checker.Worker, deps func(*Deps)) *panelFixture {
	t.Helper()
	c := testConfig(mod)
	d, db, keys := testDeps(t, c, w)
	if deps != nil {
		deps(&d)
	}
	clk := clockOf(db)
	logs := &syncBuffer{}
	d.Log = testLogger(logs)
	pn := panel.New(panel.Options{
		DB: db, Worker: d.Worker, Jobs: d.Jobs, InsecureCookies: c.HTTP.InsecureCookies, SyncTimeout: c.HTTP.SyncTimeout.D(),
		BufferTTL: c.Buffer.TTL.D(), BufferMaxTTL: c.Buffer.MaxTTL.D(), Password: cheap, Log: d.Log,
		OIDC: NewOIDC(c, db, d.Log), Origin: Origin(c), Batch: BatchLimits(c), ShareURL: ShareURL(c),
	})
	d.Panel = pn
	if d.Callbacks != nil {
		pn.SetCallbacks(d.Callbacks)
	}
	d.Admin = NewAdmin(c, pn, d.Worker, d.Jobs)
	d.Shared = NewShared(c, pn, testSharedDelay)
	var s *httptest.Server
	if tls {
		s = httptest.NewTLSServer(New(c, d))
	} else {
		s = httptest.NewServer(New(c, d))
	}
	t.Cleanup(s.Close)
	f := &panelFixture{Server: s, db: db, jobs: d.Jobs, cb: d.Callbacks, keys: keys, users: map[string]*store.User{}, clock: clk, logs: logs,
		pn: pn, admin: d.Admin.(*panel.Admin)}
	ctx := context.Background()
	for _, u := range []struct{ slug, email, role string }{
		{"acme", "owner@acme.test", store.RoleOwner},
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
	return f
}

// browser is a client with a cookie jar that does not follow redirects.
type browser struct {
	t    *testing.T
	f    *panelFixture
	c    *http.Client
	csrf string // the token of the last page with a form
	host string // if set, the Host of every request
	lang string // if set, the Accept-Language of every request
}

func (f *panelFixture) browser(t *testing.T) *browser {
	jar, _ := cookiejar.New(nil)
	c := *f.Client() // a copy: the server's client is shared
	c.Jar = jar
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &browser{t: t, f: f, c: &c}
}

var csrfField = regexp.MustCompile(`name="csrf" value="([^"]+)"`)

func (b *browser) do(req *http.Request) (*http.Response, string) {
	b.t.Helper()
	if b.host != "" {
		req.Host = b.host
	}
	if b.lang != "" {
		req.Header.Set("Accept-Language", b.lang)
	}
	resp, err := b.c.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if m := csrfField.FindSubmatch(body); m != nil {
		b.csrf = string(m[1])
	}
	return resp, string(body)
}

func (b *browser) get(path string) (*http.Response, string) {
	req, _ := http.NewRequest("GET", b.f.URL+path, nil)
	return b.do(req)
}

// post sends a form; the token of the last page is added unless form has
// a csrf already ("-" sends none).
func (b *browser) post(path string, form url.Values) (*http.Response, string) {
	if form == nil {
		form = url.Values{}
	}
	switch form.Get("csrf") {
	case "":
		form.Set("csrf", b.csrf)
	case "-":
		form.Del("csrf")
	}
	req, _ := http.NewRequest("POST", b.f.URL+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return b.do(req)
}

func (b *browser) login(slug, email string) {
	b.t.Helper()
	b.get("/" + slug + "/panel/login")
	resp, body := b.post("/"+slug+"/panel/login", url.Values{"email": {email}, "password": {testPassword}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/"+slug+"/panel/" {
		b.t.Fatalf("login %s at %s: %s %s", email, slug, resp.Status, body)
	}
	b.get("/" + slug + "/panel/") // for the token
}

func wantStatus(t *testing.T, what string, resp *http.Response, body string, status int) {
	t.Helper()
	if resp.StatusCode != status {
		t.Errorf("%s: %s, want %d\n%.400s", what, resp.Status, status, body)
	}
}

func TestPanelLoginFlow(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)

	resp, _ := b.get("/acme/panel/")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/acme/panel/login" {
		t.Fatalf("logged out dashboard: %s %s", resp.Status, resp.Header.Get("Location"))
	}
	resp, body := b.get("/acme/panel/login")
	wantStatus(t, "login page", resp, body, 200)
	for k, v := range map[string]string{
		"X-Frame-Options": "DENY", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "same-origin", "Cache-Control": "no-store",
	} {
		if resp.Header.Get(k) != v {
			t.Errorf("%s: %q", k, resp.Header.Get(k))
		}
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("CSP %q", csp)
	}

	// The login form has its own token.
	resp, body = b.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {testPassword}, "csrf": {"-"}})
	wantStatus(t, "login without token", resp, body, 403)
	resp, body = b.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {"wrong password"}})
	wantStatus(t, "wrong password", resp, body, 401)
	resp, body = b.post("/acme/panel/login", url.Values{"email": {"owner@beta.test"}, "password": {testPassword}})
	wantStatus(t, "user of beta at acme", resp, body, 401)

	loginToken := b.csrf
	resp, body = b.post("/acme/panel/login", url.Values{"email": {"Owner@Acme.test"}, "password": {testPassword}})
	wantStatus(t, "login", resp, body, 303)
	var session *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == panel.SessionCookie {
			session = c
		}
	}
	if session == nil {
		t.Fatalf("no session cookie: %v", resp.Header["Set-Cookie"])
	}
	if !session.Secure || !session.HttpOnly || session.SameSite != http.SameSiteLaxMode || session.Path != "/" || session.Domain != "" {
		t.Errorf("cookie flags: %+v", session)
	}
	// A login form opened before the login still works.
	resp, body = b.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {testPassword}, "csrf": {loginToken}})
	wantStatus(t, "second login", resp, body, 303)
	// It replaced the first session (a new id on every login).
	first := session
	for _, c := range resp.Cookies() {
		if c.Name == panel.SessionCookie {
			session = c
		}
	}
	if session.Value == first.Value {
		t.Error("the second login kept the session id")
	}
	if _, err := f.db.SessionByID(context.Background(), sessionIDOf(first.Value)); err != store.ErrNotFound {
		t.Errorf("first session after the second login: %v", err)
	}
	resp, body = b.get("/acme/panel/")
	wantStatus(t, "dashboard", resp, body, 200)
	if !strings.Contains(body, "owner@acme.test") {
		t.Error("dashboard does not name the user")
	}
	resp, _ = b.get("/acme/panel/static/panel.css")
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/css") {
		t.Errorf("stylesheet: %s %s", resp.Status, resp.Header.Get("Content-Type"))
	}

	// Logout needs the token, and removes the session row.
	id := sessionIDOf(session.Value)
	if _, err := f.db.SessionByID(context.Background(), id); err != nil {
		t.Fatalf("session row: %v", err)
	}
	resp, body = b.post("/acme/panel/logout", url.Values{"csrf": {"-"}})
	wantStatus(t, "logout without token", resp, body, 403)
	resp, body = b.post("/acme/panel/logout", nil)
	wantStatus(t, "logout", resp, body, 303)
	if _, err := f.db.SessionByID(context.Background(), id); err != store.ErrNotFound {
		t.Errorf("session row after logout: %v", err)
	}
	// The old cookie is worth nothing now.
	b2 := f.browser(t)
	u, _ := url.Parse(f.URL)
	b2.c.Jar.SetCookies(u, []*http.Cookie{{Name: panel.SessionCookie, Value: session.Value, Path: "/", Secure: true}})
	resp, _ = b2.get("/acme/panel/")
	if resp.StatusCode != http.StatusSeeOther {
		t.Errorf("old cookie after logout: %s", resp.Status)
	}
}

func sessionIDOf(value string) string {
	return panel.SessionID(value)
}

func TestPanelInsecureCookies(t *testing.T) {
	f := newPanelServer(t, func(c *config.Config) { c.HTTP.InsecureCookies = true }, false)
	b := f.browser(t)
	b.get("/acme/panel/login")
	resp, body := b.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {testPassword}})
	wantStatus(t, "login", resp, body, 303)
	var found bool
	for _, c := range resp.Cookies() {
		if c.Name == "invocheck_session" {
			found = true
			if c.Secure || !c.HttpOnly {
				t.Errorf("insecure cookie flags: %+v", c)
			}
		}
	}
	if !found {
		t.Fatalf("no invocheck_session cookie: %v", resp.Header["Set-Cookie"])
	}
	resp, body = b.get("/acme/panel/")
	wantStatus(t, "dashboard", resp, body, 200)
}

func TestPanelCSRF(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	before, _ := f.db.APIKeys(ctx, acme.ID)

	resp, body := b.post("/acme/panel/keys", url.Values{"name": {"x"}, "csrf": {"-"}})
	wantStatus(t, "no token", resp, body, 403)
	resp, body = b.post("/acme/panel/keys", url.Values{"name": {"x"}, "csrf": {"wrong"}})
	wantStatus(t, "wrong token", resp, body, 403)
	if ks, _ := f.db.APIKeys(ctx, acme.ID); len(ks) != len(before) {
		t.Fatal("a key was created without a valid token")
	}
	for _, path := range []string{"/acme/panel/secret", "/acme/panel/settings", "/acme/panel/users", "/acme/panel/upload"} {
		resp, body = b.post(path, url.Values{"csrf": {"-"}})
		wantStatus(t, path+" without token", resp, body, 403)
	}

	// With the token the key is created and shown once; it works on the API.
	resp, body = b.post("/acme/panel/keys", url.Values{"name": {"ci"}, "days": {"30"}})
	wantStatus(t, "create key", resp, body, 200)
	key := regexp.MustCompile(`<code>(ick_[a-z0-9]+_[A-Za-z0-9]+)</code>`).FindStringSubmatch(body)
	if key == nil {
		t.Fatalf("key not shown: %.600s", body)
	}
	req, _ := http.NewRequest("GET", f.URL+"/acme/api/v1/jobs", nil)
	req.Header.Set("Authorization", "Bearer "+key[1])
	r, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Errorf("new key on the API: %s", r.Status)
	}
	resp, body = b.get("/acme/panel/keys")
	if strings.Contains(body, key[1]) {
		t.Error("the key is shown again")
	}
	ks, _ := f.db.APIKeys(ctx, acme.ID)
	var id int64
	for _, k := range ks {
		if k.Name == "ci" {
			id = k.ID
		}
	}
	resp, body = b.post("/acme/panel/keys/"+strconv.FormatInt(id, 10)+"/revoke", nil)
	wantStatus(t, "revoke", resp, body, 303)
	r, _ = f.Client().Do(req)
	r.Body.Close()
	if r.StatusCode != 403 {
		t.Errorf("revoked key on the API: %s", r.Status)
	}
}

func TestPanelMemberCannotManage(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.login("acme", "member@acme.test")
	for _, path := range []string{"/acme/panel/users", "/acme/panel/keys", "/acme/panel/secret", "/acme/panel/settings"} {
		resp, body := b.get(path)
		wantStatus(t, "member GET "+path, resp, body, 403)
		resp, body = b.post(path, url.Values{"email": {"x@acme.test"}, "name": {"x"}})
		wantStatus(t, "member POST "+path, resp, body, 403)
	}
	owner := f.users["owner@acme.test"]
	resp, body := b.post("/acme/panel/users/"+strconv.FormatInt(owner.ID, 10)+"/disable", nil)
	wantStatus(t, "member disables owner", resp, body, 403)
	for _, path := range []string{"/acme/panel/", "/acme/panel/upload", "/acme/panel/jobs", "/acme/panel/api"} {
		resp, body := b.get(path)
		wantStatus(t, "member GET "+path, resp, body, 200)
		if strings.Contains(body, "/acme/panel/users") {
			t.Errorf("%s: members see the link to users", path)
		}
	}
}

// A session is valid only on the prefix of its tenant, and no page lets
// one tenant reach the objects of another by id.
func TestPanelTenantIsolation(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	beta, _ := f.db.TenantBySlug(ctx, "beta")

	// A job, a key and a user of beta.
	bb := f.browser(t)
	bb.login("beta", "owner@beta.test")
	jobID := uploadInvoice(t, bb, "beta")
	_, hash, hint := auth.NewAPIKey(beta.KeyPrefix)
	betaKey, _ := f.db.CreateAPIKey(ctx, beta.ID, "beta key", hash, hint, nil)
	betaUser := f.users["owner@beta.test"]

	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	resp, _ := b.get("/beta/panel/")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/beta/panel/login" {
		t.Errorf("acme session at beta: %s %s", resp.Status, resp.Header.Get("Location"))
	}
	resp, body := b.post("/beta/panel/keys", url.Values{"name": {"x"}})
	wantStatus(t, "acme session POST at beta", resp, body, 403)
	b.get("/acme/panel/")

	for _, path := range []string{
		"/acme/panel/jobs/" + jobID, "/acme/panel/jobs/" + jobID + "/invoice.xml",
		"/acme/panel/jobs/" + jobID + "/report.html", "/acme/panel/jobs/" + jobID + "/report.json",
	} {
		resp, body := b.get(path)
		wantStatus(t, "GET "+path, resp, body, 404)
	}
	for _, path := range []string{
		"/acme/panel/jobs/" + jobID + "/delete",
		"/acme/panel/users/" + strconv.FormatInt(betaUser.ID, 10) + "/disable",
		"/acme/panel/users/" + strconv.FormatInt(betaUser.ID, 10) + "/password",
		"/acme/panel/keys/" + strconv.FormatInt(betaKey.ID, 10) + "/revoke",
	} {
		resp, body := b.post(path, nil)
		wantStatus(t, "POST "+path, resp, body, 404)
	}
	if _, err := f.jobs.Get(ctx, beta.ID, jobID); err != nil {
		t.Errorf("beta's job: %v", err)
	}
	if u, _ := f.db.User(ctx, beta.ID, betaUser.ID); !u.Enabled || u.PasswordHash != betaUser.PasswordHash {
		t.Error("beta's user was changed")
	}
	if k, _ := f.db.APIKeyByHash(ctx, beta.ID, hash); k.RevokedAt != nil {
		t.Error("beta's key was revoked")
	}
	// beta's session still works.
	resp, body = bb.get("/beta/panel/jobs/" + jobID)
	wantStatus(t, "beta's own job", resp, body, 200)
}

// uploadInvoice checks the valid case through the upload page and returns
// the job id.
func uploadInvoice(t *testing.T, b *browser, slug string) string {
	t.Helper()
	b.get("/" + slug + "/panel/upload")
	ct, body := multipartBody(t, map[string]string{"csrf": b.csrf, "lang": "en"}, read(t, validCase))
	req, _ := http.NewRequest("POST", b.f.URL+"/"+slug+"/panel/upload", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", ct)
	resp, rb := b.do(req)
	loc := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "/"+slug+"/panel/jobs/") {
		t.Fatalf("upload: %s %s %.400s", resp.Status, loc, rb)
	}
	return strings.TrimPrefix(loc, "/"+slug+"/panel/jobs/")
}

func TestPanelUploadAndJobs(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.login("acme", "member@acme.test")
	id := uploadInvoice(t, b, "acme")

	resp, body := b.get("/acme/panel/jobs/" + id)
	wantStatus(t, "job page", resp, body, 200)
	if !strings.Contains(body, `class="verdict valid"`) || !strings.Contains(body, "report.html") {
		t.Errorf("job page: %.800s", body)
	}
	resp, body = b.get("/acme/panel/jobs/" + id + "/report.html")
	wantStatus(t, "report", resp, body, 200)
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.HasPrefix(csp, "sandbox") || !strings.Contains(csp, "frame-ancestors 'self'") {
		t.Errorf("report CSP %q", csp)
	}
	if resp.Header.Get("X-Frame-Options") != "SAMEORIGIN" || !strings.Contains(body, "<html") {
		t.Errorf("report: %s %.200s", resp.Header.Get("X-Frame-Options"), body)
	}
	// The report needs nothing from outside: no scripts, no external
	// resources, so the sandbox and the policy do not break it. (Links
	// the invoice names, BT-124, are only links.)
	for _, bad := range []string{"<script", `src="http`, "<link", "@import"} {
		if strings.Contains(strings.ToLower(body), bad) {
			t.Errorf("the report contains %s", bad)
		}
	}
	resp, body = b.get("/acme/panel/jobs/" + id + "/invoice.xml")
	wantStatus(t, "invoice", resp, body, 200)
	if !strings.HasPrefix(resp.Header.Get("Content-Disposition"), "attachment") || body != string(read(t, validCase)) {
		t.Errorf("invoice download: %q", resp.Header.Get("Content-Disposition"))
	}
	// The client's own XML is never a page of the panel's origin.
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") || !strings.Contains(csp, "default-src 'none'") {
		t.Errorf("invoice download CSP: %q", csp)
	}
	resp, body = b.get("/acme/panel/jobs")
	if !strings.Contains(body, id) {
		t.Errorf("jobs list without the job: %.600s", body)
	}
	resp, body = b.get("/acme/panel/")
	if !strings.Contains(body, "/acme/panel/jobs/"+id) {
		t.Error("dashboard without the job")
	}
	resp, body = b.get("/acme/panel/jobs/nosuchjob")
	wantStatus(t, "unknown job", resp, body, 404)

	b.get("/acme/panel/jobs/" + id)
	resp, body = b.post("/acme/panel/jobs/"+id+"/delete", nil)
	wantStatus(t, "delete", resp, body, 303)
	resp, body = b.get("/acme/panel/jobs/" + id)
	wantStatus(t, "deleted job", resp, body, 404)
}

// A file of a job that the buffer has but cannot open (here an object
// that reads as sealed in a buffer in the clear: no keys) is the server's
// error, logged, not a file not found; a file the buffer does not have is
// not found (review BC1).
func TestPanelJobFileBufferError(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.login("acme", "member@acme.test")
	id := uploadInvoice(t, b, "acme")
	dir := filepath.Join(f.jobs.Buffer().Dir(), "acme", id)
	if err := os.WriteFile(filepath.Join(dir, "invoice.xml"), []byte("\x00ICS\x02 written past the buffer"), 0o600); err != nil {
		t.Fatal(err)
	}
	resp, body := b.get("/acme/panel/jobs/" + id + "/invoice.xml")
	wantStatus(t, "an input that cannot be opened", resp, body, 500)
	if !strings.Contains(f.logs.String(), "/acme/panel/jobs/"+id+"/invoice.xml") {
		t.Errorf("the error is not logged: %s", f.logs.String())
	}
	if err := os.Remove(filepath.Join(dir, "report.html")); err != nil {
		t.Fatal(err)
	}
	resp, body = b.get("/acme/panel/jobs/" + id + "/report.html")
	wantStatus(t, "a report not in the buffer", resp, body, 404)
}

// TestPanelJobFilters: the job list filters by mode, state and verdict,
// ignores unknown values, and its next page keeps the filters.
func TestPanelJobFilters(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.english(t)
	b.login("acme", "member@acme.test")
	id := uploadInvoice(t, b, "acme")
	list := func(q string) string {
		t.Helper()
		resp, body := b.get("/acme/panel/jobs" + q)
		wantStatus(t, "jobs "+q, resp, body, 200)
		return body
	}
	for q, want := range map[string]bool{
		"":                             true,
		"?verdict=valid":               true,
		"?verdict=invalid":             false,
		"?mode=sync&state=done":        true,
		"?mode=poll":                   false,
		"?state=failed":                false,
		"?mode=nonsense&verdict=bogus": true, // unknown values are no filter
		"?mode=sync&verdict=valid&x=1": true,
		"?mode=callback&verdict=valid": false,
	} {
		if got := strings.Contains(list(q), "/acme/panel/jobs/"+id); got != want {
			t.Errorf("jobs%s lists the job: %v, want %v", q, got, want)
		}
	}
	body := list("?mode=sync&verdict=valid")
	for _, s := range []string{`<option value="sync" selected>synchronous</option>`, `<option value="valid" selected>valid</option>`,
		`<td>synchronous</td>`, `href="/acme/panel/jobs">Show all</a>`} {
		if !strings.Contains(body, s) {
			t.Errorf("filtered list has no %q", s)
		}
	}
	if strings.Contains(list(""), "Show all") {
		t.Error("an unfiltered list offers to show all")
	}
	// The dashboard's counts link to the list filtered to them.
	_, body = b.get("/acme/panel/")
	for _, s := range []string{`<a href="/acme/panel/jobs?state=done">1</a>`, `<a href="/acme/panel/jobs?state=queued">0</a>`,
		`<a href="/acme/panel/jobs?state=done&amp;verdict=valid">1</a>`} {
		if !strings.Contains(body, s) {
			t.Errorf("dashboard has no %q", s)
		}
	}

	// 60 more done poll jobs: the first page of the poll jobs has a
	// next link with the filter.
	ctx := context.Background()
	acme := mustTenant(t, f.db, "acme")
	for i := range 60 {
		j := &store.Job{ID: fmt.Sprintf("p%025d", i), TenantID: acme.ID, Mode: store.ModePoll, State: store.StateDone, ExpiresAt: time.Now().Add(time.Hour)}
		j.Summary.Verdict = "invalid"
		if err := f.db.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	body = list("?mode=poll&verdict=invalid")
	m := regexp.MustCompile(`href="/acme/panel/jobs\?([^"]+)">Older checks`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no next page: %.600s", body)
	}
	next, err := url.ParseQuery(html.UnescapeString(m[1]))
	if err != nil || next.Get("mode") != "poll" || next.Get("verdict") != "invalid" || next.Get("before") == "" || next.Has("state") {
		t.Errorf("next page %q %v", m[1], err)
	}
	if body := list("?" + next.Encode()); strings.Count(body, "/acme/panel/jobs/p") != 10 || strings.Contains(body, id) {
		t.Errorf("the second page of poll jobs has %d of them", strings.Count(body, "/acme/panel/jobs/p"))
	}
	// The first page's last job deleted meanwhile: the link still
	// shows the second page, as its cursor holds the job's time.
	last, _, _ := strings.Cut(next.Get("before"), ".")
	if err := f.db.DeleteJob(ctx, acme.ID, last); err != nil {
		t.Fatal(err)
	}
	if body := list("?" + next.Encode()); strings.Count(body, "/acme/panel/jobs/p") != 10 {
		t.Errorf("the second page after a delete has %d poll jobs", strings.Count(body, "/acme/panel/jobs/p"))
	}
}

func TestPanelUsers(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	b.get("/acme/panel/users")

	resp, body := b.post("/acme/panel/users", url.Values{"email": {"new@acme.test"}, "role": {"member"}, "password": {"short"}})
	wantStatus(t, "short password", resp, body, 400)
	resp, body = b.post("/acme/panel/users", url.Values{"email": {"new@acme.test"}, "role": {"member"}})
	wantStatus(t, "create", resp, body, 200)
	pw := regexp.MustCompile(`<code>([A-Za-z0-9]{20})</code>`).FindStringSubmatch(body)
	if pw == nil {
		t.Fatalf("generated password not shown: %.600s", body)
	}
	resp, body = b.post("/acme/panel/users", url.Values{"email": {"new@acme.test"}, "role": {"member"}})
	wantStatus(t, "duplicate", resp, body, 409)

	// The new user logs in, then is disabled: the session ends.
	nb := f.browser(t)
	nb.get("/acme/panel/login")
	resp, body = nb.post("/acme/panel/login", url.Values{"email": {"new@acme.test"}, "password": {pw[1]}})
	wantStatus(t, "new user login", resp, body, 303)
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	nu, _ := f.db.UserByEmail(ctx, acme.ID, "new@acme.test")
	resp, body = b.post("/acme/panel/users/"+strconv.FormatInt(nu.ID, 10)+"/disable", nil)
	wantStatus(t, "disable", resp, body, 303)
	resp, _ = nb.get("/acme/panel/")
	if resp.StatusCode != http.StatusSeeOther {
		t.Errorf("disabled user's session: %s", resp.Status)
	}
	// An owner cannot disable themselves.
	b.get("/acme/panel/users")
	resp, body = b.post("/acme/panel/users/"+strconv.FormatInt(f.users["owner@acme.test"].ID, 10)+"/disable", nil)
	wantStatus(t, "disable self", resp, body, 400)

	// A new password ends the member's sessions.
	mb := f.browser(t)
	mb.login("acme", "member@acme.test")
	resp, body = b.post("/acme/panel/users/"+strconv.FormatInt(f.users["member@acme.test"].ID, 10)+"/password", nil)
	wantStatus(t, "reset", resp, body, 200)
	if regexp.MustCompile(`<code>([A-Za-z0-9]{20})</code>`).FindStringSubmatch(body) == nil {
		t.Error("new password not shown")
	}
	resp, _ = mb.get("/acme/panel/")
	if resp.StatusCode != http.StatusSeeOther {
		t.Errorf("member's session after reset: %s", resp.Status)
	}

	// An owner's new password of their own ends their other sessions,
	// not the one that set it.
	ob := f.browser(t)
	ob.login("acme", "owner@acme.test")
	b.get("/acme/panel/users")
	resp, body = b.post("/acme/panel/users/"+strconv.FormatInt(f.users["owner@acme.test"].ID, 10)+"/password", nil)
	wantStatus(t, "own reset", resp, body, 200)
	if resp, _ = ob.get("/acme/panel/"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("owner's other session after their own reset: %s", resp.Status)
	}
	if resp, _ = b.get("/acme/panel/"); resp.StatusCode != http.StatusOK {
		t.Errorf("owner's session that reset the password: %s", resp.Status)
	}
}

func TestPanelSecretAndSettings(t *testing.T) {
	f := newPanelServer(t, func(c *config.Config) { c.Buffer.MaxTTL = config.Duration(72 * time.Hour) }, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	b := f.browser(t)
	b.login("acme", "owner@acme.test")

	b.get("/acme/panel/secret")
	resp, body := b.post("/acme/panel/secret", nil)
	wantStatus(t, "new secret", resp, body, 200)
	secret, _ := f.db.TenantCallbackSecret(ctx, acme.ID)
	if len(secret) < 32 || !strings.Contains(body, secret) {
		t.Fatalf("secret %q not shown", secret)
	}
	if _, body = b.get("/acme/panel/secret"); strings.Contains(body, secret) {
		t.Error("the secret is shown again")
	}

	b.get("/acme/panel/settings")
	resp, body = b.post("/acme/panel/settings", url.Values{"language": {"en"}, "buffer_ttl": {"4d"}})
	wantStatus(t, "TTL over the cap", resp, body, 400)
	resp, body = b.post("/acme/panel/settings", url.Values{"language": {"fr"}, "buffer_ttl": {""}})
	wantStatus(t, "bad language", resp, body, 400)
	resp, body = b.post("/acme/panel/settings", url.Values{"language": {"en"}, "buffer_ttl": {"2d"}})
	wantStatus(t, "save", resp, body, 200)
	tn, _ := f.db.Tenant(ctx, acme.ID)
	if tn.Language != "en" || tn.Settings.BufferTTL != 48*time.Hour {
		t.Errorf("settings: %s %s", tn.Language, tn.Settings.BufferTTL)
	}
	// A choice made while buffer.max_ttl was longer is shown capped, so
	// the form saved as shown is accepted.
	if err := f.db.SetTenantBufferTTL(ctx, acme.ID, 30*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	_, body = b.get("/acme/panel/settings")
	m := regexp.MustCompile(`name="buffer_ttl" value="([^"]*)"`).FindStringSubmatch(body)
	if m == nil || m[1] != "3d" {
		t.Fatalf("TTL shown above the cap: %v", m)
	}
	resp, body = b.post("/acme/panel/settings", url.Values{"language": {"en"}, "buffer_ttl": {m[1]}})
	wantStatus(t, "save as shown", resp, body, 200)
	resp, body = b.post("/acme/panel/settings", url.Values{"language": {"de"}, "buffer_ttl": {""}})
	wantStatus(t, "reset TTL", resp, body, 200)
	if tn, _ = f.db.Tenant(ctx, acme.ID); tn.Settings.BufferTTL != 0 || tn.Language != "de" {
		t.Errorf("settings after reset: %s %s", tn.Language, tn.Settings.BufferTTL)
	}
}

func TestPanelLoginRateLimit(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.get("/acme/panel/login")
	for i := range 5 {
		resp, body := b.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {"wrong " + strconv.Itoa(i)}})
		wantStatus(t, "wrong password", resp, body, 401)
	}
	resp, body := b.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {testPassword}})
	wantStatus(t, "limited", resp, body, 429)
	// Another user from another tenant is not limited by it (the address
	// has attempts left).
	b.get("/beta/panel/login")
	resp, body = b.post("/beta/panel/login", url.Values{"email": {"owner@beta.test"}, "password": {testPassword}})
	wantStatus(t, "other user", resp, body, 303)
}

func TestPanelLanguage(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	req, _ := http.NewRequest("GET", f.URL+"/acme/panel/login", nil)
	req.Header.Set("Accept-Language", "en-GB,en;q=0.8")
	_, body := b.do(req)
	if !strings.Contains(body, "Password") || !strings.Contains(body, `lang="en"`) {
		t.Error("not English with Accept-Language en")
	}
	_, body = b.get("/acme/panel/login")
	if !strings.Contains(body, "Passwort") {
		t.Error("not German by the tenant default")
	}
}

func TestPanelSessionTimeouts(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	// Used every 11 hours, the session lives on...
	for range 3 {
		f.clock.Advance(11 * time.Hour)
		if resp, body := b.get("/acme/panel/"); resp.StatusCode != 200 {
			t.Fatalf("active session: %s %.200s", resp.Status, body)
		}
	}
	// ...but not after 13 idle hours.
	f.clock.Advance(13 * time.Hour)
	if resp, _ := b.get("/acme/panel/"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("idle session: %s", resp.Status)
	}
	// And never longer than 7 days.
	b.login("acme", "owner@acme.test")
	for range 16 {
		f.clock.Advance(11 * time.Hour)
		b.get("/acme/panel/")
	}
	if resp, _ := b.get("/acme/panel/"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("session older than 7 days: %s", resp.Status)
	}
}

func TestPanelDisabledTenant(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	f.db.SetTenantEnabled(ctx, acme.ID, false)
	for _, path := range []string{"/acme/panel/", "/acme/panel/login"} {
		resp, body := b.get(path)
		wantStatus(t, "disabled tenant "+path, resp, body, 404)
	}
	// Disabling ended the session (A1): enabled again, the tenant's
	// panel asks for a new login, which works.
	f.db.SetTenantEnabled(ctx, acme.ID, true)
	resp, body := b.get("/acme/panel/")
	wantStatus(t, "enabled again", resp, body, http.StatusSeeOther)
	b.login("acme", "owner@acme.test")
	resp, body = b.get("/acme/panel/")
	wantStatus(t, "logged in again", resp, body, 200)
}

func TestPanelSubdomain(t *testing.T) {
	f := newPanelServer(t, func(c *config.Config) {
		c.Tenancy = config.Tenancy{Addressing: "subdomain", BaseDomain: "example.com"}
	}, true)
	b := f.browser(t)
	b.host = "acme.example.com"
	resp, _ := b.get("/panel/")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/panel/login" {
		t.Fatalf("logged out: %s %s", resp.Status, resp.Header.Get("Location"))
	}
	b.get("/panel/login")
	resp, body := b.post("/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {testPassword}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/panel/" {
		t.Fatalf("login: %s %s %.300s", resp.Status, resp.Header.Get("Location"), body)
	}
	resp, body = b.get("/panel/keys")
	wantStatus(t, "keys", resp, body, 200)
	if !strings.Contains(body, `action="/panel/keys"`) || !strings.Contains(body, `href="/panel/static/panel.css"`) {
		t.Errorf("links in subdomain mode: %.600s", body)
	}
	// The same cookie on beta's host is no session of beta.
	b.host = "beta.example.com"
	if resp, _ = b.get("/panel/"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("acme's session on beta's host: %s", resp.Status)
	}
}

// noWorker is a gateway pool without a healthy worker.
type noWorker struct{}

func (noWorker) Check(context.Context, checker.Request) (*invocheck.Report, error) {
	return nil, checker.ErrNoWorker
}

// A panel upload while no worker is available says so with 503, as the
// API's no_worker, instead of an internal error.
func TestPanelUploadNoWorker(t *testing.T) {
	f := newPanelServerWith(t, nil, true, noWorker{})
	b := f.browser(t)
	b.login("acme", "member@acme.test")
	b.get("/acme/panel/upload")
	ct, body := multipartBody(t, map[string]string{"csrf": b.csrf, "lang": "en"}, read(t, validCase))
	req, _ := http.NewRequest("POST", f.URL+"/acme/panel/upload", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", ct)
	resp, rb := b.do(req)
	wantStatus(t, "upload without a worker", resp, rb, http.StatusServiceUnavailable)
	if resp.Header.Get("Retry-After") == "" || !strings.Contains(rb, "keine prüfende Instanz verfügbar") && !strings.Contains(rb, "No checking instance is available") {
		t.Errorf("upload without a worker: %q %.400s", resp.Header.Get("Retry-After"), rb)
	}
}

// An attempt refused by the limit of the client's address does not use
// up the attempts of the user it names: else a client over its limit
// could lock any user out at any rate (and make a bucket per address it
// names, of up to the body's size).
func TestPanelLoginLimitedAddressSparesTheUser(t *testing.T) {
	f := newPanelServer(t, func(c *config.Config) { c.HTTP.TrustProxy = []string{"127.0.0.1/32", "::1/128"} }, true)
	b := f.browser(t)
	b.get("/acme/panel/login")
	from := func(ip string, form url.Values) (*http.Response, string) {
		form.Set("csrf", b.csrf)
		req, _ := http.NewRequest("POST", f.URL+"/acme/panel/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Forwarded-For", ip)
		return b.do(req)
	}
	// The address uses its burst on users that do not exist ...
	for i := range 20 {
		resp, body := from("203.0.113.7", url.Values{"email": {"nobody" + strconv.Itoa(i) + "@acme.test"}, "password": {"x"}})
		wantStatus(t, "unknown user", resp, body, 401)
	}
	// ... and is refused from then on, also for a real user. The address
	// gets a token back every 6 s; a slow run (-race) may see one or two.
	refused := 0
	for range 10 {
		resp, body := from("203.0.113.7", url.Values{"email": {"owner@acme.test"}, "password": {"wrong"}})
		if resp.StatusCode == http.StatusTooManyRequests {
			refused++
		} else {
			wantStatus(t, "address over its limit, a token back", resp, body, 401)
		}
	}
	if refused < 8 {
		t.Errorf("address over its limit: %d of 10 attempts refused, want at least 8", refused)
	}
	// The user's own attempts are untouched.
	resp, body := from("198.51.100.9", url.Values{"email": {"owner@acme.test"}, "password": {testPassword}})
	wantStatus(t, "the user from another address", resp, body, 303)
}

// The jobs and settings pages name the buffer TTL the jobs get: an
// administrator's cap shortens the server's default too.
func TestPanelShowsTheCappedTTL(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	if err := f.db.UpdateTenantAdmin(ctx, acme.ID, store.TenantAdmin{Name: "acme", Enabled: true, BufferTTLMax: 2 * time.Hour}); err != nil {
		t.Fatal(err)
	}
	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	for _, page := range []string{"/acme/panel/jobs", "/acme/panel/settings"} {
		resp, body := b.get(page)
		wantStatus(t, page, resp, body, 200)
		if !regexp.MustCompile(`\b2h\b`).MatchString(body) || regexp.MustCompile(`\b1d\b`).MatchString(body) {
			t.Errorf("%s does not name the capped TTL of 2h:\n%.2000s", page, body)
		}
	}
}

// The API page renders the whole OpenAPI description on the server, with
// the tenant's own base URL, for members too.
func TestPanelAPIPage(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	if resp, body := b.get("/acme/panel/api"); resp.StatusCode == 200 {
		t.Fatalf("logged out: %s %.200s", resp.Status, body)
	}
	b.login("acme", "member@acme.test")
	resp, body := b.get("/acme/panel/api")
	wantStatus(t, "api page", resp, body, 200)
	ref, err := api.LoadReference()
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range ref.Operations {
		if !strings.Contains(body, `id="`+op.ID+`"`) || !strings.Contains(body, "<code>"+op.Path+"</code>") {
			t.Errorf("operation %s %s missing", op.Method, op.Path)
		}
	}
	for _, want := range []string{"/acme/api/v1</code>", api.SpecPath + `">`, "X-Invocheck-Signature", "HMAC-SHA256", `id="jobEndedCallback"`, "daily_quota"} {
		if !strings.Contains(body, want) {
			t.Errorf("api page lacks %q", want)
		}
	}
	if strings.Contains(body, "<script") {
		t.Error("api page has a script")
	}
}

// Text PostgreSQL cannot hold, from a browser (review AU): a login with a
// NUL in the address is a failed login, not an internal error, and a
// key's name with one is refused as a bad name. With INVOCHECK_TEST_PG
// this runs on PostgreSQL, where both were 500.
func TestPanelTextPostgreSQLCannotHold(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.get("/acme/panel/login")
	resp, body := b.post("/acme/panel/login", url.Values{"email": {"owner@acme.test\x00"}, "password": {testPassword}})
	wantStatus(t, "login with a NUL", resp, body, http.StatusUnauthorized)
	b.login("acme", "owner@acme.test")
	resp, body = b.post("/acme/panel/keys", url.Values{"name": {"c\x00i"}})
	wantStatus(t, "key name with a NUL", resp, body, http.StatusBadRequest)
	resp, body = b.post("/acme/panel/keys", url.Values{"name": {"c\xffi"}})
	wantStatus(t, "key name not UTF-8", resp, body, http.StatusBadRequest)
}

// waitingWorker is a pool whose check waits until its request ends.
type waitingWorker struct{ started, returned chan struct{} }

func (w waitingWorker) Check(ctx context.Context, _ checker.Request) (*invocheck.Report, error) {
	close(w.started)
	<-ctx.Done()
	defer close(w.returned)
	return nil, ctx.Err()
}

// A panel upload whose browser leaves during the check is no error of
// the server: it was logged as an internal error and answered 500, so it
// counted among the server's 5xx answers. It is 499, as in the API.
func TestPanelUploadBrowserLeaves(t *testing.T) {
	w := waitingWorker{started: make(chan struct{}), returned: make(chan struct{})}
	f := newPanelServerWith(t, nil, true, w)
	b := f.browser(t)
	b.login("acme", "member@acme.test")
	b.get("/acme/panel/upload")
	ct, body := multipartBody(t, map[string]string{"csrf": b.csrf, "lang": "en"}, read(t, validCase))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", f.URL+"/acme/panel/upload", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", ct)
	errc := make(chan error, 1)
	go func() {
		resp, err := b.c.Do(req)
		if err == nil {
			resp.Body.Close()
		}
		errc <- err
	}()
	select {
	case <-w.started:
	case <-time.After(10 * time.Second):
		t.Fatal("the check did not start")
	}
	cancel()
	<-errc
	select {
	case <-w.returned:
	case <-time.After(10 * time.Second):
		t.Fatal("the check did not end with its request")
	}
	// Close waits for the handler to finish, and its log line.
	f.Close()
	logs := f.logs.String()
	if strings.Contains(logs, "level=ERROR") || strings.Contains(logs, "status=500") {
		t.Errorf("a browser that left is logged as the server's error:\n%s", logs)
	}
	if !strings.Contains(logs, "status=499") {
		t.Errorf("no request logged with status 499:\n%s", logs)
	}
}
