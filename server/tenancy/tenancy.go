// Package tenancy finds the tenant of a request: by the first path segment
// (/{slug}/...) or by the subdomain ({slug}.{base domain}), as configured.
package tenancy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/httpx"
)

// Tenant is a customer of the server, as the request handlers see it.
type Tenant struct {
	ID   int64
	Slug string
	Name string
	// KeyPrefix is the tenant's part of its API keys.
	KeyPrefix string
	// Language is the default report language.
	Language string
}

// Kind says what a request addresses.
type Kind int

const (
	// None: nothing known, answer 404.
	None Kind = iota
	// TenantKind: the tenant in Target.Tenant.
	TenantKind
	// Admin: the admin panel.
	Admin
	// Shared: the shared entry point.
	Shared
	// ReservedKind: another reserved first segment, in Target.Reserved.
	ReservedKind
	// Unavailable: the directory could not be read (its database is out
	// of reach), so it is not known whether the tenant exists: answer
	// 503, which a client tries again, not 404, which it may take as
	// final.
	Unavailable
)

// Target is the result of Resolve.
type Target struct {
	Kind   Kind
	Tenant *Tenant
	// Slug is the slug that was asked for, also if no tenant has it.
	Slug string
	// Reserved is the reserved segment or label (admin, shared, ...).
	Reserved string
	// Path is the rest of the path below the tenant or reserved prefix,
	// starting with "/".
	Path string
}

// ErrNotFound is the error of a lookup that found no enabled tenant.
var ErrNotFound = errors.New("tenancy: no such tenant")

// Directory looks tenants up by slug. It finds enabled tenants only: a
// disabled tenant is answered like an unknown one (ErrNotFound). Any
// other error means the directory could not be read.
type Directory interface {
	Lookup(ctx context.Context, slug string) (*Tenant, error)
}

// KeyDirectory looks tenants up by the prefix of their API keys, for the
// shared API where the key names the tenant. Like Directory, it finds
// enabled tenants only, and ErrNotFound is the error of none.
type KeyDirectory interface {
	LookupKeyPrefix(ctx context.Context, prefix string) (*Tenant, error)
}

// StaticDirectory is a fixed set of tenants, for tests.
type StaticDirectory map[string]*Tenant

// NewStatic returns a directory of the slugs.
func NewStatic(slugs []string) StaticDirectory {
	d := StaticDirectory{}
	for _, s := range slugs {
		d[s] = &Tenant{Slug: s}
	}
	return d
}

// Lookup implements Directory.
func (d StaticDirectory) Lookup(_ context.Context, slug string) (*Tenant, error) {
	if t, ok := d[slug]; ok {
		return t, nil
	}
	return nil, ErrNotFound
}

// LookupKeyPrefix implements KeyDirectory.
func (d StaticDirectory) LookupKeyPrefix(_ context.Context, prefix string) (*Tenant, error) {
	for _, t := range d {
		if t.KeyPrefix != "" && t.KeyPrefix == prefix {
			return t, nil
		}
	}
	return nil, ErrNotFound
}

// Resolver resolves requests to targets.
type Resolver struct {
	subdomain  bool
	base       string
	trust      []netip.Prefix
	dir        Directory
	isReserved map[string]bool
}

// NewResolver returns a resolver for the tenancy configuration c, which
// believes X-Forwarded-Host from the networks of trustProxy (validated
// CIDRs).
func NewResolver(c config.Tenancy, trustProxy []string, dir Directory) *Resolver {
	r := &Resolver{subdomain: c.Addressing == "subdomain", base: strings.ToLower(strings.Trim(c.BaseDomain, ".")), dir: dir, isReserved: map[string]bool{}}
	r.trust = httpx.TrustedNetworks(trustProxy)
	for _, s := range config.Reserved {
		r.isReserved[s] = true
	}
	return r
}

// Host is the host name the request was sent to, lower case without port:
// X-Forwarded-Host if the request comes from a trusted proxy, else Host.
// Of several values the last is taken: the one the trusted proxy wrote. A
// proxy that appends to the header (Apache's mod_proxy) leaves the
// client's own values before it, and the first let a client of
// acme.example.com name admin.example.com, past a proxy that keeps the
// admin panel's host to its own network (review BL2).
func (rs *Resolver) Host(r *http.Request) string {
	h := r.Host
	if vs := r.Header.Values("X-Forwarded-Host"); len(vs) > 0 && rs.trusted(r.RemoteAddr) {
		all := strings.Join(vs, ",")
		h = strings.TrimSpace(all[strings.LastIndexByte(all, ',')+1:])
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	return strings.ToLower(strings.TrimSuffix(h, "."))
}

func (rs *Resolver) trusted(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, p := range rs.trust {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// Resolve finds what r addresses.
func (rs *Resolver) Resolve(r *http.Request) Target {
	path := r.URL.Path
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if !rs.subdomain {
		first, rest := splitFirst(path)
		return rs.target(r.Context(), first, rest, false)
	}
	host := rs.Host(r)
	if host == rs.base {
		return Target{Kind: Shared, Reserved: "shared", Path: path}
	}
	label, ok := strings.CutSuffix(host, "."+rs.base)
	if !ok || label == "" || strings.Contains(label, ".") {
		return Target{Kind: None, Path: path}
	}
	return rs.target(r.Context(), label, path, true)
}

func (rs *Resolver) target(ctx context.Context, name, rest string, subdomain bool) Target {
	if rs.isReserved[name] {
		switch name {
		case "admin":
			return Target{Kind: Admin, Reserved: name, Path: rest}
		case "shared":
			if !subdomain { // shared is the base domain in subdomain mode
				return Target{Kind: Shared, Reserved: name, Path: rest}
			}
		}
		return Target{Kind: ReservedKind, Reserved: name, Path: rest}
	}
	if name == "" || config.ValidSlug(name) != nil {
		return Target{Kind: None, Slug: name, Path: rest}
	}
	t, err := rs.dir.Lookup(ctx, name)
	if errors.Is(err, ErrNotFound) {
		return Target{Kind: None, Slug: name, Path: rest}
	}
	if err != nil {
		return Target{Kind: Unavailable, Slug: name, Path: rest}
	}
	return Target{Kind: TenantKind, Tenant: t, Slug: name, Path: rest}
}

// splitFirst splits "/a/b/c" into "a" and "/b/c".
func splitFirst(p string) (string, string) {
	p = strings.TrimPrefix(p, "/")
	first, rest, ok := strings.Cut(p, "/")
	if !ok {
		return first, "/"
	}
	return first, "/" + rest
}

type ctxKey struct{}

// WithTenant returns ctx with t.
func WithTenant(ctx context.Context, t *Tenant) context.Context {
	return context.WithValue(ctx, ctxKey{}, t)
}

// FromContext returns the tenant of ctx, or nil.
func FromContext(ctx context.Context) *Tenant {
	t, _ := ctx.Value(ctxKey{}).(*Tenant)
	return t
}

type baseKey struct{}

// WithBase returns ctx with the path prefix of the tenant's address
// ("/acme" in path mode, "" in subdomain mode), for links in responses.
func WithBase(ctx context.Context, base string) context.Context {
	return context.WithValue(ctx, baseKey{}, base)
}

// Base returns the path prefix of WithBase, or "".
func Base(ctx context.Context) string {
	s, _ := ctx.Value(baseKey{}).(string)
	return s
}
