package oidc_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/auth/oidc"
	"github.com/tim-riep/invocheck/server/auth/oidc/oidctest"
	"github.com/tim-riep/invocheck/server/store"
)

const redirect = "https://panel.example/acme/panel/oidc/callback"

func setup(t *testing.T) (*oidctest.Provider, *oidc.Client, *store.OIDCConfig, *bytes.Buffer) {
	t.Helper()
	p := oidctest.New("client-1", "s3cr3t-client-value")
	t.Cleanup(p.Close)
	p.Claims = map[string]any{"email": "Alice@Example.com", "email_verified": true, "name": "Alice", "groups": []any{"staff", "billing"}}
	var logs bytes.Buffer
	c := oidc.New(oidc.Options{AllowPrivate: true, AllowInsecure: true, Log: slog.New(slog.NewTextHandler(&logs, nil))})
	cfg := &store.OIDCConfig{TenantID: 7, Enabled: true, Issuer: p.Issuer(), ClientID: "client-1", ClientSecret: "s3cr3t-client-value"}
	return p, c, cfg, &logs
}

// login runs the browser's part: the authorization request and the
// provider's redirect back, and returns the callback's query.
func login(t *testing.T, c *oidc.Client, cfg *store.OIDCConfig, f oidc.Flow) url.Values {
	t.Helper()
	u, err := c.AuthURL(context.Background(), cfg, redirect, f, "alice@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u, "code_challenge_method=S256") || !strings.Contains(u, "login_hint=") || strings.Contains(u, f.Verifier) {
		t.Fatalf("auth URL %s", u)
	}
	nr := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := nr.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != http.StatusFound {
		t.Fatalf("authorize: %d %v", resp.StatusCode, err)
	}
	return loc.Query()
}

func TestHappyPath(t *testing.T) {
	p, c, cfg, logs := setup(t)
	cfg.GroupsClaim, cfg.AllowedGroups = "groups", []string{"billing"}
	f := c.NewFlow(7)
	q := login(t, c, cfg, f)
	code := q.Get("code")
	id, err := c.Callback(context.Background(), cfg, redirect, f, q)
	if err != nil {
		t.Fatal(err)
	}
	if id.Subject != "sub-1" || id.Email != "alice@example.com" || id.Name != "Alice" || len(id.Groups) != 2 {
		t.Fatalf("identity %+v", id)
	}
	// A second login uses the cached discovery.
	f2 := c.NewFlow(7)
	if _, err := c.Callback(context.Background(), cfg, redirect, f2, login(t, c, cfg, f2)); err != nil {
		t.Fatal(err)
	}
	if n := p.Count("/.well-known/openid-configuration"); n != 1 {
		t.Errorf("discovery fetched %d times", n)
	}
	for _, s := range []string{"s3cr3t-client-value", code, f.Verifier, f.Nonce} {
		if strings.Contains(logs.String(), s) {
			t.Errorf("log holds a secret %q: %s", s, logs.String())
		}
	}
}

func TestFlowEncoding(t *testing.T) {
	_, c, _, _ := setup(t)
	f := c.NewFlow(7)
	g, err := oidc.DecodeFlow(f.Encode())
	if err != nil || g.State != f.State || g.Nonce != f.Nonce || g.Verifier != f.Verifier || g.TenantID != 7 || g.Created.Unix() != f.Created.Unix() {
		t.Fatalf("%+v %v", g, err)
	}
	for _, bad := range []string{"", "v1", "v2.7.1.a.b.c", "v1.x.1.a.b.c", "v1.7.1..b.c"} {
		if _, err := oidc.DecodeFlow(bad); !errors.Is(err, oidc.ErrFlow) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestFailures(t *testing.T) {
	cases := []struct {
		name string
		prep func(p *oidctest.Provider, cfg *store.OIDCConfig, f *oidc.Flow, q url.Values)
		want error
	}{
		{"wrong state", func(_ *oidctest.Provider, _ *store.OIDCConfig, _ *oidc.Flow, q url.Values) { q.Set("state", "other") }, oidc.ErrFlow},
		{"no state", func(_ *oidctest.Provider, _ *store.OIDCConfig, _ *oidc.Flow, q url.Values) { q.Del("state") }, oidc.ErrFlow},
		{"wrong nonce", func(p *oidctest.Provider, _ *store.OIDCConfig, _ *oidc.Flow, _ url.Values) {
			p.Set(func(p *oidctest.Provider) { p.Nonce = "forged" })
		}, oidc.ErrFlow},
		{"wrong verifier", func(_ *oidctest.Provider, _ *store.OIDCConfig, f *oidc.Flow, _ url.Values) {
			// Another first character (a random verifier may start with x).
			first := "x"
			if f.Verifier[0] == 'x' {
				first = "y"
			}
			f.Verifier = first + f.Verifier[1:]
		}, oidc.ErrProvider},
		{"other tenant", func(_ *oidctest.Provider, _ *store.OIDCConfig, f *oidc.Flow, _ url.Values) { f.TenantID = 8 }, oidc.ErrFlow},
		{"too old", func(_ *oidctest.Provider, _ *store.OIDCConfig, f *oidc.Flow, _ url.Values) {
			f.Created = f.Created.Add(-oidc.FlowTTL - time.Second)
		}, oidc.ErrFlow},
		{"provider error", func(_ *oidctest.Provider, _ *store.OIDCConfig, _ *oidc.Flow, q url.Values) {
			q.Del("code")
			q.Set("error", "access_denied")
		}, oidc.ErrProvider},
		{"wrong secret", func(_ *oidctest.Provider, cfg *store.OIDCConfig, _ *oidc.Flow, _ url.Values) {
			cfg.ClientSecret = "nope"
		}, oidc.ErrProvider},
		{"unverified email", func(p *oidctest.Provider, _ *store.OIDCConfig, _ *oidc.Flow, _ url.Values) {
			p.Set(func(p *oidctest.Provider) { p.Claims["email_verified"] = false })
		}, oidc.ErrEmail},
		{"no email", func(p *oidctest.Provider, _ *store.OIDCConfig, _ *oidc.Flow, _ url.Values) {
			p.Set(func(p *oidctest.Provider) { delete(p.Claims, "email") })
		}, oidc.ErrEmail},
		{"group not allowed", func(_ *oidctest.Provider, cfg *store.OIDCConfig, _ *oidc.Flow, _ url.Values) {
			cfg.GroupsClaim, cfg.AllowedGroups = "groups", []string{"admins"}
		}, oidc.ErrGroup},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, c, cfg, _ := setup(t)
			f := c.NewFlow(7)
			q := login(t, c, cfg, f)
			tc.prep(p, cfg, &f, q)
			if _, err := c.Callback(context.Background(), cfg, redirect, f, q); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestDiscoveryFailure(t *testing.T) {
	p, c, cfg, _ := setup(t)
	p.Set(func(p *oidctest.Provider) { p.Down = true })
	if _, err := c.AuthURL(context.Background(), cfg, redirect, c.NewFlow(7), ""); !errors.Is(err, oidc.ErrDiscovery) {
		t.Fatalf("got %v", err)
	}
	// A failed discovery is not cached: the next login tries again.
	p.Set(func(p *oidctest.Provider) { p.Down = false })
	if _, err := c.AuthURL(context.Background(), cfg, redirect, c.NewFlow(7), ""); err != nil {
		t.Fatal(err)
	}
}

func TestGuards(t *testing.T) {
	p, _, cfg, _ := setup(t)
	strict := oidc.New(oidc.Options{})
	if err := strict.CheckIssuer(p.Issuer()); err == nil {
		t.Error("http issuer accepted")
	}
	for _, bad := range []string{"https://u:p@idp.example", "https://idp.example?x=1", "ftp://idp.example", "https://"} {
		if err := strict.CheckIssuer(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	// The default client refuses the loopback provider.
	private := oidc.New(oidc.Options{AllowInsecure: true})
	if _, err := private.AuthURL(context.Background(), cfg, redirect, private.NewFlow(7), ""); !errors.Is(err, oidc.ErrDiscovery) {
		t.Fatalf("loopback provider reached: %v", err)
	}
	if p.Count("/.well-known/openid-configuration") != 0 {
		t.Error("the guarded client connected to a loopback address")
	}
}

func TestMapClaims(t *testing.T) {
	cfg := &store.OIDCConfig{EmailClaim: "mail", NameClaim: "display", GroupsClaim: "role", AllowedGroups: []string{"invoices"}}
	id, err := oidc.MapClaims(cfg, "s", map[string]any{"mail": "B@x.de", "display": "B", "role": "invoices", "email_verified": "true"})
	if err != nil || id.Email != "b@x.de" || id.Name != "B" {
		t.Fatalf("%+v %v", id, err)
	}
	if _, err := oidc.MapClaims(cfg, "s", map[string]any{"mail": "b@x.de", "role": "invoices", "email_verified": "no"}); !errors.Is(err, oidc.ErrEmail) {
		t.Error(err)
	}
	if _, err := oidc.MapClaims(cfg, "", map[string]any{"mail": "b@x.de", "role": "invoices"}); !errors.Is(err, oidc.ErrEmail) {
		t.Error("no subject accepted")
	}
	if _, err := oidc.MapClaims(cfg, "s", map[string]any{"mail": "b@x.de"}); !errors.Is(err, oidc.ErrGroup) {
		t.Error("missing groups accepted")
	}
	// A subject the store cannot keep (too long for OIDC, a NUL, not
	// UTF-8) is the provider's fault, not an internal error.
	for _, sub := range []string{strings.Repeat("s", oidc.MaxSubject+1), "a\x00b", "a\xffb"} {
		if _, err := oidc.MapClaims(cfg, sub, map[string]any{"mail": "b@x.de", "role": "invoices"}); !errors.Is(err, oidc.ErrProvider) {
			t.Errorf("subject %q: %v", sub, err)
		}
	}
	if _, err := oidc.MapClaims(cfg, strings.Repeat("s", oidc.MaxSubject), map[string]any{"mail": "b@x.de", "role": "invoices"}); err != nil {
		t.Errorf("subject of %d bytes: %v", oidc.MaxSubject, err)
	}
}

// A provider's answer is read up to oidc.MaxResponse: a discovery
// document padded beyond it fails, the same document without the
// padding is discovered.
func TestDiscoveryAnswerBounded(t *testing.T) {
	var pad int
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{%s"issuer":%q,"authorization_endpoint":%q,"token_endpoint":%q,"jwks_uri":%q}`,
			strings.Repeat(" ", pad), srv.URL, srv.URL+"/auth", srv.URL+"/token", srv.URL+"/jwks")
	}))
	defer srv.Close()
	c := oidc.New(oidc.Options{AllowPrivate: true, AllowInsecure: true})
	cfg := &store.OIDCConfig{TenantID: 7, Enabled: true, Issuer: srv.URL, ClientID: "c"}
	if err := c.Discover(context.Background(), cfg); err != nil {
		t.Fatalf("small document: %v", err)
	}
	c.Forget(7)
	pad = oidc.MaxResponse
	if err := c.Discover(context.Background(), cfg); !errors.Is(err, oidc.ErrDiscovery) {
		t.Fatalf("padded document: %v, want ErrDiscovery", err)
	}
}
