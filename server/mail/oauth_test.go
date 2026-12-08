package mail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/tim-riep/invocheck/server/store"
)

// fakeToken is a provider's token endpoint: it answers with the fields
// of reply and records the forms it got.
type fakeToken struct {
	mu    sync.Mutex
	forms []url.Values
	reply map[string]any
}

func (f *fakeToken) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	form := r.PostForm
	if id, secret, ok := r.BasicAuth(); ok {
		form.Set("client_id", id)
		form.Set("client_secret", secret)
	}
	f.mu.Lock()
	f.forms = append(f.forms, form)
	reply := f.reply
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(reply)
}

func (f *fakeToken) last() url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.forms[len(f.forms)-1]
}

func idToken(claims map[string]any) string {
	b, _ := json.Marshal(claims)
	return "eyJhbGciOiJSUzI1NiJ9." + base64.RawURLEncoding.EncodeToString(b) + ".sig"
}

func TestIDTokenEmail(t *testing.T) {
	for _, c := range []struct {
		claims map[string]any
		want   string
	}{
		{map[string]any{"email": "In@Acme.example"}, "in@acme.example"},
		{map[string]any{"preferred_username": "invoices@acme.example"}, "invoices@acme.example"},
		{map[string]any{"preferred_username": "not an address"}, ""},
		{map[string]any{"email": "a@b@c"}, ""},
		{map[string]any{}, ""},
	} {
		if got := idTokenEmail(idToken(c.claims)); got != c.want {
			t.Errorf("%v: %q, want %q", c.claims, got, c.want)
		}
	}
	if idTokenEmail("garbage") != "" || idTokenEmail("a.%%%.c") != "" {
		t.Error("a malformed token named an address")
	}
}

// TestProviderPresets: the known providers have their endpoints and
// servers; another name is refused, and the endpoints can be replaced.
func TestProviderPresets(t *testing.T) {
	ms, ok := NewProvider("microsoft", "id", "s", "contoso.example", "", "")
	if !ok || ms.TokenURL != "https://login.microsoftonline.com/contoso.example/oauth2/v2.0/token" || ms.IMAPHost != "outlook.office365.com" ||
		ms.SMTPSecurity != store.MailStartTLS {
		t.Fatalf("microsoft: %+v", ms)
	}
	g, ok := NewProvider("google", "id", "s", "", "", "https://token.example/t")
	if !ok || g.TokenURL != "https://token.example/t" || g.IMAPHost != "imap.gmail.com" {
		t.Fatalf("google: %+v", g)
	}
	u, _ := url.Parse(g.AuthCodeURL("https://invocheck.example/shared/mail/oauth", "acme.state", "verifier-verifier-verifier-verifier-verifier"))
	q := u.Query()
	if q.Get("access_type") != "offline" || q.Get("prompt") != "consent" || q.Get("state") != "acme.state" ||
		q.Get("code_challenge_method") != "S256" || !strings.Contains(q.Get("scope"), "https://mail.google.com/") ||
		q.Get("redirect_uri") != "https://invocheck.example/shared/mail/oauth" {
		t.Fatalf("auth URL %s", u)
	}
	if _, ok := NewProvider("yahoo", "id", "", "", "", ""); ok {
		t.Fatal("an unknown provider was made")
	}
}

// TestExchange: a sign-in gives the refresh token and the address of the
// ID token; the PKCE verifier is sent; no refresh token or no address is
// refused.
func TestExchange(t *testing.T) {
	ft := &fakeToken{reply: map[string]any{"access_token": "a", "token_type": "Bearer", "refresh_token": "r1",
		"id_token": idToken(map[string]any{"email": "in@acme.example"})}}
	srv := httptest.NewServer(ft)
	defer srv.Close()
	pr, _ := NewProvider("microsoft", "cid", "csecret", "", srv.URL+"/auth", srv.URL+"/token")
	p := New(Options{OAuth: []*Provider{pr}, OAuthClient: srv.Client()})
	ctx := context.Background()
	g, err := p.Exchange(ctx, pr, "https://x.example/cb", "code1", "ver1")
	if err != nil || g.RefreshToken != "r1" || g.Email != "in@acme.example" {
		t.Fatalf("grant %+v, %v", g, err)
	}
	f := ft.last()
	if f.Get("code") != "code1" || f.Get("code_verifier") != "ver1" || f.Get("redirect_uri") != "https://x.example/cb" {
		t.Fatalf("form %v", f)
	}
	ft.reply = map[string]any{"access_token": "a", "token_type": "Bearer", "id_token": idToken(map[string]any{"email": "x@y.z"})}
	if _, err := p.Exchange(ctx, pr, "https://x.example/cb", "c", "v"); !errors.Is(err, ErrNoRefreshToken) {
		t.Fatalf("no refresh token: %v", err)
	}
	ft.reply = map[string]any{"access_token": "a", "token_type": "Bearer", "refresh_token": "r"}
	if _, err := p.Exchange(ctx, pr, "https://x.example/cb", "c", "v"); !errors.Is(err, ErrNoEmail) {
		t.Fatalf("no address: %v", err)
	}
	if p.Provider("microsoft") != pr || p.Provider("google") != nil {
		t.Fatal("Provider does not find the configured ones")
	}
}

// TestProviderRefresh: a mailbox connected with a provider gets its
// access token with the operator's client (not the account's), and a
// rotated refresh token is stored in place of the old one.
func TestProviderRefresh(t *testing.T) {
	db, tn, m, _ := setup(t)
	ctx := context.Background()
	ft := &fakeToken{reply: map[string]any{"access_token": "access1", "token_type": "Bearer", "expires_in": 3600, "refresh_token": "r2"}}
	srv := httptest.NewServer(ft)
	defer srv.Close()
	pr, _ := NewProvider("microsoft", "op-client", "op-secret", "", "", srv.URL+"/token")
	p := poller(db, m, nil)
	p.o.OAuth, p.o.OAuthClient = []*Provider{pr}, srv.Client()
	a := &store.MailAccount{TenantID: tn.ID, Host: "outlook.office365.com", Port: 993, Security: store.MailTLS,
		Username: "in@acme.example", Auth: store.MailAuthOAuth2, Secret: "p:r1", TokenURL: "https://elsewhere.example/token",
		ClientID: "tenant-client", Folder: "INBOX", DoneFolder: "done", Interval: 5 * 60e9, Reply: store.MailReplyNone,
		SMTPPort: 587, SMTPSecurity: store.MailStartTLS, OAuthProvider: "microsoft"}
	if err := db.SetMailAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	a, _ = db.MailAccount(ctx, tn.ID)
	c, err := p.open(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	cl, err := p.saslClient(ctx, a, c)
	if err != nil {
		t.Fatal(err)
	}
	if x := cl.(xoauth2); x.token != "access1" || x.user != "in@acme.example" {
		t.Fatalf("client %#v", x)
	}
	f := ft.last()
	if f.Get("refresh_token") != "r1" || f.Get("grant_type") != "refresh_token" {
		t.Fatalf("form %v", f)
	}
	if f.Get("client_id") != "op-client" || f.Get("client_secret") != "op-secret" {
		t.Fatalf("client %q/%q, want the operator's", f.Get("client_id"), f.Get("client_secret"))
	}
	stored, _ := db.MailAccount(ctx, tn.ID)
	if stored.Secret != "p:r2" || a.Secret != "p:r2" {
		t.Fatalf("the rotated refresh token was not kept: %q", stored.Secret)
	}
	// The provider is no longer configured: the poll says so.
	p.o.OAuth = nil
	if _, err := p.saslClient(ctx, stored, creds{secret: "r2"}); err == nil || !strings.Contains(err.Error(), "no longer configured") {
		t.Fatalf("a removed provider: %v", err)
	}
}
