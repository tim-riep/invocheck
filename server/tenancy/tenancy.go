// Package tenancy finds the tenant of a request: by the first path segment
// (/{slug}/...) or by the subdomain ({slug}.{base domain}), as configured.
package tenancy

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/tim-riep/invocheck/server/config"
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

// Directory looks tenants up by slug. It finds enabled tenants only: a
// disabled tenant is answered like an unknown one.
type Directory interface {
	Lookup(ctx context.Context, slug string) (*Tenant, bool)
}

// KeyDirectory looks tenants up by the prefix of their API keys, for the
// shared API where the key names the tenant. Like Directory, it finds
// enabled tenants only.
type KeyDirectory interface {
	LookupKeyPrefix(ctx context.Context, prefix string) (*Tenant, bool)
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
func (d StaticDirectory) Lookup(_ context.Context, slug string) (*Tenant, bool) {
	t, ok := d[slug]
	return t, ok
}

// LookupKeyPrefix implements KeyDirectory.
func (d StaticDirectory) LookupKeyPrefix(_ context.Context, prefix string) (*Tenant, bool) {
	for _, t := range d {
		if t.KeyPrefix != "" && t.KeyPrefix == prefix {
			return t, true
		}
	}
	return nil, false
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
	for _, s := range trustProxy {
		if p, err := netip.ParsePrefix(s); err == nil {
			r.trust = append(r.trust, p.Masked())
		}
	}
	for _, s := range config.Reserved {
		r.isReserved[s] = true
	}
	return r
}

// Host is the host name the request was sent to, lower case without port:
// X-Forwarded-Host if the request comes from a trusted proxy, else Host.
func (rs *Resolver) Host(r *http.Request) string {
	h := r.Host
	if fh := r.Header.Get("X-Forwarded-Host"); fh != "" && rs.trusted(r.RemoteAddr) {
		h, _, _ = strings.Cut(fh, ",")
		h = strings.TrimSpace(h)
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
	t, ok := rs.dir.Lookup(ctx, name)
	if !ok {
		return Target{Kind: None, Slug: name, Path: rest}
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
