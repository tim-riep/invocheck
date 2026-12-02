package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/tim-riep/invocheck/server/internal/storetest"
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
