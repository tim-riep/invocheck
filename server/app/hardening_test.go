package app

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/config"
)

func TestRatePerKey(t *testing.T) {
	f := newServer(t, testConfig(func(c *config.Config) { c.HTTP.RatePerKey = 2 }), nil)
	for i := range 2 {
		if resp, b := f.do(t, "GET", "acme", "/api/v1/jobs"); resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: %s %s", i, resp.Status, b)
		}
	}
	resp, b := f.do(t, "GET", "acme", "/api/v1/jobs")
	if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" || errorCode(t, b) != "rate_limited" {
		t.Fatalf("third request: %s %s", resp.Status, b)
	}
	if resp, b := f.do(t, "GET", "beta", "/api/v1/jobs"); resp.StatusCode != http.StatusOK {
		t.Fatalf("the other tenant's key is limited too: %s %s", resp.Status, b)
	}

	// Off by default.
	f = newServer(t, testConfig(nil), nil)
	for i := range 5 {
		if resp, b := f.do(t, "GET", "acme", "/api/v1/jobs"); resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d without a limit: %s %s", i, resp.Status, b)
		}
	}
}

// cspProblems returns what in page the policy of the HTML report
// ("default-src 'none'; style-src 'unsafe-inline'; img-src data:") or
// of the panels (strict: "default-src 'self'", no inline styles either)
// would block, or what would weaken it: scripts, event handlers,
// javascript: URLs, frames, objects, forms, base, external style sheets,
// fonts and images not inline.
func cspProblems(page string, strict bool) []string {
	var out []string
	lower := strings.ToLower(page)
	for _, bad := range []string{"<script", "<frame", "<object", "<embed", "<base", "javascript:", "@import", "@font-face"} {
		if strings.Contains(lower, bad) {
			out = append(out, bad)
		}
	}
	// A meta of the content type is harmless; refresh or a policy is not.
	for _, m := range httpEquiv.FindAllStringSubmatch(lower, -1) {
		if m[1] != "content-type" {
			out = append(out, "meta http-equiv "+m[1])
		}
	}
	if m := eventAttr.FindString(lower); m != "" {
		out = append(out, "event handler "+m)
	}
	for _, m := range srcAttr.FindAllStringSubmatch(lower, -1) {
		if !strings.HasPrefix(m[1], "data:") && (!strict || strings.Contains(m[1], "//")) {
			out = append(out, "src "+m[1])
		}
	}
	for _, m := range cssURL.FindAllStringSubmatch(lower, -1) {
		if !strings.HasPrefix(m[1], "data:image/") {
			out = append(out, "url("+m[1])
		}
	}
	if strict {
		if strings.Contains(lower, "<style") || styleAttr.MatchString(lower) {
			out = append(out, "inline style")
		}
		for _, m := range linkAttr.FindAllStringSubmatch(lower, -1) {
			if strings.Contains(m[1], "//") {
				out = append(out, "link "+m[1])
			}
		}
	} else {
		// The panels frame the report from their own origin; the report
		// frames nothing.
		if strings.Contains(lower, "<iframe") {
			out = append(out, "<iframe")
		}
		if strings.Contains(lower, "<link") {
			out = append(out, "<link")
		}
		if strings.Contains(lower, "<form") {
			out = append(out, "<form")
		}
	}
	return out
}

var (
	httpEquiv = regexp.MustCompile(`<meta[^>]*\shttp-equiv\s*=\s*["']?([^"'\s>]*)`)
	eventAttr = regexp.MustCompile(`<[^>]*\son[a-z]+\s*=`)
	srcAttr   = regexp.MustCompile(`\ssrc(?:set)?\s*=\s*["']?([^"'\s>]*)`)
	cssURL    = regexp.MustCompile(`url\(\s*["']?([^"')\s]*)`)
	styleAttr = regexp.MustCompile(`<[^>]*\sstyle\s*=`)
	linkAttr  = regexp.MustCompile(`<link[^>]*\shref\s*=\s*["']?([^"'\s>]*)`)
)

func TestCSPProblems(t *testing.T) {
	for _, page := range []string{
		`<p onclick="x()">`, `<script>1</script>`, `<img src="https://x/y.png">`, `<a href="javascript:x()">`,
		`<meta http-equiv="refresh" content="0;url=x">`, `<style>@import "x.css"</style>`, `<div style="background:url(https://x/y)">`, `<link rel="stylesheet" href="x.css">`,
	} {
		if len(cspProblems(page, false)) == 0 {
			t.Errorf("%s passes", page)
		}
	}
	if p := cspProblems(`<p style="color:red"><img src="data:image/png;base64,AA"></p>`, false); len(p) != 0 {
		t.Errorf("an allowed page fails: %v", p)
	}
	if p := cspProblems(`<p style="color:red">`, true); len(p) == 0 {
		t.Error("an inline style passes the panel's policy")
	}
}

// TestReportCSP checks the HTML report as it is served, by the API (sync
// and job) and by the panel, against its Content-Security-Policy, and the
// panel pages against theirs: the policies hold and the pages need
// nothing they forbid.
func TestReportCSP(t *testing.T) {
	f := newPanelServer(t, nil, true)
	const reportPolicy = "default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	check := func(what string, resp *http.Response, body, policy string, strict bool) {
		t.Helper()
		if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
			t.Fatalf("%s: %s %s", what, resp.Status, resp.Header.Get("Content-Type"))
		}
		if got := resp.Header.Get("Content-Security-Policy"); got != policy {
			t.Errorf("%s: CSP %q, want %q", what, got, policy)
		}
		if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: no nosniff", what)
		}
		if p := cspProblems(body, strict); len(p) != 0 {
			t.Errorf("%s needs what its policy forbids: %v", what, p)
		}
	}
	for _, c := range []string{validCase, invalidCase} {
		req, _ := http.NewRequest("POST", f.URL+"/acme/api/v1/check?lang=en", bytes.NewReader(read(t, c)))
		req.Header.Set("Content-Type", "application/xml")
		req.Header.Set("Accept", "text/html")
		req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
		resp, err := f.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.Contains(string(b), "<table") && !strings.Contains(string(b), "<section") {
			t.Fatalf("not a report: %.300s", b)
		}
		check("sync report of "+c, resp, string(b), reportPolicy, false)
		id := resp.Header.Get("X-Invocheck-Id")
		req, _ = http.NewRequest("GET", f.URL+"/acme/api/v1/jobs/"+id+"/report.html", nil)
		req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
		resp, err = f.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		check("job report of "+c, resp, string(b), reportPolicy, false)
	}

	m := f.english(t)
	m.login("acme", "owner@acme.test")
	id := uploadInvoice(t, m, "acme")
	resp, body := m.get("/acme/panel/jobs/" + id + "/report.html")
	check("panel report", resp, body, "sandbox; "+reportPolicy[:len(reportPolicy)-len("'none'")]+"'self'", false)
	if resp.Header.Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Errorf("panel report: X-Frame-Options %q", resp.Header.Get("X-Frame-Options"))
	}

	const panelPolicy = "default-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'"
	panelCheck := func(b *browser, path string) {
		t.Helper()
		resp, body := b.get(path)
		check(path, resp, body, panelPolicy, true)
		if resp.Header.Get("X-Frame-Options") != "DENY" || resp.Header.Get("Referrer-Policy") != "same-origin" {
			t.Errorf("%s: headers %v", path, resp.Header)
		}
	}
	panelCheck(f.english(t), "/acme/panel/login")
	for _, p := range []string{"/acme/panel/", "/acme/panel/upload", "/acme/panel/jobs", "/acme/panel/jobs/" + id,
		"/acme/panel/users", "/acme/panel/keys", "/acme/panel/secret", "/acme/panel/oidc", "/acme/panel/settings", "/shared/login"} {
		panelCheck(m, p)
	}
	a := f.english(t)
	a.adminLogin()
	for _, p := range []string{"/admin/", "/admin/tenants", "/admin/tenants/acme", "/admin/stats", "/admin/usage", "/admin/domains"} {
		panelCheck(a, p)
	}
}

// TestLoginLimitBehindProxy: the login limit per address counts the
// client that a trusted proxy forwards, not the proxy, and believes no
// X-Forwarded-For from anyone else.
func TestLoginLimitBehindProxy(t *testing.T) {
	attempt := func(f *panelFixture, b *browser, i int, xff string) int {
		t.Helper()
		form := url.Values{"email": {"nobody" + strconv.Itoa(i) + "@acme.test"}, "password": {"wrong"}, "csrf": {b.csrf}}
		req, _ := http.NewRequest("POST", f.URL+"/acme/panel/login", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Forwarded-For", xff)
		resp, _ := b.do(req)
		return resp.StatusCode
	}
	run := func(trust []string, clients ...string) (first429 int, otherClient int) {
		if clients == nil {
			clients = []string{"198.51.100.7", "198.51.100.8"}
		}
		f := newPanelServer(t, func(c *config.Config) { c.HTTP.TrustProxy = trust }, true)
		b := f.browser(t)
		b.get("/acme/panel/login")
		for i := range 30 {
			if s := attempt(f, b, i, clients[0]); s == http.StatusTooManyRequests {
				first429 = i
				break
			}
		}
		return first429, attempt(f, b, 99, clients[1])
	}
	// Behind a trusted proxy: 198.51.100.7 is limited after its burst,
	// 198.51.100.8 is not.
	// The burst is 20; a slow run (-race) may see a token come back.
	if n, other := run([]string{"127.0.0.0/8", "::1/128"}); n < 20 || n > 25 || other != http.StatusUnauthorized {
		t.Errorf("trusted proxy: limited after %d attempts, the other client gets %d", n, other)
	}
	// Clients in a trusted network themselves (an office behind the
	// proxy, trust_proxy covering both): each is its own client, not the
	// proxy (BK1).
	if n, other := run([]string{"127.0.0.0/8", "::1/128", "10.0.0.0/8"}, "10.5.5.7", "10.5.5.8"); n < 20 || n > 25 || other != http.StatusUnauthorized {
		t.Errorf("clients in a trusted network: limited after %d attempts, the other client gets %d", n, other)
	}
	// Such a client sending an X-Forwarded-For of its own, another
	// address of the trusted network with every attempt, to which the
	// proxy appends its real address: it is still limited after its
	// burst, as the real address (BL1).
	{
		f := newPanelServer(t, func(c *config.Config) { c.HTTP.TrustProxy = []string{"127.0.0.0/8", "::1/128", "10.0.0.0/8"} }, true)
		b := f.browser(t)
		b.get("/acme/panel/login")
		n := 0
		for i := range 30 {
			if s := attempt(f, b, i, "10.66.0."+strconv.Itoa(i+1)+", 10.5.5.7"); s == http.StatusTooManyRequests {
				n = i
				break
			}
		}
		if n < 20 || n > 25 {
			t.Errorf("a client choosing its address: limited after %d attempts", n)
		}
	}
	// Without trust, the header is ignored: both are the one peer.
	if n, other := run(nil); n < 20 || n > 25 || other != http.StatusTooManyRequests {
		t.Errorf("untrusted: limited after %d attempts, the other \"client\" gets %d", n, other)
	}
}

// http.max_uploads: while one invoice of unknown length is being checked,
// a second is refused at once with 503 busy; a small body still passes.
func TestMaxUploads(t *testing.T) {
	g := &gated{w: local(t), started: make(chan struct{}), release: make(chan struct{})}
	f := newServer(t, testConfig(func(c *config.Config) { c.HTTP.MaxUploads = 1 }), g)
	invoice := read(t, validCase)
	chunked := func() (*http.Response, []byte) {
		t.Helper()
		// A reader of unknown length: the body goes chunked, without a
		// Content-Length.
		req, _ := http.NewRequest("POST", f.URL+"/acme/api/v1/check", io.MultiReader(bytes.NewReader(invoice)))
		req.Header.Set("Content-Type", "application/xml")
		req.Header.Set("Authorization", f.bearer("acme"))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}
	first := make(chan int, 1)
	go func() {
		resp, _ := chunked()
		first <- resp.StatusCode
	}()
	<-g.started
	resp, b := chunked()
	if resp.StatusCode != http.StatusServiceUnavailable || errorCode(t, b) != "busy" || resp.Header.Get("Retry-After") == "" {
		t.Errorf("second upload: %s %s", resp.Status, b)
	}
	if resp, b := f.do(t, "GET", "acme", "/api/v1/jobs"); resp.StatusCode != http.StatusOK {
		t.Errorf("a GET while busy: %s %s", resp.Status, b)
	}
	close(g.release)
	if code := <-first; code != http.StatusOK {
		t.Errorf("first upload: %d", code)
	}
}

// The upload slots are shared by the API and the panel and taken only
// after the key or the session is checked: a client without either gets
// 401 or 403, not a slot; a logged-in upload waits behind an API upload.
// The login forms read at most panel.MaxAnonymousBody.
func TestUploadSlotsAfterAuth(t *testing.T) {
	g := &gated{w: local(t), started: make(chan struct{}), release: make(chan struct{})}
	f := newPanelServerWith(t, func(c *config.Config) { c.HTTP.MaxUploads = 1 }, true, g)
	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	invoice := read(t, validCase)
	chunkedAs := func(b *browser, path, ctype string, body []byte, hdr ...string) (*http.Response, string) {
		t.Helper()
		// A reader of unknown length: sent chunked, so it needs a slot.
		req, _ := http.NewRequest("POST", f.URL+path, io.MultiReader(bytes.NewReader(body)))
		req.Header.Set("Content-Type", ctype)
		for i := 0; i+1 < len(hdr); i += 2 {
			req.Header.Set(hdr[i], hdr[i+1])
		}
		return b.do(req)
	}
	chunked := func(path, ctype string, body []byte, hdr ...string) (*http.Response, string) {
		t.Helper()
		return chunkedAs(b, path, ctype, body, hdr...)
	}
	first := make(chan int, 1)
	go func() {
		req, _ := http.NewRequest("POST", f.URL+"/acme/api/v1/check", io.MultiReader(bytes.NewReader(invoice)))
		req.Header.Set("Content-Type", "application/xml")
		req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
		resp, err := f.Client().Do(req)
		if err != nil {
			first <- 0
			return
		}
		resp.Body.Close()
		first <- resp.StatusCode
	}()
	<-g.started

	resp, body := chunked("/acme/api/v1/check", "application/xml", invoice)
	wantStatus(t, "API upload without a key", resp, body, http.StatusUnauthorized)
	resp, body = chunked("/acme/api/v1/check", "application/xml", invoice, "Authorization", "Bearer "+f.keys["acme"])
	wantStatus(t, "second API upload", resp, body, http.StatusServiceUnavailable)
	ct, form := multipartBody(t, map[string]string{"csrf": b.csrf, "lang": "en"}, invoice)
	resp, body = chunked("/acme/panel/upload", ct, form)
	wantStatus(t, "panel upload while the slot is taken", resp, body, http.StatusServiceUnavailable)
	resp, body = chunkedAs(f.browser(t), "/acme/panel/upload", ct, form)
	wantStatus(t, "panel upload without a session", resp, body, http.StatusForbidden)
	close(g.release)
	if code := <-first; code != http.StatusOK {
		t.Fatalf("first upload: %d", code)
	}

	// A login form beyond the cap is not read: its token at the end is
	// missing (403), where a small one is a wrong password (401).
	lb := f.browser(t)
	lb.get("/acme/panel/login")
	pad := strings.Repeat("x", 70<<10)
	// Keys are encoded in order: the padding "a" comes before "csrf".
	resp, body = lb.post("/acme/panel/login", url.Values{"a": {pad}, "email": {"owner@acme.test"}, "password": {"wrong"}})
	wantStatus(t, "large login form", resp, body, http.StatusForbidden)
	resp, body = lb.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {"wrong"}})
	wantStatus(t, "small login form", resp, body, http.StatusUnauthorized)
}

// holdFirst holds the first check until release; the others pass.
type holdFirst struct {
	w                checker.Worker
	once             sync.Once
	started, release chan struct{}
}

func (h *holdFirst) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	first := false
	h.once.Do(func() { first = true })
	if first {
		close(h.started)
		<-h.release
	}
	return h.w.Check(ctx, req)
}

// A tenant holds at most httpx.UploadShare of the upload slots: while
// acme's large upload holds its share (one of two), its next one is
// refused with 503 busy and beta's still passes (review BH1).
func TestUploadSlotsShare(t *testing.T) {
	g := &holdFirst{w: local(t), started: make(chan struct{}), release: make(chan struct{})}
	f := newServer(t, testConfig(func(c *config.Config) { c.HTTP.MaxUploads = 2 }), g)
	invoice := read(t, validCase)
	chunked := func(slug string) (*http.Response, []byte) {
		t.Helper()
		req, _ := http.NewRequest("POST", f.URL+"/"+slug+"/api/v1/check", io.MultiReader(bytes.NewReader(invoice)))
		req.Header.Set("Content-Type", "application/xml")
		req.Header.Set("Authorization", f.bearer(slug))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			return &http.Response{}, nil
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}
	first := make(chan int, 1)
	go func() {
		resp, _ := chunked("acme")
		first <- resp.StatusCode
	}()
	<-g.started
	if resp, b := chunked("acme"); resp.StatusCode != http.StatusServiceUnavailable || errorCode(t, b) != "busy" {
		t.Errorf("acme's second upload: %s %s", resp.Status, b)
	}
	if resp, b := chunked("beta"); resp.StatusCode != http.StatusOK {
		t.Errorf("beta's upload while acme holds its share: %s %s", resp.Status, b)
	}
	close(g.release)
	if code := <-first; code != http.StatusOK {
		t.Errorf("acme's first upload: %d", code)
	}
}
