// Package oidc is the OIDC login of a tenant's panel: discovery cached per
// tenant, the authorization code flow with PKCE (S256), state and nonce,
// and the verification of the ID token with the claims the tenant maps.
//
// The package does not know sessions or users; the panel keeps the flow in
// a short-lived cookie and maps the Identity to a user.
package oidc

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/store"
)

// Defaults of a configuration's empty fields.
const (
	DefaultScopes     = "openid email profile"
	DefaultEmailClaim = "email"
	DefaultNameClaim  = "name"
)

// FlowTTL is how long a login at the provider may take.
const FlowTTL = 10 * time.Minute

// DiscoveryTTL is how long a provider's discovery document and keys are
// used before they are fetched again.
const DiscoveryTTL = time.Hour

// Errors of a login. They are safe to show by kind; none carries a secret.
var (
	// ErrDiscovery: the provider's discovery document could not be read.
	ErrDiscovery = errors.New("oidc: provider discovery failed")
	// ErrFlow: the state, the nonce or the flow cookie do not match, or
	// the flow is too old.
	ErrFlow = errors.New("oidc: login flow does not match")
	// ErrProvider: the provider answered the login with an error, or the
	// code could not be exchanged or the ID token not verified.
	ErrProvider = errors.New("oidc: login at the provider failed")
	// ErrEmail: the ID token has no e-mail address, or it is not
	// verified.
	ErrEmail = errors.New("oidc: no verified e-mail address")
	// ErrGroup: the user is in none of the allowed groups.
	ErrGroup = errors.New("oidc: user is in no allowed group")
)

// Options configure a Client.
type Options struct {
	// HTTPClient makes the requests to the providers; nil is a client
	// that refuses non-public addresses unless AllowPrivate.
	HTTPClient *http.Client
	// AllowPrivate allows providers on loopback, private and other
	// non-public addresses (an IdP in the internal network).
	AllowPrivate bool
	// AllowInsecure allows http issuers (development only).
	AllowInsecure bool
	// Timeout bounds one request to a provider (default 10 s).
	Timeout time.Duration
	// Now is the clock (nil: time.Now).
	Now func() time.Time
	Log *slog.Logger
}

// Client logs users in with the providers of the tenants.
type Client struct {
	o     Options
	mu    sync.Mutex
	cache map[int64]*entry
}

type entry struct {
	issuer string
	p      *gooidc.Provider
	at     time.Time
}

// New returns a Client.
func New(o Options) *Client {
	if o.Timeout <= 0 {
		o.Timeout = 10 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.HTTPClient == nil {
		o.HTTPClient = guardedClient(o.Timeout, o.AllowPrivate)
	}
	return &Client{o: o, cache: map[int64]*entry{}}
}

// guardedClient checks the address of every connection it dials, after
// DNS resolution, so a name cannot lead to an internal address.
func guardedClient(timeout time.Duration, allowPrivate bool) *http.Client {
	d := &net.Dialer{Timeout: timeout, Control: func(_, address string, _ syscall.RawConn) error {
		if allowPrivate {
			return nil
		}
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		if !callback.Public(ap.Addr()) {
			return fmt.Errorf("oidc: %s is not a public address", ap.Addr().Unmap())
		}
		return nil
	}}
	tr := &http.Transport{
		Proxy:                  nil,
		DialContext:            d.DialContext,
		TLSHandshakeTimeout:    timeout,
		ResponseHeaderTimeout:  timeout,
		MaxResponseHeaderBytes: 64 << 10,
		MaxIdleConnsPerHost:    2,
		IdleConnTimeout:        time.Minute,
	}
	return &http.Client{Transport: limitBody{tr}, Timeout: timeout}
}

// MaxResponse is the most of a provider's answer that is read: a
// discovery document, a key set or a token answer is a few KiB; the
// library reads them whole, so a provider must not make it hold more.
const MaxResponse = 1 << 20

// limitBody fails the read of an answer's body beyond MaxResponse.
type limitBody struct{ rt http.RoundTripper }

func (l limitBody) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := l.rt.RoundTrip(r)
	if err == nil {
		resp.Body = &limitedBody{rc: resp.Body, left: MaxResponse}
	}
	return resp, err
}

type limitedBody struct {
	rc   io.ReadCloser
	left int64
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.left <= 0 {
		return 0, fmt.Errorf("oidc: the provider's answer is larger than %d bytes", MaxResponse)
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, err := b.rc.Read(p)
	b.left -= int64(n)
	return n, err
}

func (b *limitedBody) Close() error { return b.rc.Close() }

// CheckIssuer checks the form of an issuer URL: https (http only with
// AllowInsecure), a host, no user information, query or fragment.
func (c *Client) CheckIssuer(issuer string) error {
	u, err := url.Parse(issuer)
	switch {
	case err != nil || len(issuer) > 1024:
		return errors.New("not a URL")
	case u.Scheme != "https" && !(u.Scheme == "http" && c.o.AllowInsecure):
		return errors.New("the issuer must be an https URL")
	case u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "":
		return errors.New("the issuer must be a URL with a host and without user, query or fragment")
	}
	return nil
}

// ctx returns a context for the provider requests that outlives the
// request (the cached key set fetches keys with it) and uses the client.
func (c *Client) ctx(ctx context.Context) context.Context {
	return gooidc.ClientContext(context.WithoutCancel(ctx), c.o.HTTPClient)
}

// provider returns the tenant's provider, discovered or from the cache.
func (c *Client) provider(ctx context.Context, cfg *store.OIDCConfig) (*gooidc.Provider, error) {
	now := c.o.Now()
	c.mu.Lock()
	e := c.cache[cfg.TenantID]
	c.mu.Unlock()
	if e != nil && e.issuer == cfg.Issuer && now.Sub(e.at) < DiscoveryTTL {
		return e.p, nil
	}
	if err := c.CheckIssuer(cfg.Issuer); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDiscovery, err)
	}
	dctx, cancel := context.WithTimeout(c.ctx(ctx), c.o.Timeout)
	defer cancel()
	p, err := gooidc.NewProvider(gooidc.ClientContext(dctx, c.o.HTTPClient), cfg.Issuer)
	if err != nil {
		c.o.Log.Warn("oidc discovery", "tenant_id", cfg.TenantID, "issuer", cfg.Issuer, "error", err.Error())
		return nil, fmt.Errorf("%w: %v", ErrDiscovery, err)
	}
	c.mu.Lock()
	c.cache[cfg.TenantID] = &entry{issuer: cfg.Issuer, p: p, at: now}
	c.mu.Unlock()
	return p, nil
}

// Discover fetches the tenant's discovery document (or takes it from the
// cache), to check a configuration.
func (c *Client) Discover(ctx context.Context, cfg *store.OIDCConfig) error {
	_, err := c.provider(ctx, cfg)
	return err
}

// Forget drops the tenant's cached provider: after a failed login and
// after the configuration changed, the next login discovers it again.
func (c *Client) Forget(tenantID int64) {
	c.mu.Lock()
	delete(c.cache, tenantID)
	c.mu.Unlock()
}

func (c *Client) oauth(p *gooidc.Provider, cfg *store.OIDCConfig, redirect string) *oauth2.Config {
	scopes := cfg.Scopes
	if len(scopes) == 0 {
		scopes = strings.Fields(DefaultScopes)
	}
	hasOpenID := false
	for _, s := range scopes {
		hasOpenID = hasOpenID || s == gooidc.ScopeOpenID
	}
	if !hasOpenID {
		scopes = append([]string{gooidc.ScopeOpenID}, scopes...)
	}
	return &oauth2.Config{ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, Endpoint: p.Endpoint(),
		RedirectURL: redirect, Scopes: scopes}
}

// Flow is what the panel keeps between the redirect to the provider and
// the callback: the state, the nonce and the PKCE verifier of one login.
type Flow struct {
	TenantID int64
	Created  time.Time
	State    string
	Nonce    string
	Verifier string
	// Next is not used yet; the callback always opens the dashboard.
}

// NewFlow returns a fresh flow of the tenant.
func (c *Client) NewFlow(tenantID int64) Flow {
	return Flow{TenantID: tenantID, Created: c.o.Now(), State: random(), Nonce: random(), Verifier: oauth2.GenerateVerifier()}
}

func random() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Encode is the flow as a cookie value.
func (f Flow) Encode() string {
	return strings.Join([]string{"v1", strconv.FormatInt(f.TenantID, 10), strconv.FormatInt(f.Created.Unix(), 10), f.State, f.Nonce, f.Verifier}, ".")
}

// DecodeFlow parses a cookie value of Encode.
func DecodeFlow(s string) (Flow, error) {
	parts := strings.Split(s, ".")
	if len(s) > 512 || len(parts) != 6 || parts[0] != "v1" {
		return Flow{}, ErrFlow
	}
	tid, err1 := strconv.ParseInt(parts[1], 10, 64)
	created, err2 := strconv.ParseInt(parts[2], 10, 64)
	if err1 != nil || err2 != nil || parts[3] == "" || parts[4] == "" || parts[5] == "" {
		return Flow{}, ErrFlow
	}
	return Flow{TenantID: tid, Created: time.Unix(created, 0), State: parts[3], Nonce: parts[4], Verifier: parts[5]}, nil
}

// AuthURL discovers the tenant's provider and returns the URL the browser
// is sent to. loginHint, if not empty, is passed as login_hint.
func (c *Client) AuthURL(ctx context.Context, cfg *store.OIDCConfig, redirect string, f Flow, loginHint string) (string, error) {
	p, err := c.provider(ctx, cfg)
	if err != nil {
		return "", err
	}
	opts := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(f.Verifier), gooidc.Nonce(f.Nonce)}
	if loginHint != "" {
		opts = append(opts, oauth2.SetAuthURLParam("login_hint", loginHint))
	}
	return c.oauth(p, cfg, redirect).AuthCodeURL(f.State, opts...), nil
}

// Identity is what a verified ID token says about the user.
type Identity struct {
	Subject string
	Email   string // normalised (store.NormalizeEmail)
	Name    string
	Groups  []string
}

// Callback finishes a login: it checks the state against the flow,
// exchanges the code with the verifier, verifies the ID token (signature,
// issuer, audience, expiry, nonce) and maps its claims. query is the
// callback's query.
func (c *Client) Callback(ctx context.Context, cfg *store.OIDCConfig, redirect string, f Flow, query url.Values) (*Identity, error) {
	if f.TenantID != cfg.TenantID || c.o.Now().Sub(f.Created) > FlowTTL || c.o.Now().Before(f.Created.Add(-time.Minute)) {
		return nil, ErrFlow
	}
	if !same(query.Get("state"), f.State) {
		return nil, ErrFlow
	}
	if e := query.Get("error"); e != "" {
		// The provider's error code is short and has no secret; its
		// description is not logged (it may echo user input).
		c.o.Log.Info("oidc provider error", "tenant_id", cfg.TenantID, "error", truncate(e, 64))
		return nil, ErrProvider
	}
	code := query.Get("code")
	if code == "" {
		return nil, ErrProvider
	}
	p, err := c.provider(ctx, cfg)
	if err != nil {
		return nil, err
	}
	id, err := c.exchange(ctx, p, cfg, redirect, f, code)
	if err != nil && !errors.Is(err, ErrEmail) && !errors.Is(err, ErrGroup) {
		// Keys may have rotated or the provider moved: discover again
		// on the next login.
		c.Forget(cfg.TenantID)
	}
	return id, err
}

func (c *Client) exchange(ctx context.Context, p *gooidc.Provider, cfg *store.OIDCConfig, redirect string, f Flow, code string) (*Identity, error) {
	xctx, cancel := context.WithTimeout(ctx, c.o.Timeout)
	defer cancel()
	xctx = context.WithValue(gooidc.ClientContext(xctx, c.o.HTTPClient), oauth2.HTTPClient, c.o.HTTPClient)
	tok, err := c.oauth(p, cfg, redirect).Exchange(xctx, code, oauth2.VerifierOption(f.Verifier))
	if err != nil {
		c.o.Log.Warn("oidc token exchange", "tenant_id", cfg.TenantID, "error", exchangeError(err))
		return nil, ErrProvider
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		c.o.Log.Warn("oidc token exchange", "tenant_id", cfg.TenantID, "error", "no id_token in the answer")
		return nil, ErrProvider
	}
	v := p.Verifier(&gooidc.Config{ClientID: cfg.ClientID, Now: c.o.Now})
	it, err := v.Verify(c.ctx(ctx), raw)
	if err != nil {
		c.o.Log.Warn("oidc id token", "tenant_id", cfg.TenantID, "error", err.Error())
		return nil, ErrProvider
	}
	if !same(it.Nonce, f.Nonce) {
		c.o.Log.Warn("oidc id token", "tenant_id", cfg.TenantID, "error", "nonce does not match")
		return nil, ErrFlow
	}
	var claims map[string]any
	if err := it.Claims(&claims); err != nil {
		return nil, ErrProvider
	}
	return MapClaims(cfg, it.Subject, claims)
}

// exchangeError describes a failed exchange without the provider's body
// (which might echo the request).
func exchangeError(err error) string {
	var re *oauth2.RetrieveError
	if errors.As(err, &re) {
		s := "token endpoint answered"
		if re.Response != nil {
			s += " " + re.Response.Status
		}
		if re.ErrorCode != "" {
			s += ": " + truncate(re.ErrorCode, 64)
		}
		return s
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return "token request: " + ue.Err.Error()
	}
	return "token request failed"
}

// MaxSubject is the longest subject accepted, in bytes: OIDC Core
// (section 2) allows at most 255 ASCII characters.
const MaxSubject = 255

// MapClaims maps the claims of a verified ID token to an Identity with the
// tenant's claim names, and applies the e-mail and group rules.
func MapClaims(cfg *store.OIDCConfig, subject string, claims map[string]any) (*Identity, error) {
	emailClaim, nameClaim := or(cfg.EmailClaim, DefaultEmailClaim), or(cfg.NameClaim, DefaultNameClaim)
	email, _ := claims[emailClaim].(string)
	email = store.NormalizeEmail(email)
	if subject == "" || !store.ValidEmail(email) {
		return nil, ErrEmail
	}
	// The subject is stored as the user's link (users.oidc_subject,
	// indexed): one longer than OIDC allows, or text PostgreSQL cannot
	// hold (a NUL from JSON's \u0000, bytes that are not UTF-8), failed
	// the login there with an internal error instead of a refusal.
	if len(subject) > MaxSubject || !store.Storable(subject) {
		return nil, ErrProvider
	}
	// email_verified is honoured where the provider sends it: false (or
	// "false") refuses the login.
	if ev, ok := claims["email_verified"]; ok {
		switch v := ev.(type) {
		case bool:
			if !v {
				return nil, ErrEmail
			}
		case string:
			if !strings.EqualFold(v, "true") {
				return nil, ErrEmail
			}
		default:
			return nil, ErrEmail
		}
	}
	id := &Identity{Subject: subject, Email: email}
	id.Name, _ = claims[nameClaim].(string)
	if cfg.GroupsClaim != "" {
		switch v := claims[cfg.GroupsClaim].(type) {
		case string:
			id.Groups = []string{v}
		case []any:
			for _, g := range v {
				if s, ok := g.(string); ok {
					id.Groups = append(id.Groups, s)
				}
			}
		}
	}
	if len(cfg.AllowedGroups) > 0 && !anyIn(id.Groups, cfg.AllowedGroups) {
		return nil, ErrGroup
	}
	return id, nil
}

func anyIn(have, allowed []string) bool {
	for _, h := range have {
		for _, a := range allowed {
			if h == a {
				return true
			}
		}
	}
	return false
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func same(a, b string) bool {
	return a != "" && b != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
