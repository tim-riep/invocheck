package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// failingDirectory is a DBDirectory whose database is out of reach while
// fail is set.
type failingDirectory struct {
	DBDirectory
	fail *atomic.Bool
}

var errOutOfReach = errors.New("the database is out of reach")

func (d failingDirectory) Lookup(ctx context.Context, slug string) (*tenancy.Tenant, error) {
	if d.fail.Load() {
		return nil, errOutOfReach
	}
	return d.DBDirectory.Lookup(ctx, slug)
}

func (d failingDirectory) LookupKeyPrefix(ctx context.Context, prefix string) (*tenancy.Tenant, error) {
	if d.fail.Load() {
		return nil, errOutOfReach
	}
	return d.DBDirectory.LookupKeyPrefix(ctx, prefix)
}

// A tenant that cannot be looked up, as while the database fails over,
// is answered 503 with Retry-After on its paths and on the shared API,
// not 404 (an unknown tenant) or 401 (an unknown key), which a client
// may take as final and drop its invoice.
func TestTenantLookupUnavailable(t *testing.T) {
	c := testConfig(nil)
	d, _, keys := testDeps(t, c, nil)
	var fail atomic.Bool
	d.Directory = failingDirectory{DBDirectory: d.Directory.(DBDirectory), fail: &fail}
	s := httptest.NewServer(New(c, d))
	t.Cleanup(s.Close)
	acme := "Bearer " + keys["acme"]
	for _, tc := range []struct{ path, ok string }{
		{"/acme/api/v1/jobs", "200"},
		{"/shared/api/v1/jobs", "200"},
		{"/gamma/api/v1/jobs", "404"},
		{"/acme/no-such-path", "404"},
	} {
		fail.Store(true)
		resp, b := apiReq(t, "GET", s.URL+tc.path, nil, "Authorization", acme)
		if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") == "" || errorCode(t, b) != "unavailable" {
			t.Errorf("%s with the directory out of reach: %s, Retry-After %q, %s", tc.path, resp.Status, resp.Header.Get("Retry-After"), b)
		}
		fail.Store(false)
		if resp, b := apiReq(t, "GET", s.URL+tc.path, nil, "Authorization", acme); resp.Status[:3] != tc.ok {
			t.Errorf("%s with the directory back: %s %s", tc.path, resp.Status, b)
		}
	}
}

// DBDirectory tells an unknown or disabled tenant (tenancy.ErrNotFound)
// from a database it cannot read.
func TestDBDirectoryErrors(t *testing.T) {
	ctx := context.Background()
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	tn, err := db.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.CreateTenant(ctx, "beta", ""); err != nil {
		t.Fatal(err)
	}
	beta, _ := db.TenantBySlug(ctx, "beta")
	if err := db.SetTenantEnabled(ctx, beta.ID, false); err != nil {
		t.Fatal(err)
	}
	d := DBDirectory{DB: db}
	if got, err := d.Lookup(ctx, "acme"); err != nil || got.ID != tn.ID {
		t.Errorf("acme: %+v, %v", got, err)
	}
	if got, err := d.LookupKeyPrefix(ctx, tn.KeyPrefix); err != nil || got.ID != tn.ID {
		t.Errorf("acme by key prefix: %+v, %v", got, err)
	}
	for _, slug := range []string{"gamma", "beta"} {
		if _, err := d.Lookup(ctx, slug); !errors.Is(err, tenancy.ErrNotFound) {
			t.Errorf("%s: %v, want ErrNotFound", slug, err)
		}
	}
	if _, err := d.LookupKeyPrefix(ctx, beta.KeyPrefix); !errors.Is(err, tenancy.ErrNotFound) {
		t.Errorf("beta by key prefix: %v, want ErrNotFound", err)
	}
	db.Close()
	if _, err := d.Lookup(ctx, "acme"); err == nil || errors.Is(err, tenancy.ErrNotFound) {
		t.Errorf("acme on a closed database: %v, want an error that is not ErrNotFound", err)
	}
	if _, err := d.LookupKeyPrefix(ctx, tn.KeyPrefix); err == nil || errors.Is(err, tenancy.ErrNotFound) {
		t.Errorf("by key prefix on a closed database: %v, want an error that is not ErrNotFound", err)
	}
}

// cachingDirectory is a DBDirectory that answers from what it found
// before once its database is out of reach, so a test reaches the panel
// of a tenant while the sessions cannot be read.
type cachingDirectory struct {
	DBDirectory
	mu   sync.Mutex
	seen map[string]*tenancy.Tenant
}

func (d *cachingDirectory) Lookup(ctx context.Context, slug string) (*tenancy.Tenant, error) {
	t, err := d.DBDirectory.Lookup(ctx, slug)
	d.mu.Lock()
	defer d.mu.Unlock()
	if err == nil {
		d.seen[slug] = t
	} else if c, ok := d.seen[slug]; ok && !errors.Is(err, tenancy.ErrNotFound) {
		return c, nil
	}
	return t, err
}

// A session that cannot be read, as while the database fails over, is
// answered 503 with Retry-After in the panels, not as a user logged out:
// a page was sent to the login, a form sent was refused as "logged out"
// (review BA2).
func TestPanelSessionUnavailable(t *testing.T) {
	f := newPanelServerDeps(t, nil, true, nil, func(d *Deps) {
		d.Directory = &cachingDirectory{DBDirectory: d.Directory.(DBDirectory), seen: map[string]*tenancy.Tenant{}}
	})
	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	a := f.browser(t)
	a.get("/admin/login")
	if resp, body := a.post("/admin/login", url.Values{"email": {"admin@platform.test"}, "password": {testPassword}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("admin login: %s %.300s", resp.Status, body)
	}
	f.db.Close()
	for _, tc := range []struct {
		b      *browser
		method string
		path   string
	}{
		{b, "GET", "/acme/panel/"},
		{b, "POST", "/acme/panel/upload"},
		{a, "GET", "/admin/"},
		{a, "POST", "/admin/tenants"},
	} {
		var resp *http.Response
		var body string
		if tc.method == "GET" {
			resp, body = tc.b.get(tc.path)
		} else {
			resp, body = tc.b.post(tc.path, url.Values{"name": {"x"}})
		}
		if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") == "" {
			t.Errorf("%s %s with the sessions out of reach: %s, Retry-After %q\n%.300s", tc.method, tc.path, resp.Status, resp.Header.Get("Retry-After"), body)
		}
	}
}

// failingKeys is a key store whose database is out of reach while fail
// is set.
type failingKeys struct {
	auth.KeyStore
	fail *atomic.Bool
}

func (k failingKeys) APIKeyByHash(ctx context.Context, tenantID int64, hash string) (*store.APIKey, error) {
	if k.fail.Load() {
		return nil, errOutOfReach
	}
	return k.KeyStore.APIKeyByHash(ctx, tenantID, hash)
}

// A key that cannot be checked for a database error is answered 503 with
// Retry-After, as a tenant that cannot be looked up (AZ1), not 500
// without a word in the log (review BA3).
func TestAPIKeyLookupUnavailable(t *testing.T) {
	c := testConfig(nil)
	d, _, keys := testDeps(t, c, nil)
	var fail atomic.Bool
	d.Keys = failingKeys{KeyStore: d.Keys, fail: &fail}
	s := httptest.NewServer(New(c, d))
	t.Cleanup(s.Close)
	for _, path := range []string{"/acme/api/v1/jobs", "/shared/api/v1/jobs"} {
		fail.Store(true)
		resp, b := apiReq(t, "GET", s.URL+path, nil, "Authorization", "Bearer "+keys["acme"])
		if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") == "" || errorCode(t, b) != "unavailable" {
			t.Errorf("%s with the keys out of reach: %s, Retry-After %q, %s", path, resp.Status, resp.Header.Get("Retry-After"), b)
		}
		fail.Store(false)
		if resp, b := apiReq(t, "GET", s.URL+path, nil, "Authorization", "Bearer "+keys["acme"]); resp.StatusCode != http.StatusOK {
			t.Errorf("%s with the keys back: %s %s", path, resp.Status, b)
		}
	}
}

// A request whose client has left while its tenant, API key or session
// was looked up is answered 499 (httpx.StatusClientClosed), not 503: the
// lookup ended with the client, it is no outage of the database, and the
// 503 counted among the 5xx answers that alerts watch (review BO1). So is
// the shared entry's lookup of a domain, which answered 500 and logged
// an error.
func TestLookupsOfAClientThatLeft(t *testing.T) {
	f := newPanelServerDeps(t, nil, false, nil, func(d *Deps) {
		d.Directory = &cachingDirectory{DBDirectory: d.Directory.(DBDirectory), seen: map[string]*tenancy.Tenant{}}
	})
	mapDomain(t, f.db, "acme.test", "acme")
	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	a := f.browser(t)
	a.adminLogin()
	s := f.browser(t)
	s.get("/shared/login")
	h := f.Config.Handler
	key := "Bearer " + f.keys["acme"]
	cookies := func(br *browser, path string) []*http.Cookie {
		u, _ := url.Parse(f.URL + path)
		return br.c.Jar.Cookies(u)
	}
	for _, tc := range []struct {
		name, method, path string
		br                 *browser
		hdr                []string
		form               url.Values
	}{
		{"tenant lookup", "GET", "/beta/api/v1/jobs", nil, []string{"Authorization", key}, nil},
		{"key lookup", "GET", "/acme/api/v1/jobs", nil, []string{"Authorization", key}, nil},
		{"key prefix lookup", "GET", "/shared/api/v1/jobs", nil, []string{"Authorization", key}, nil},
		{"tenant session", "GET", "/acme/panel/", b, nil, nil},
		{"admin session", "GET", "/admin/", a, nil, nil},
		{"shared login", "POST", "/shared/login", s, nil, url.Values{"email": {"owner@acme.test"}, "csrf": {s.csrf}}},
	} {
		before := len(f.logs.String())
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var body io.Reader
		if tc.form != nil {
			body = strings.NewReader(tc.form.Encode())
		}
		r := httptest.NewRequestWithContext(ctx, tc.method, tc.path, body)
		if tc.form != nil {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		for i := 0; i+1 < len(tc.hdr); i += 2 {
			r.Header.Set(tc.hdr[i], tc.hdr[i+1])
		}
		if tc.br != nil {
			for _, c := range cookies(tc.br, tc.path) {
				r.AddCookie(c)
			}
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != httpx.StatusClientClosed {
			t.Errorf("%s: status %d, want %d: %.300s", tc.name, w.Code, httpx.StatusClientClosed, w.Body)
		}
		if logs := f.logs.String()[before:]; strings.Contains(logs, "level=ERROR") {
			t.Errorf("%s: an error logged:\n%s", tc.name, logs)
		}
	}
}
