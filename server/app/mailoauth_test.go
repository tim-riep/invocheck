package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/mail"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

// fakeProvider is a mail provider's token endpoint: it trades any code
// for a refresh token and an ID token naming the mailbox.
type fakeProvider struct {
	mu    sync.Mutex
	forms []url.Values
}

func (p *fakeProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	p.mu.Lock()
	p.forms = append(p.forms, r.PostForm)
	p.mu.Unlock()
	claims, _ := json.Marshal(map[string]string{"preferred_username": "Invoices@Acme.test"})
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "refresh_token": "refresh-1",
		"id_token": "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".sig"})
}

// TestMailOAuth: an owner connects the mailbox by signing in at the
// provider. The provider returns to the shared entry point, which sends
// the browser on to the tenant; the code is exchanged with the PKCE
// verifier of this browser's flow, and the mailbox is set up with the
// provider's servers and the refresh token sealed. A flow is used once,
// a wrong state or a refusal by the provider changes nothing, and a save
// by hand keeps the connection unless the server changes.
func TestMailOAuth(t *testing.T) {
	f := newPanelServer(t, nil, true)
	fp := &fakeProvider{}
	ps := httptest.NewTLSServer(fp)
	defer ps.Close()
	pr, _ := mail.NewProvider("microsoft", "op-client", "op-secret", "", ps.URL+"/authorize", ps.URL+"/token")
	keys := seal.NewKeys(f.db, testMaster(t))
	mp := mail.New(mail.Options{DB: f.db, Jobs: f.jobs, Keys: keys, OAuth: []*mail.Provider{pr}, OAuthClient: ps.Client()})
	c := testConfig(nil)
	f.pn.SetMail(mp, MailRedirect(c))
	b := f.browser(t)
	b.lang = "en"
	b.login("acme", "owner@acme.test")
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")

	resp, body := b.get("/acme/panel/mail")
	wantStatus(t, "page", resp, body, 200)
	if !strings.Contains(body, "/acme/panel/mail/oauth/start?provider=microsoft") || !strings.Contains(body, "Microsoft 365") {
		t.Fatalf("no connect button:\n%s", body)
	}
	// start returns the provider's sign-in address and its state.
	start := func() (state, challenge, redirect string) {
		t.Helper()
		resp, body := b.get("/acme/panel/mail/oauth/start?provider=microsoft")
		wantStatus(t, "start", resp, body, http.StatusSeeOther)
		u, err := url.Parse(resp.Header.Get("Location"))
		if err != nil || !strings.HasPrefix(u.String(), ps.URL+"/authorize?") {
			t.Fatalf("start went to %q", resp.Header.Get("Location"))
		}
		q := u.Query()
		if q.Get("client_id") != "op-client" || q.Get("code_challenge_method") != "S256" || !strings.HasPrefix(q.Get("state"), "acme.") {
			t.Fatalf("auth URL %s", u)
		}
		return q.Get("state"), q.Get("code_challenge"), q.Get("redirect_uri")
	}
	state, challenge, redirect := start()
	if redirect != f.URL+"/shared/mail/oauth" {
		t.Fatalf("redirect URI %q, want the shared entry point's", redirect)
	}
	// The provider sends the browser to the shared entry point.
	back := "/shared/mail/oauth?" + url.Values{"code": {"code-1"}, "state": {state}}.Encode()
	resp, body = b.get(back)
	wantStatus(t, "shared return", resp, body, http.StatusSeeOther)
	next := resp.Header.Get("Location")
	if !strings.HasPrefix(next, "/acme/panel/mail/oauth?") {
		t.Fatalf("shared entry point sent to %q", next)
	}
	resp, body = b.get(next)
	wantStatus(t, "return", resp, body, http.StatusSeeOther)
	if resp.Header.Get("Location") != "/acme/panel/mail?connected=microsoft" {
		t.Fatalf("return went to %q", resp.Header.Get("Location"))
	}
	form := fp.forms[len(fp.forms)-1]
	sum := sha256.Sum256([]byte(form.Get("code_verifier")))
	if form.Get("code") != "code-1" || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge || form.Get("redirect_uri") != redirect {
		t.Fatalf("token request %v", form)
	}
	a, err := f.db.MailAccount(ctx, acme.ID)
	if err != nil || a.OAuthProvider != "microsoft" || a.Host != "outlook.office365.com" || a.Port != 993 ||
		a.Auth != store.MailAuthOAuth2 || a.Username != "invoices@acme.test" || a.SMTPHost != "smtp.office365.com" ||
		a.SMTPSecurity != store.MailStartTLS || a.Enabled || a.Folder != "INBOX" {
		t.Fatalf("account %+v, %v", a, err)
	}
	if s, err := seal.OpenSecret(ctx, keys, acme.ID, mail.SecretName, a.Secret); err != nil || s != "refresh-1" || !seal.IsSealedSecret(a.Secret) {
		t.Fatalf("secret %q: %q, %v", a.Secret, s, err)
	}
	resp, body = b.get("/acme/panel/mail?connected=microsoft")
	if !strings.Contains(body, "The mailbox is connected with Microsoft 365") || !strings.Contains(body, "Connected with Microsoft 365 as invoices@acme.test") {
		t.Fatalf("page after connecting:\n%s", body)
	}
	if strings.Contains(body, "refresh-1") {
		t.Fatal("the page shows the refresh token")
	}
	calls := len(fp.forms)

	// The flow is used once.
	resp, body = b.get(next)
	wantStatus(t, "replay", resp, body, 400)
	// A wrong state, another browser, or a refusal change nothing.
	state, _, _ = start()
	resp, body = b.get("/acme/panel/mail/oauth?" + url.Values{"code": {"c"}, "state": {"acme.other"}}.Encode())
	wantStatus(t, "wrong state", resp, body, 400)
	state, _, _ = start()
	other := f.browser(t)
	other.login("acme", "owner@acme.test")
	resp, body = other.get("/acme/panel/mail/oauth?" + url.Values{"code": {"c"}, "state": {state}}.Encode())
	wantStatus(t, "another browser", resp, body, 400)
	state, _, _ = start()
	resp, body = b.get("/acme/panel/mail/oauth?" + url.Values{"error": {"access_denied"}, "state": {state}}.Encode())
	wantStatus(t, "refused", resp, body, http.StatusBadGateway)
	if !strings.Contains(body, "access_denied") {
		t.Errorf("refusal not named:\n%.600s", body)
	}
	if len(fp.forms) != calls {
		t.Fatalf("%d token requests without a valid flow", len(fp.forms)-calls)
	}
	// The shared entry point refuses a state without a tenant.
	resp, body = b.get("/shared/mail/oauth?state=..&code=x")
	wantStatus(t, "shared bad state", resp, body, 400)
	// Members cannot connect.
	m := f.browser(t)
	m.login("acme", "member@acme.test")
	if resp, _ := m.get("/acme/panel/mail/oauth/start?provider=microsoft"); resp.StatusCode == http.StatusSeeOther &&
		strings.HasPrefix(resp.Header.Get("Location"), ps.URL) {
		t.Fatal("a member started a sign-in")
	}

	// A save by hand that keeps the server and the token keeps the
	// connection; the ingestion is turned on.
	save := url.Values{"enabled": {"on"}, "host": {a.Host}, "port": {"993"}, "security": {"tls"}, "username": {a.Username},
		"auth": {"oauth2"}, "token_url": {a.TokenURL}, "client_id": {a.ClientID}, "folder": {"INBOX"}, "done_folder": {"Done"},
		"interval": {"5"}, "reply": {"sender"}, "smtp_host": {a.SMTPHost}, "smtp_port": {"587"}, "smtp_security": {"starttls"}}
	b.get("/acme/panel/mail")
	resp, body = b.post("/acme/panel/mail", save)
	wantStatus(t, "save", resp, body, 200)
	if a2, _ := f.db.MailAccount(ctx, acme.ID); a2.OAuthProvider != "microsoft" || !a2.Enabled || a2.Secret != a.Secret {
		t.Fatalf("after a save: %+v", a2)
	}
	// Another server with a token of its own is set up by hand.
	save.Set("host", "imap.example.com")
	save.Set("secret", "hand-token")
	resp, body = b.post("/acme/panel/mail", save)
	wantStatus(t, "save by hand", resp, body, 200)
	if a2, _ := f.db.MailAccount(ctx, acme.ID); a2.OAuthProvider != "" {
		t.Fatalf("still connected after the server changed: %+v", a2)
	}
}

// TestMailOAuthOtherMailbox: connecting another mailbox than the one
// set up by hand drops the old sender address (the provider would refuse
// it), and a forward to the newly connected mailbox's own address is
// turned off, as the form refuses it (review BX2).
func TestMailOAuthOtherMailbox(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ps := httptest.NewTLSServer(&fakeProvider{})
	defer ps.Close()
	pr, _ := mail.NewProvider("microsoft", "op-client", "op-secret", "", ps.URL+"/authorize", ps.URL+"/token")
	keys := seal.NewKeys(f.db, testMaster(t))
	mp := mail.New(mail.Options{DB: f.db, Jobs: f.jobs, Keys: keys, OAuth: []*mail.Provider{pr}, OAuthClient: ps.Client()})
	f.pn.SetMail(mp, MailRedirect(testConfig(nil)))
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	connect := func(b *browser) {
		t.Helper()
		resp, body := b.get("/acme/panel/mail/oauth/start?provider=microsoft")
		wantStatus(t, "start", resp, body, http.StatusSeeOther)
		u, _ := url.Parse(resp.Header.Get("Location"))
		resp, body = b.get("/shared/mail/oauth?" + url.Values{"code": {"c"}, "state": {u.Query().Get("state")}}.Encode())
		wantStatus(t, "shared return", resp, body, http.StatusSeeOther)
		resp, body = b.get(resp.Header.Get("Location"))
		wantStatus(t, "return", resp, body, http.StatusSeeOther)
	}
	b := f.browser(t)
	b.login("acme", "owner@acme.test")

	// The provider names invoices@acme.test (fakeProvider).
	hand := &store.MailAccount{TenantID: acme.ID, Host: "imap.example.com", Port: 993, Security: store.MailTLS,
		Username: "old@acme.test", Auth: store.MailAuthPassword, Secret: "pw", Folder: "INBOX", DoneFolder: "Done",
		Interval: 5 * time.Minute, Reply: store.MailReplyNone, SMTPFrom: "old@acme.test",
		Forward: store.MailForwardValid, ForwardAddress: "Invoices@acme.test"}
	if err := f.db.SetMailAccount(ctx, hand); err != nil {
		t.Fatal(err)
	}
	connect(b)
	a, err := f.db.MailAccount(ctx, acme.ID)
	if err != nil || a.Username != "invoices@acme.test" || a.SMTPFrom != "" || a.Forward != store.MailForwardNone ||
		a.ForwardAddress != "Invoices@acme.test" || a.OAuthProvider != "microsoft" {
		t.Fatalf("after connecting another mailbox: %+v, %v", a, err)
	}

	// The same mailbox again keeps its sender address and a forward
	// elsewhere.
	a.SMTPFrom, a.Forward, a.ForwardAddress = "billing@acme.test", store.MailForwardAll, "ap@acme.test"
	if err := f.db.SetMailAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	connect(b)
	if a, _ = f.db.MailAccount(ctx, acme.ID); a.SMTPFrom != "billing@acme.test" || a.Forward != store.MailForwardAll {
		t.Fatalf("after connecting the same mailbox again: %+v", a)
	}
}

// TestMailRedirect: the redirect URI is the shared entry point's, in both
// addressings.
func TestMailRedirect(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Host = "gw.internal:8080"
	c := testConfig(func(c *config.Config) { c.HTTP.PublicURL = "https://invocheck.example.com" })
	if got := MailRedirect(c)(r); got != "https://invocheck.example.com/shared/mail/oauth" {
		t.Errorf("path mode: %q", got)
	}
	c = testConfig(func(c *config.Config) {
		c.Tenancy.Addressing, c.Tenancy.BaseDomain, c.HTTP.PublicURL = "subdomain", "invocheck.example.com", "https://invocheck.example.com:8443"
	})
	if got := MailRedirect(c)(r); got != "https://invocheck.example.com:8443/mail/oauth" {
		t.Errorf("subdomain mode: %q", got)
	}
}

// testMaster is a fresh master key.
func testMaster(t *testing.T) *seal.Master {
	t.Helper()
	k := make([]byte, seal.KeyLen)
	rand.Read(k)
	m, err := seal.NewMaster(map[string][]byte{"k1": k}, "k1")
	if err != nil {
		t.Fatal(err)
	}
	return m
}
