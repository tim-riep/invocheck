package mail

import (
	"context"
	"crypto/x509"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/store"
)

// TestTokenURLUnderPolicy: the tenant's OAuth2 token URL is fetched only
// at an address the policy allows, and a redirect is not followed
// (review BT1).
func TestTokenURLUnderPolicy(t *testing.T) {
	var hits, inner atomic.Int32
	internal := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inner.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"access_token":"internal","token_type":"Bearer"}`))
	}))
	defer internal.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, internal.URL+"/token", http.StatusTemporaryRedirect)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"access_token":"tok","token_type":"Bearer","expires_in":3600}`))
	}))
	defer srv.Close()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	pool.AddCert(internal.Certificate())
	a := &store.MailAccount{Auth: store.MailAuthOAuth2, Username: "u@example.com", TokenURL: srv.URL + "/token"}
	c := creds{secret: "refresh", clientSecret: "cs"}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// The default policy: the token server's loopback address is refused.
	p := New(Options{Log: slog.New(slog.DiscardHandler), RootCAs: pool, Timeout: 5 * time.Second})
	if _, err := p.saslClient(ctx, a, c); err == nil || !strings.Contains(err.Error(), "not a public address") {
		t.Fatalf("token URL at loopback: %v, want refused by the policy", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("the token server got %d requests", hits.Load())
	}

	// Allowed: the token is fetched.
	p = New(Options{Log: slog.New(slog.DiscardHandler), RootCAs: pool, Timeout: 5 * time.Second,
		Policy: callback.Policy{AllowPrivate: true}})
	cl, err := p.saslClient(ctx, a, c)
	if err != nil {
		t.Fatal(err)
	}
	if x, ok := cl.(xoauth2); !ok || x.token != "tok" {
		t.Fatalf("client %#v, want the fetched token", cl)
	}

	// A redirect is not followed.
	a.TokenURL = srv.URL + "/redirect"
	if _, err := p.saslClient(ctx, a, c); err == nil {
		t.Fatal("a redirected token request succeeded")
	}
	if inner.Load() != 0 {
		t.Fatalf("the redirect target got %d requests", inner.Load())
	}
}
