package callback

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"unicode/utf8"
)

// MaxURL is the longest callback URL accepted.
const MaxURL = 2048

// Policy is what a callback URL may be.
type Policy struct {
	// AllowInsecure allows http URLs; otherwise only https.
	AllowInsecure bool
	// AllowPrivate allows hosts that resolve to loopback, private,
	// link-local and other non-public addresses.
	AllowPrivate bool
	// Allow are networks allowed although they are not public.
	Allow []netip.Prefix
	// Deny are networks never allowed, also with AllowPrivate or Allow.
	Deny []netip.Prefix
}

// ParseNetworks parses CIDRs (validated by the configuration); an invalid
// one is an error. An IPv4-mapped network (::ffff:10.0.0.0/104) becomes
// its IPv4 network: the addresses are unmapped before they are checked,
// and a mapped deny would otherwise never match.
func ParseNetworks(cidrs []string) ([]netip.Prefix, error) {
	var ps []netip.Prefix
	for _, c := range cidrs {
		p, err := netip.ParsePrefix(c)
		if err != nil {
			return nil, err
		}
		if p.Addr().Is4In6() && p.Bits() >= 96 {
			p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
		}
		ps = append(ps, p.Masked())
	}
	return ps, nil
}

var thisNetwork = netip.MustParsePrefix("0.0.0.0/8")

// allowed reports whether a callback may reach ip: not in Deny, and
// public, in Allow, or any address with AllowPrivate. An address with an
// IPv6 zone (fe80::1%eth0) is never allowed: no prefix contains it, so a
// deny would not hold for it, and a callback has no use for one. Nor is
// an unspecified address or one of 0.0.0.0/8, also with AllowPrivate.
func (p Policy) allowed(ip netip.Addr) bool {
	if ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	// 0.0.0.0 and :: reach the server itself (Linux dials them as the
	// loopback), past a deny of 127.0.0.0/8 with AllowPrivate; nothing
	// in 0.0.0.0/8 is a destination.
	if ip.IsUnspecified() || thisNetwork.Contains(ip) {
		return false
	}
	for _, n := range p.Deny {
		if n.Contains(ip) {
			return false
		}
	}
	if p.AllowPrivate || Public(ip) {
		return true
	}
	for _, n := range p.Allow {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// ErrURL is wrapped by the errors of CheckURL.
var ErrURL = errors.New("callback URL")

// CheckURL checks a callback URL without resolving its host: the scheme,
// the form, the tenant's allowed hosts (if any) and, for an IP literal,
// that the address is public. It returns the parsed URL.
func (p Policy) CheckURL(raw string, hosts []string) (*url.URL, error) {
	if len(raw) > MaxURL {
		return nil, fmt.Errorf("%w: longer than %d bytes", ErrURL, MaxURL)
	}
	u, err := url.Parse(raw)
	// Bytes that are not UTF-8 (url.Parse takes them in the path and
	// the query) are refused too: the URL is stored with the job, which
	// PostgreSQL refused with an internal error.
	if err != nil || !utf8.ValidString(raw) {
		return nil, fmt.Errorf("%w: not a URL", ErrURL)
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && p.AllowInsecure:
	case u.Scheme == "http":
		return nil, fmt.Errorf("%w: use https", ErrURL)
	default:
		return nil, fmt.Errorf("%w: use an https URL", ErrURL)
	}
	if u.Host == "" || u.Opaque != "" {
		return nil, fmt.Errorf("%w: no host", ErrURL)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: no user information allowed", ErrURL)
	}
	if u.Fragment != "" {
		return nil, fmt.Errorf("%w: no fragment allowed", ErrURL)
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return nil, fmt.Errorf("%w: no host", ErrURL)
	}
	if port := u.Port(); port != "" {
		if n, err := netip.ParseAddrPort("0.0.0.0:" + port); err != nil || n.Port() == 0 {
			return nil, fmt.Errorf("%w: bad port", ErrURL)
		}
	}
	if len(hosts) > 0 && !hostAllowed(host, hosts) {
		return nil, fmt.Errorf("%w: host %s is not among the tenant's callback hosts", ErrURL, host)
	}
	if ip, err := netip.ParseAddr(host); err == nil && !p.allowed(ip) {
		return nil, fmt.Errorf("%w: %s is not a public address", ErrURL, host)
	}
	return u, nil
}

// hostAllowed: host is one of hosts, or below an entry ".example.com".
func hostAllowed(host string, hosts []string) bool {
	for _, h := range hosts {
		h = strings.ToLower(strings.TrimSuffix(h, "."))
		if h == host || (strings.HasPrefix(h, ".") && strings.HasSuffix(host, h)) {
			return true
		}
	}
	return false
}

// nonPublic are the ranges beyond what netip.Addr's predicates cover that
// must not be reached: shared address space, benchmarking, the IETF
// protocol assignments, documentation, reserved, the IPv6 translation
// and tunnel prefixes that can embed any IPv4 address, the reserved ::/8
// (IPv4-compatible ::a.b.c.d and SIIT ::ffff:0:a.b.c.d; the IPv4-mapped
// form is unmapped before) and the deprecated site-local fec0::/10.
var nonPublic = func() []netip.Prefix {
	var ps []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24",
		"203.0.113.0/24", "240.0.0.0/4", "255.255.255.255/32",
		"::/8", "fec0::/10", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	} {
		ps = append(ps, netip.MustParsePrefix(s))
	}
	return ps
}()

// Public reports whether ip is a public unicast address: not loopback,
// private, unique-local, link-local (the cloud metadata services live
// there), multicast, unspecified, or one of the special ranges.
func Public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() || !ip.IsGlobalUnicast() {
		return false
	}
	for _, p := range nonPublic {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// Resolver resolves host names; *net.Resolver is one.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// resolve returns the addresses of host (an IP literal is its own
// address). Every address must be allowed (public, in Allow or any with
// AllowPrivate, and never in Deny): one address that is not refuses the
// host, so a name cannot mix a public address with an internal one.
func (p Policy) resolve(ctx context.Context, r Resolver, host string) ([]netip.Addr, error) {
	var addrs []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{ip}
	} else {
		if addrs, err = r.LookupNetIP(ctx, "ip", host); err != nil {
			return nil, fmt.Errorf("resolving %s: %s", host, lookupError(err))
		}
		if len(addrs) == 0 {
			return nil, fmt.Errorf("resolving %s: no address", host)
		}
	}
	for _, a := range addrs {
		if !p.allowed(a) {
			// The address is not named: the error reaches the tenant
			// (GET /jobs/{id}), and the internal DNS is none of its
			// business.
			return nil, fmt.Errorf("%w: %s resolves to an address that is not a public address", ErrURL, host)
		}
	}
	return addrs, nil
}

// lookupError is the text of a failed lookup without the address of the
// DNS server that answered: net.DNSError names it ("lookup x on
// 10.0.0.2:53: ..."), and the error reaches the tenant (GET /jobs/{id}).
func lookupError(err error) string {
	var de *net.DNSError
	switch {
	case !errors.As(err, &de):
		return err.Error()
	case de.IsNotFound:
		return "no such host"
	case de.IsTimeout:
		return "no answer in time"
	case de.Err != "":
		return de.Err
	}
	return "the lookup failed"
}

var _ Resolver = (*net.Resolver)(nil)

// Resolve returns the addresses of host if the policy allows every one
// of them (as for a callback's host): the mail ingestion dials the
// tenants' IMAP and SMTP servers under it.
func (p Policy) Resolve(ctx context.Context, r Resolver, host string) ([]netip.Addr, error) {
	return p.resolve(ctx, r, host)
}
