package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/store"
)

// testSharedDelay is the shared login's fixed delay in the tests.
const testSharedDelay = 60 * time.Millisecond

// mapDomain maps the e-mail domain to the tenant.
func mapDomain(t *testing.T, db *store.DB, domain, slug string) {
	t.Helper()
	if err := db.AddTenantDomain(context.Background(), domain, mustTenant(t, db, slug).ID); err != nil {
		t.Fatal(err)
	}
}

// enableOIDC allows and configures the tenant's OIDC login (no provider is
// contacted until the start page is opened).
func enableOIDC(t *testing.T, db *store.DB, slug string) {
	t.Helper()
	ctx := context.Background()
	tn := mustTenant(t, db, slug)
	if err := db.UpdateTenantAdmin(ctx, tn.ID, store.TenantAdmin{Name: tn.Name, Enabled: true, OIDCAllowed: true}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetOIDCConfig(ctx, &store.OIDCConfig{TenantID: tn.ID, Enabled: true, Issuer: "https://idp.example.org", ClientID: "invocheck"}); err != nil {
		t.Fatal(err)
	}
}

// sharedSubmit posts the e-mail address to the shared login and returns
// the response and the time it took.
func sharedSubmit(b *browser, prefix, email string) (*http.Response, string, time.Duration) {
	b.t.Helper()
	b.get(prefix + "/login")
	start := time.Now()
	resp, body := b.post(prefix+"/login", url.Values{"email": {email}})
	return resp, body, time.Since(start)
}

func TestSharedLoginPassword(t *testing.T) {
	f := newPanelServer(t, nil, true)
	mapDomain(t, f.db, "acme.test", "acme")
	b := f.browser(t)

	resp, _ := b.get("/shared/")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/shared/login" {
		t.Fatalf("/shared/: %s %s", resp.Status, resp.Header.Get("Location"))
	}
	resp, body := b.get("/shared/login")
	wantStatus(t, "shared login page", resp, body, 200)
	if resp.Header.Get("X-Frame-Options") != "DENY" || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Errorf("headers %v", resp.Header)
	}
	if !strings.Contains(body, `action="/shared/login"`) || !strings.Contains(body, `href="/shared/static/panel.css"`) || strings.Contains(body, `name="password"`) {
		t.Errorf("shared login page: %.800s", body)
	}
	resp, body = b.get("/shared/static/panel.css")
	wantStatus(t, "stylesheet", resp, body, 200)

	resp, body, took := sharedSubmit(b, "/shared", " Owner@ACME.test ")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/acme/panel/login?email=owner%40acme.test" {
		t.Fatalf("known domain: %s %q %.300s", resp.Status, resp.Header.Get("Location"), body)
	}
	if took < testSharedDelay {
		t.Errorf("known domain answered in %s, before the delay", took)
	}
	// The tenant's login has the address and logs in.
	resp, body = b.get(resp.Header.Get("Location"))
	wantStatus(t, "tenant login", resp, body, 200)
	if !strings.Contains(body, `value="owner@acme.test"`) {
		t.Errorf("address not prefilled: %.800s", body)
	}
	resp, body = b.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {testPassword}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/acme/panel/" {
		t.Fatalf("login: %s %.300s", resp.Status, body)
	}
	// The address is not logged.
	if strings.Contains(f.logs.String(), "owner@acme.test") {
		t.Errorf("e-mail address in the log: %s", f.logs.String())
	}
}

func TestSharedLoginOIDC(t *testing.T) {
	f := newPanelServer(t, nil, true)
	mapDomain(t, f.db, "acme.test", "acme")
	mapDomain(t, f.db, "beta.test", "beta")
	enableOIDC(t, f.db, "acme")
	b := f.browser(t)
	resp, body, _ := sharedSubmit(b, "/shared", "someone@acme.test")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/acme/panel/oidc/start?email=someone%40acme.test" {
		t.Fatalf("OIDC tenant: %s %q %.300s", resp.Status, resp.Header.Get("Location"), body)
	}
	// beta has no OIDC: the password form.
	resp, _, _ = sharedSubmit(b, "/shared", "owner@beta.test")
	if resp.Header.Get("Location") != "/beta/panel/login?email=owner%40beta.test" {
		t.Errorf("password tenant: %s %q", resp.Status, resp.Header.Get("Location"))
	}
}

func TestSharedLoginNeutral(t *testing.T) {
	f := newPanelServer(t, nil, true)
	mapDomain(t, f.db, "acme.test", "acme")
	mapDomain(t, f.db, "beta.test", "beta")
	if err := f.db.SetTenantEnabled(context.Background(), mustTenant(t, f.db, "beta").ID, false); err != nil {
		t.Fatal(err)
	}
	b := f.browser(t)
	b.lang = "en"
	for _, email := range []string{"x@unknown.test", "owner@beta.test", "no-at-sign", "x@", "@acme.test", "x@acme..test", "x@127.0.0.1", "x@sub.acme.test"} {
		resp, body, took := sharedSubmit(b, "/shared", email)
		wantStatus(t, "neutral "+email, resp, body, http.StatusUnauthorized)
		if resp.Header.Get("Location") != "" || !strings.Contains(body, "Wrong e-mail address or password.") {
			t.Errorf("%s: not the neutral answer: %q %.400s", email, resp.Header.Get("Location"), body)
		}
		if took < testSharedDelay {
			t.Errorf("%s answered in %s, before the delay", email, took)
		}
	}
	// No token, no lookup.
	b.get("/shared/login")
	resp, body := b.post("/shared/login", url.Values{"email": {"owner@acme.test"}, "csrf": {"-"}})
	wantStatus(t, "no token", resp, body, http.StatusForbidden)
	resp, body = b.get("/shared/nothing")
	wantStatus(t, "unknown page", resp, body, http.StatusNotFound)
}

func TestSharedLoginSubdomain(t *testing.T) {
	f := newPanelServer(t, func(c *config.Config) {
		c.Tenancy = config.Tenancy{Addressing: "subdomain", BaseDomain: "example.com"}
	}, true)
	mapDomain(t, f.db, "acme.test", "acme")
	b := f.browser(t)
	b.host = "example.com"
	resp, body := b.get("/login")
	wantStatus(t, "shared login on the base domain", resp, body, 200)
	if !strings.Contains(body, `action="/login"`) || !strings.Contains(body, `href="/static/panel.css"`) {
		t.Errorf("links on the base domain: %.600s", body)
	}
	resp, body, _ = sharedSubmit(b, "", "owner@acme.test")
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "https://acme.example.com/panel/login?email=owner%40acme.test" {
		t.Fatalf("redirect: %s %q %.300s", resp.Status, resp.Header.Get("Location"), body)
	}
	// shared.{base} is reserved, not the entry point.
	b.host = "shared.example.com"
	resp, body = b.get("/login")
	wantStatus(t, "shared label", resp, body, 404)
}

// apiReq sends a request with the headers (name, value pairs).
func apiReq(t *testing.T, method, u string, body []byte, hdr ...string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, u, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/xml")
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i] == "Host" {
			req.Host = hdr[i+1]
			continue
		}
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var b bytes.Buffer
	b.ReadFrom(resp.Body)
	return resp, b.Bytes()
}

func TestSharedAPI(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	invoice := read(t, validCase)
	acme := s.bearer("acme")

	resp, b := apiReq(t, "POST", s.URL+"/shared/api/v1/check", invoice, "Authorization", acme)
	if resp.StatusCode != 200 || decode(t, b).Verdict != "valid" {
		t.Fatalf("sync through /shared: %s %s", resp.Status, b)
	}

	resp, b = apiReq(t, "POST", s.URL+"/shared/api/v1/jobs", invoice, "Authorization", acme)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("job through /shared: %s %s", resp.Status, b)
	}
	var j jobJSON
	if err := json.Unmarshal(b, &j); err != nil {
		t.Fatal(err)
	}
	if j.URL != "/shared/api/v1/jobs/"+j.ID {
		t.Errorf("job URL %q", j.URL)
	}
	deadline := time.Now().Add(30 * time.Second)
	for j.Status != "done" && j.Status != "failed" {
		if time.Now().After(deadline) {
			t.Fatal("the job did not finish")
		}
		time.Sleep(20 * time.Millisecond)
		resp, b = apiReq(t, "GET", s.URL+j.URL, nil, "Authorization", acme)
		if resp.StatusCode != 200 {
			t.Fatalf("poll: %s %s", resp.Status, b)
		}
		json.Unmarshal(b, &j)
	}
	if j.Status != "done" || j.Verdict != "valid" {
		t.Errorf("job %s", b)
	}
	// The job is acme's, under acme's own address too.
	if status, _ := s.job(t, "acme", j.ID); status != 200 {
		t.Errorf("job under /acme: %d", status)
	}

	for _, c := range []struct {
		what   string
		method string
		path   string
		hdr    []string
		status int
	}{
		{"beta's key on acme's job", "GET", "/shared/api/v1/jobs/" + j.ID, []string{"Authorization", s.bearer("beta")}, 404},
		{"no key", "POST", "/shared/api/v1/check", nil, 401},
		{"malformed key", "POST", "/shared/api/v1/check", []string{"Authorization", "Bearer nope"}, 401},
		{"unknown prefix", "POST", "/shared/api/v1/check", []string{"Authorization", "Bearer ick_zzzzzzzz_" + strings.Repeat("a", 32)}, 401},
		{"unknown key of acme", "POST", "/shared/api/v1/check", []string{"Authorization", acme[:len(acme)-4] + "AAAA"}, 401},
		{"query slug mismatch", "POST", "/shared/api/v1/check?tenant=beta", []string{"Authorization", acme}, 404},
		{"header slug mismatch", "POST", "/shared/api/v1/check", []string{"Authorization", acme, auth.TenantHeader, "beta"}, 404},
		{"header and query differ", "POST", "/shared/api/v1/check?tenant=acme", []string{"Authorization", acme, auth.TenantHeader, "beta"}, 404},
		{"unknown slug", "POST", "/shared/api/v1/check?tenant=gamma", []string{"Authorization", acme}, 404},
		{"matching slug", "POST", "/shared/api/v1/check?tenant=acme", []string{"Authorization", acme, auth.TenantHeader, "acme"}, 200},
		{"explicit tenant path with beta's key", "POST", "/acme/api/v1/check", []string{"Authorization", s.bearer("beta")}, 404},
		{"shared without api", "GET", "/shared/login", nil, 404},
	} {
		var body []byte
		if c.method == "POST" {
			body = invoice
		}
		resp, b := apiReq(t, c.method, s.URL+c.path, body, c.hdr...)
		if resp.StatusCode != c.status {
			t.Errorf("%s: %s, want %d: %.300s", c.what, resp.Status, c.status, b)
		}
	}

	// A disabled tenant's key is not valid through the shared API.
	if err := s.db.SetTenantEnabled(context.Background(), mustTenant(t, s.db, "acme").ID, false); err != nil {
		t.Fatal(err)
	}
	resp, b = apiReq(t, "POST", s.URL+"/shared/api/v1/check", invoice, "Authorization", acme)
	if resp.StatusCode != 401 {
		t.Errorf("disabled tenant: %s %s", resp.Status, b)
	}
}

func TestSharedAPISubdomain(t *testing.T) {
	c := testConfig(func(c *config.Config) { c.Tenancy = config.Tenancy{Addressing: "subdomain", BaseDomain: "example.com"} })
	s := newServer(t, c, nil)
	resp, b := apiReq(t, "POST", s.URL+"/api/v1/jobs", read(t, validCase), "Authorization", s.bearer("beta"), "Host", "example.com")
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("job on the base domain: %s %s", resp.Status, b)
	}
	var j jobJSON
	json.Unmarshal(b, &j)
	if j.URL != "/api/v1/jobs/"+j.ID {
		t.Errorf("job URL %q", j.URL)
	}
	resp, b = apiReq(t, "GET", s.URL+j.URL, nil, "Authorization", s.bearer("beta"), "Host", "beta.example.com")
	if resp.StatusCode != 200 {
		t.Errorf("the job on beta's host: %s %s", resp.Status, b)
	}
	resp, b = apiReq(t, "GET", s.URL+j.URL, nil, "Authorization", s.bearer("acme"), "Host", "example.com")
	if resp.StatusCode != 404 {
		t.Errorf("acme's key on beta's job: %s %s", resp.Status, b)
	}
	resp, b = apiReq(t, "POST", s.URL+"/api/v1/check?tenant=acme", read(t, validCase), "Authorization", s.bearer("beta"), "Host", "example.com")
	if resp.StatusCode != 404 {
		t.Errorf("slug mismatch on the base domain: %s %s", resp.Status, b)
	}
}
