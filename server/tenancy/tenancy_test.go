package tenancy

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/tim-riep/invocheck/server/config"
)

func TestPath(t *testing.T) {
	rs := NewResolver(config.Tenancy{Addressing: "path"}, nil, NewStatic([]string{"acme", "beta"}))
	for _, tc := range []struct {
		path, slug, rest, reserved string
		kind                       Kind
	}{
		{"/acme/api/v1/check", "acme", "/api/v1/check", "", TenantKind},
		{"/beta", "beta", "/", "", TenantKind},
		{"/beta/", "beta", "/", "", TenantKind},
		{"/gamma/api/v1/check", "gamma", "/api/v1/check", "", None},
		{"/Acme/api", "Acme", "/api", "", None},
		{"/", "", "/", "", None},
		{"/admin/tenants", "", "/tenants", "admin", Admin},
		{"/shared/login", "", "/login", "shared", Shared},
		{"/internal/v1/check", "", "/v1/check", "internal", ReservedKind},
		{"/measure/v1/batches", "", "/v1/batches", "measure", ReservedKind},
		{"/static/app.css", "", "/app.css", "static", ReservedKind},
		{"/healthz", "", "/", "healthz", ReservedKind},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		r.Host = "acme.example.com" // ignored in path mode
		got := rs.Resolve(r)
		if got.Kind != tc.kind || got.Slug != tc.slug || got.Path != tc.rest || got.Reserved != tc.reserved {
			t.Errorf("%s: %+v", tc.path, got)
		}
		if tc.kind == TenantKind && (got.Tenant == nil || got.Tenant.Slug != tc.slug) {
			t.Errorf("%s: tenant %+v", tc.path, got.Tenant)
		}
	}
}

func TestSubdomain(t *testing.T) {
	rs := NewResolver(config.Tenancy{Addressing: "subdomain", BaseDomain: "example.com"}, []string{"10.0.0.0/8"}, NewStatic([]string{"acme", "beta"}))
	for _, tc := range []struct {
		host, remote, fwd, slug, reserved string
		kind                              Kind
	}{
		{"acme.example.com", "", "", "acme", "", TenantKind},
		{"ACME.Example.com:8443", "", "", "acme", "", TenantKind},
		{"acme.example.com.", "", "", "acme", "", TenantKind},
		{"gamma.example.com", "", "", "gamma", "", None},
		{"x.acme.example.com", "", "", "", "", None},
		{"acme.example.org", "", "", "", "", None},
		{"example.com", "", "", "", "shared", Shared},
		{"admin.example.com", "", "", "", "admin", Admin},
		{"internal.example.com", "", "", "", "internal", ReservedKind},
		{"healthz.example.com", "", "", "", "healthz", ReservedKind},
		// X-Forwarded-Host only from a trusted proxy.
		{"proxy.local", "10.1.2.3:5000", "beta.example.com", "beta", "", TenantKind},
		{"acme.example.com", "192.0.2.1:5000", "beta.example.com", "acme", "", TenantKind},
		// A proxy that appends: the last value is the proxy's, those
		// before it the client's own (BL2).
		{"proxy.local", "10.1.2.3:5000", "admin.example.com, beta.example.com", "beta", "", TenantKind},
		{"proxy.local", "10.1.2.3:5000", "admin.example.com,acme.example.com:8443", "acme", "", TenantKind},
	} {
		r := httptest.NewRequest("GET", "/api/v1/check", nil)
		r.Host = tc.host
		if tc.remote != "" {
			r.RemoteAddr = tc.remote
		}
		if tc.fwd != "" {
			r.Header.Set("X-Forwarded-Host", tc.fwd)
		}
		got := rs.Resolve(r)
		if got.Kind != tc.kind || got.Slug != tc.slug || got.Reserved != tc.reserved || got.Path != "/api/v1/check" {
			t.Errorf("%s from %s (%s): %+v", tc.host, tc.remote, tc.fwd, got)
		}
	}
}

// A trusted network written IPv4-mapped (::ffff:10.0.0.0/104) holds the
// IPv4 proxy, whose X-Forwarded-Host names the tenant.
func TestSubdomainMappedTrust(t *testing.T) {
	rs := NewResolver(config.Tenancy{Addressing: "subdomain", BaseDomain: "example.com"}, []string{"::ffff:10.0.0.0/104"}, NewStatic([]string{"acme", "beta"}))
	for _, remote := range []string{"10.1.2.3:5000", "[::ffff:10.1.2.3]:5000"} {
		r := httptest.NewRequest("GET", "/api/v1/check", nil)
		r.Host = "proxy.local"
		r.RemoteAddr = remote
		r.Header.Set("X-Forwarded-Host", "beta.example.com")
		if got := rs.Resolve(r); got.Kind != TenantKind || got.Slug != "beta" {
			t.Errorf("from %s: %+v", remote, got)
		}
	}
}

// brokenDirectory cannot be read.
type brokenDirectory struct{}

func (brokenDirectory) Lookup(context.Context, string) (*Tenant, error) {
	return nil, errors.New("the database is out of reach")
}

// A directory that cannot be read gives Unavailable for a valid slug, not
// None (404); an invalid slug and the reserved prefixes need no lookup.
func TestDirectoryUnavailable(t *testing.T) {
	rs := NewResolver(config.Tenancy{Addressing: "path"}, nil, brokenDirectory{})
	for path, kind := range map[string]Kind{"/acme/api/v1/jobs": Unavailable, "/Acme/api": None, "/admin/": Admin, "/shared/": Shared} {
		if got := rs.Resolve(httptest.NewRequest("GET", path, nil)); got.Kind != kind {
			t.Errorf("%s: %+v, want kind %d", path, got, kind)
		}
	}
	rs = NewResolver(config.Tenancy{Addressing: "subdomain", BaseDomain: "example.com"}, nil, brokenDirectory{})
	r := httptest.NewRequest("GET", "/api/v1/jobs", nil)
	r.Host = "acme.example.com"
	if got := rs.Resolve(r); got.Kind != Unavailable || got.Slug != "acme" {
		t.Errorf("subdomain: %+v", got)
	}
}
