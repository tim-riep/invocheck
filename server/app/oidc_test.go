package app

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/tim-riep/invocheck/server/auth/oidc/oidctest"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/store"
)

const clientSecret = "oidc-client-secret-value-42"

// oidcFixture is a panel server with a fake provider; acme (and beta, if
// both) allow OIDC and have it configured for the provider.
func newOIDCServer(t *testing.T, mod func(c *store.OIDCConfig), slugs ...string) (*panelFixture, *oidctest.Provider) {
	t.Helper()
	f := newPanelServer(t, func(c *config.Config) {
		c.OIDC.AllowPrivate, c.OIDC.AllowInsecure = true, true
	}, true)
	p := oidctest.New("invocheck", clientSecret)
	t.Cleanup(p.Close)
	p.Subject = "idp-sub-1"
	p.Claims = map[string]any{"email": "new.user@acme.test", "email_verified": true, "name": "New User", "groups": []any{"invoices"}}
	if len(slugs) == 0 {
		slugs = []string{"acme"}
	}
	for _, slug := range slugs {
		allowOIDC(t, f, slug, true, false)
		tn, _ := f.db.TenantBySlug(context.Background(), slug)
		c := &store.OIDCConfig{TenantID: tn.ID, Enabled: true, Issuer: p.Issuer(), ClientID: "invocheck", ClientSecret: clientSecret,
			AutoProvision: true}
		if mod != nil {
			mod(c)
		}
		if err := f.db.SetOIDCConfig(context.Background(), c); err != nil {
			t.Fatal(err)
		}
	}
	return f, p
}

func allowOIDC(t *testing.T, f *panelFixture, slug string, allowed, passwordOff bool) {
	t.Helper()
	ctx := context.Background()
	tn, _ := f.db.TenantBySlug(ctx, slug)
	if err := f.db.UpdateTenantAdmin(ctx, tn.ID, store.TenantAdmin{Name: tn.Name, Enabled: true, OIDCAllowed: allowed, PasswordLoginOff: passwordOff}); err != nil {
		t.Fatal(err)
	}
}

// oidcLogin runs a login at slug through the provider. edit may change the
// callback URL before the browser follows it. It returns the answer to
// the callback.
func (b *browser) oidcLogin(slug string, edit func(u *url.URL)) (*http.Response, string) {
	b.t.Helper()
	resp, body := b.get("/" + slug + "/panel/oidc/start")
	if resp.StatusCode != http.StatusSeeOther {
		b.t.Fatalf("start: %s %.300s", resp.Status, body)
	}
	auth := resp.Header.Get("Location")
	if !strings.Contains(auth, "code_challenge_method=S256") || !strings.Contains(auth, "nonce=") {
		b.t.Fatalf("authorization URL %s", auth)
	}
	req, _ := http.NewRequest("GET", auth, nil)
	resp, body = b.do(req)
	if resp.StatusCode != http.StatusFound {
		b.t.Fatalf("authorize: %s %.300s", resp.Status, body)
	}
	cb, _ := url.Parse(resp.Header.Get("Location"))
	if cb.Path != "/"+slug+"/panel/oidc/callback" || "https://"+cb.Host != b.f.URL {
		b.t.Fatalf("redirect URI %s", cb)
	}
	if edit != nil {
		edit(cb)
	}
	req, _ = http.NewRequest("GET", cb.String(), nil)
	return b.do(req)
}

func TestOIDCLoginProvisions(t *testing.T) {
	f, p := newOIDCServer(t, func(c *store.OIDCConfig) { c.GroupsClaim, c.AllowedGroups = "groups", []string{"invoices", "x"} })
	b := f.browser(t)
	resp, body := b.get("/acme/panel/login")
	if !strings.Contains(body, `href="/acme/panel/oidc/start"`) || !strings.Contains(body, `name="password"`) {
		t.Fatalf("login page without the OIDC button or the password form:\n%s", body)
	}
	resp, body = b.oidcLogin("acme", nil)
	wantStatus(t, "callback", resp, body, http.StatusSeeOther)
	if resp.Header.Get("Location") != "/acme/panel/" {
		t.Fatalf("callback redirects to %s", resp.Header.Get("Location"))
	}
	for _, c := range resp.Cookies() {
		if c.Name == "__Host-invocheck_oidc" && c.MaxAge >= 0 {
			t.Error("the flow cookie is not deleted")
		}
	}
	resp, body = b.get("/acme/panel/")
	wantStatus(t, "dashboard", resp, body, 200)
	if !strings.Contains(body, "new.user@acme.test") {
		t.Error("dashboard does not show the user")
	}
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	u, err := f.db.UserByEmail(ctx, acme.ID, "new.user@acme.test")
	if err != nil || u.Role != store.RoleMember || u.OIDCSubject != "idp-sub-1" || u.PasswordHash != "" || u.LastLoginAt == nil {
		t.Fatalf("provisioned user %+v %v", u, err)
	}
	// A member may not open the OIDC settings.
	resp, body = b.get("/acme/panel/oidc")
	wantStatus(t, "member on the OIDC page", resp, body, 403)

	// The next login finds the user by subject, even with a new address.
	p.Set(func(p *oidctest.Provider) { p.Claims["email"] = "renamed@acme.test" })
	b2 := f.browser(t)
	resp, body = b2.oidcLogin("acme", nil)
	wantStatus(t, "second login", resp, body, http.StatusSeeOther)
	if us, _ := f.db.Users(ctx, acme.ID); len(us) != 3 {
		t.Errorf("%d users after the second login, want 3", len(us))
	}
	if p.Count("/.well-known/openid-configuration") != 1 {
		t.Errorf("discovery fetched %d times", p.Count("/.well-known/openid-configuration"))
	}
	// No secret of the flow is in the log.
	logs := f.logs.String()
	for _, secret := range []string{clientSecret, "code=", "id_token", "eyJ"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q:\n%s", secret, logs)
		}
	}
	if !strings.Contains(logs, "method=oidc") {
		t.Errorf("no login in the log:\n%s", logs)
	}
}

func TestOIDCLinksExistingUser(t *testing.T) {
	f, p := newOIDCServer(t, func(c *store.OIDCConfig) { c.AutoProvision = false })
	p.Set(func(p *oidctest.Provider) { p.Claims["email"] = "Owner@Acme.test" })
	b := f.browser(t)
	resp, body := b.oidcLogin("acme", nil)
	wantStatus(t, "login of the owner", resp, body, http.StatusSeeOther)
	u, _ := f.db.User(context.Background(), f.users["owner@acme.test"].TenantID, f.users["owner@acme.test"].ID)
	if u.OIDCSubject != "idp-sub-1" {
		t.Errorf("subject %q", u.OIDCSubject)
	}
	b.get("/acme/panel/")
	resp, body = b.get("/acme/panel/oidc")
	wantStatus(t, "owner on the OIDC page", resp, body, 200)

	// Another subject with the owner's address is refused.
	p.Set(func(p *oidctest.Provider) { p.Subject = "someone-else" })
	resp, body = f.browser(t).oidcLogin("acme", nil)
	wantStatus(t, "other subject", resp, body, 403)
	// The owner unlinks the account; then the other subject logs in and
	// is linked.
	b.lang = "en"
	_, body = b.get("/acme/panel/users")
	if !strings.Contains(body, "password, single sign-on") || !strings.Contains(body, "/unlink") {
		t.Errorf("users page:\n%s", body)
	}
	owner := f.users["owner@acme.test"]
	resp, body = b.post("/acme/panel/users/"+strconv.FormatInt(owner.ID, 10)+"/unlink", nil)
	wantStatus(t, "unlink", resp, body, 200)
	resp, body = b.get("/acme/panel/")
	wantStatus(t, "the owner's own session after unlinking themselves", resp, body, 200)
	other := f.browser(t)
	resp, body = other.oidcLogin("acme", nil)
	wantStatus(t, "other subject after unlink", resp, body, http.StatusSeeOther)
	if u, _ = f.db.User(context.Background(), owner.TenantID, owner.ID); u.OIDCSubject != "someone-else" {
		t.Errorf("subject after unlink %q", u.OIDCSubject)
	}
	resp, body = other.get("/acme/panel/")
	wantStatus(t, "the other subject's session", resp, body, 200)
	// Unlinked again, the session the other subject opened ends with the
	// link; the session of the owner who unlinks stays.
	b.get("/acme/panel/users")
	resp, body = b.post("/acme/panel/users/"+strconv.FormatInt(owner.ID, 10)+"/unlink", nil)
	wantStatus(t, "second unlink", resp, body, 200)
	resp, body = other.get("/acme/panel/")
	wantStatus(t, "the unlinked subject's session", resp, body, http.StatusSeeOther)
	resp, body = b.get("/acme/panel/")
	wantStatus(t, "the unlinking owner's session", resp, body, 200)
	// The other subject links again at its next login, as before.
	resp, body = other.oidcLogin("acme", nil)
	wantStatus(t, "other subject after the second unlink", resp, body, http.StatusSeeOther)
	// Beta's owner cannot unlink acme's users.
	bb := f.browser(t)
	bb.login("beta", "owner@beta.test")
	resp, body = bb.post("/beta/panel/users/"+strconv.FormatInt(owner.ID, 10)+"/unlink", nil)
	wantStatus(t, "unlink across tenants", resp, body, 404)

	// Without auto provisioning an unknown address is refused.
	p.Set(func(p *oidctest.Provider) { p.Subject, p.Claims["email"] = "sub-3", "stranger@acme.test" })
	b3 := f.browser(t)
	b3.lang = "en"
	resp, body = b3.oidcLogin("acme", nil)
	wantStatus(t, "unknown user", resp, body, 403)
	if !strings.Contains(body, "no active user") {
		t.Errorf("no explanation:\n%.500s", body)
	}

	// A disabled user is refused.
	member := f.users["member@acme.test"]
	f.db.SetUserEnabled(context.Background(), member.TenantID, member.ID, false)
	p.Set(func(p *oidctest.Provider) { p.Subject, p.Claims["email"] = "sub-4", "member@acme.test" })
	resp, body = f.browser(t).oidcLogin("acme", nil)
	wantStatus(t, "disabled user", resp, body, 403)
}

func noSession(t *testing.T, what string, resp *http.Response) {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == "__Host-invocheck_session" && c.Value != "" {
			t.Errorf("%s: a session was started", what)
		}
	}
}

func TestOIDCRefusals(t *testing.T) {
	cases := []struct {
		name   string
		cfg    func(c *store.OIDCConfig)
		prov   func(p *oidctest.Provider)
		edit   func(u *url.URL)
		status int
	}{
		{name: "wrong state", edit: func(u *url.URL) {
			q := u.Query()
			q.Set("state", "forged")
			u.RawQuery = q.Encode()
		}, status: 400},
		{name: "wrong nonce", prov: func(p *oidctest.Provider) { p.Nonce = "forged" }, status: 400},
		{name: "unverified e-mail", prov: func(p *oidctest.Provider) { p.Claims["email_verified"] = false }, status: 403},
		{name: "no e-mail", prov: func(p *oidctest.Provider) { delete(p.Claims, "email") }, status: 403},
		{name: "group not allowed", cfg: func(c *store.OIDCConfig) { c.GroupsClaim, c.AllowedGroups = "groups", []string{"admins"} }, status: 403},
		{name: "provider error", edit: func(u *url.URL) {
			q := u.Query()
			q.Del("code")
			q.Set("error", "access_denied")
			u.RawQuery = q.Encode()
		}, status: 502},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, p := newOIDCServer(t, tc.cfg)
			if tc.prov != nil {
				p.Set(tc.prov)
			}
			resp, body := f.browser(t).oidcLogin("acme", tc.edit)
			wantStatus(t, tc.name, resp, body, tc.status)
			noSession(t, tc.name, resp)
			if !strings.Contains(body, `name="password"`) {
				t.Errorf("the error page has no password form")
			}
			if strings.Contains(f.logs.String(), clientSecret) {
				t.Error("the client secret is in the log")
			}
		})
	}
}

func TestOIDCFlowCookie(t *testing.T) {
	f, _ := newOIDCServer(t, nil, "acme", "beta")
	// A callback without the flow cookie fails.
	b := f.browser(t)
	resp, body := b.oidcLogin("acme", nil)
	wantStatus(t, "first login", resp, body, http.StatusSeeOther)
	resp, body = b.get("/acme/panel/oidc/callback?code=x&state=y")
	wantStatus(t, "replayed callback", resp, body, 400)

	// A flow of acme is no flow of beta, even with the same provider.
	resp, body = f.browser(t).oidcLogin("acme", func(u *url.URL) { u.Path = "/beta/panel/oidc/callback" })
	wantStatus(t, "acme's flow at beta", resp, body, 400)
	noSession(t, "acme's flow at beta", resp)
}

func TestOIDCDiscoveryFailureKeepsPasswordLogin(t *testing.T) {
	f, p := newOIDCServer(t, nil)
	p.Set(func(p *oidctest.Provider) { p.Down = true })
	b := f.browser(t)
	b.lang = "en"
	resp, body := b.get("/acme/panel/oidc/start")
	wantStatus(t, "start with the provider down", resp, body, http.StatusBadGateway)
	if !strings.Contains(body, "cannot be reached") || !strings.Contains(body, `name="password"`) {
		t.Errorf("error page:\n%.800s", body)
	}
	b.login("acme", "owner@acme.test")
}

func TestOIDCOffAndPasswordOff(t *testing.T) {
	f, _ := newOIDCServer(t, nil)
	// Not allowed by the administrator: no button, start is 404.
	allowOIDC(t, f, "acme", false, false)
	b := f.browser(t)
	if _, body := b.get("/acme/panel/login"); strings.Contains(body, "oidc/start") {
		t.Error("button shown though OIDC is not allowed")
	}
	resp, body := b.get("/acme/panel/oidc/start")
	wantStatus(t, "start not allowed", resp, body, 404)
	// Password login off with OIDC: only the button.
	allowOIDC(t, f, "acme", true, true)
	_, body = b.get("/acme/panel/login")
	if !strings.Contains(body, "oidc/start") || strings.Contains(body, `name="password"`) {
		t.Errorf("login page:\n%s", body)
	}
	resp, body = b.oidcLogin("acme", nil)
	wantStatus(t, "OIDC login with password login off", resp, body, http.StatusSeeOther)
	// Beta has no OIDC.
	resp, body = b.get("/beta/panel/oidc/start")
	wantStatus(t, "beta start", resp, body, 404)
	// The admin panel shows the state and the issuer, never the secret.
	ab := f.browser(t)
	ab.lang = "en"
	ab.adminLogin()
	_, body = ab.get("/admin/tenants/acme")
	if !strings.Contains(body, "on · http://127.0.0.1") || strings.Contains(body, clientSecret) {
		t.Errorf("admin tenant page:\n%s", body)
	}
	_, body = ab.get("/admin/tenants/beta")
	if !strings.Contains(body, "not set up") {
		t.Errorf("admin page of beta:\n%s", body)
	}
}

func TestOIDCSettingsPage(t *testing.T) {
	f := newPanelServer(t, func(c *config.Config) { c.OIDC.AllowInsecure = true }, true)
	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	resp, body := b.get("/acme/panel/oidc")
	wantStatus(t, "page not allowed", resp, body, 200)
	if strings.Contains(body, `name="issuer"`) {
		t.Error("form shown though OIDC is not allowed")
	}
	// The issuer is a loopback address the guarded client refuses at
	// once, so discovery fails fast.
	form := url.Values{"enabled": {"on"}, "issuer": {"https://127.0.0.1:1/realms/acme"}, "client_id": {"inv"}, "client_secret": {clientSecret}}
	resp, body = b.post("/acme/panel/oidc", form)
	wantStatus(t, "save not allowed", resp, body, 403)

	allowOIDC(t, f, "acme", true, false)
	resp, body = b.get("/acme/panel/oidc")
	if !strings.Contains(body, "https://"+strings.TrimPrefix(f.URL, "https://")+"/acme/panel/oidc/callback") {
		t.Errorf("no redirect URI:\n%s", body)
	}
	form.Set("csrf", "-")
	resp, body = b.post("/acme/panel/oidc", form)
	wantStatus(t, "save without token", resp, body, 403)
	form.Del("csrf")
	for name, bad := range map[string]url.Values{
		"bad issuer":    {"issuer": {"ftp://idp"}},
		"incomplete":    {"enabled": {"on"}, "issuer": {"https://idp.example.com"}},
		"groups":        {"allowed_groups": {"a b"}},
		"claim":         {"email_claim": {"e mail"}},
		"issuer with ?": {"issuer": {"https://idp.example.com/?x=1"}},
		// Text PostgreSQL cannot hold (review AV3): refused, not a 500
		// there.
		"client id with NUL": {"issuer": {"https://idp.example.com"}, "client_id": {"inv\x00"}},
		"scopes not UTF-8":   {"scopes": {"openid \xff"}},
		"groups with NUL":    {"groups_claim": {"g"}, "allowed_groups": {"a\x00"}},
		"claim not UTF-8":    {"name_claim": {"n\xfe"}},
		"secret with NUL":    {"issuer": {"https://idp.example.com"}, "client_id": {"inv"}, "client_secret": {"s\x00"}},
		"issuer not UTF-8":   {"issuer": {"https://idp.example.com/\xff"}},
		// Two halves of "é" in two fields: valid only together (AY1).
		"character split across fields": {"issuer": {"https://idp.example.com"}, "client_id": {"inv\xc3"}, "client_secret": {"\xa9s"}},
	} {
		resp, body = b.post("/acme/panel/oidc", bad)
		wantStatus(t, name, resp, body, 400)
	}
	// Discovery fails (a loopback address); the
	// settings are saved with a warning.
	form.Set("scopes", "openid email groups")
	form.Set("groups_claim", "groups")
	form.Set("allowed_groups", "invoices billing")
	resp, body = b.post("/acme/panel/oidc", form)
	wantStatus(t, "save", resp, body, 200)
	if strings.Contains(body, clientSecret) {
		t.Error("the page shows the client secret")
	}
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	c, err := f.db.OIDCConfig(ctx, acme.ID)
	if err != nil || !c.Enabled || c.ClientSecret != clientSecret || len(c.AllowedGroups) != 2 || len(c.Scopes) != 3 {
		t.Fatalf("stored %+v %v", c, err)
	}
	// An empty secret keeps the stored one; clear_secret removes it.
	form.Del("client_secret")
	b.post("/acme/panel/oidc", form)
	if c, _ = f.db.OIDCConfig(ctx, acme.ID); c.ClientSecret != clientSecret {
		t.Error("empty secret field replaced the secret")
	}
	// A new issuer does not get the stored secret: it must be entered
	// again (or cleared).
	moved := url.Values{}
	for k, v := range form {
		moved[k] = v
	}
	moved.Set("issuer", "https://127.0.0.2:1/realms/other")
	resp, body = b.post("/acme/panel/oidc", moved)
	wantStatus(t, "new issuer without a secret", resp, body, 400)
	if !strings.Contains(body, `name="clear_secret"`) {
		t.Error("the form after a new issuer offers no way to clear the secret")
	}
	if c, _ = f.db.OIDCConfig(ctx, acme.ID); c.Issuer != "https://127.0.0.1:1/realms/acme" || c.ClientSecret != clientSecret {
		t.Errorf("a new issuer without a secret was saved: %q", c.Issuer)
	}
	moved.Set("client_secret", "another-secret-for-the-new-issuer")
	resp, body = b.post("/acme/panel/oidc", moved)
	wantStatus(t, "new issuer with a secret", resp, body, 200)
	if c, _ = f.db.OIDCConfig(ctx, acme.ID); c.ClientSecret != "another-secret-for-the-new-issuer" {
		t.Error("the new secret was not saved")
	}
	form.Set("client_secret", clientSecret)
	resp, body = b.post("/acme/panel/oidc", form) // back, with the first secret
	wantStatus(t, "back to the first issuer", resp, body, 200)
	form.Set("clear_secret", "on")
	form.Del("client_secret")
	b.post("/acme/panel/oidc", form)
	if c, _ = f.db.OIDCConfig(ctx, acme.ID); c.ClientSecret != "" {
		t.Error("secret not removed")
	}
	if strings.Contains(f.logs.String(), clientSecret) {
		t.Error("the client secret is in the log")
	}
	// Beta's configuration is untouched.
	beta, _ := f.db.TenantBySlug(ctx, "beta")
	if _, err := f.db.OIDCConfig(ctx, beta.ID); err == nil {
		t.Error("beta has a configuration")
	}
}

// When the owners switch to another issuer, a subject linked at the old
// issuer no longer logs in: subjects are unique only at their issuer, and
// the new provider's account with the same subject may be anyone's.
func TestOIDCNewIssuerDoesNotReuseSubjects(t *testing.T) {
	f, old := newOIDCServer(t, nil)
	old.Claims = map[string]any{"email": "owner@acme.test", "email_verified": true}
	b := f.browser(t)
	resp, body := b.oidcLogin("acme", nil)
	wantStatus(t, "owner at the old issuer", resp, body, 303)
	if u, err := f.db.User(context.Background(), f.users["owner@acme.test"].TenantID, f.users["owner@acme.test"].ID); err != nil || u.OIDCSubject != old.Subject {
		t.Fatalf("owner not linked: %+v %v", u, err)
	}

	// The new provider has an account with the same subject, of someone
	// else.
	p := oidctest.New("invocheck", clientSecret)
	t.Cleanup(p.Close)
	p.Subject = old.Subject
	p.Claims = map[string]any{"email": "mallory@acme.test", "email_verified": true}
	ob := f.browser(t)
	ob.login("acme", "owner@acme.test")
	ob.get("/acme/panel/oidc")
	resp, body = ob.post("/acme/panel/oidc", url.Values{"enabled": {"on"}, "auto_provision": {"on"},
		"issuer": {p.Issuer()}, "client_id": {"invocheck"}, "client_secret": {clientSecret}})
	wantStatus(t, "switch issuer", resp, body, 200)

	m := f.browser(t)
	resp, body = m.oidcLogin("acme", nil)
	wantStatus(t, "same subject at the new issuer", resp, body, 303)
	m.get("/acme/panel/")
	resp, body = m.get("/acme/panel/users")
	wantStatus(t, "the new issuer's user is a new member, not the owner", resp, body, 403)
}

// An owner who moves the tenant to another issuer while a login at the
// old one waits for its token: the login links nobody and starts no
// session, so the old issuer's subject cannot be linked under the new
// issuer, where the same subject may be someone else (BP1).
func TestOIDCLoginRacingAnIssuerChangeLinksNobody(t *testing.T) {
	f, old := newOIDCServer(t, nil)
	old.Claims = map[string]any{"email": "owner@acme.test", "email_verified": true}
	owner := f.users["owner@acme.test"]
	ctx := context.Background()
	old.Set(func(p *oidctest.Provider) {
		p.OnToken = func() {
			c, err := f.db.OIDCConfig(ctx, owner.TenantID)
			if err != nil {
				t.Error(err)
				return
			}
			c.Issuer = "https://new.example"
			if err := f.db.SetOIDCConfig(ctx, c); err != nil {
				t.Error(err)
			}
		}
	})
	b := f.browser(t)
	resp, body := b.oidcLogin("acme", nil)
	wantStatus(t, "login at the replaced issuer", resp, body, 403)
	if u, err := f.db.User(ctx, owner.TenantID, owner.ID); err != nil || u.OIDCSubject != "" {
		t.Fatalf("owner linked under the replaced issuer: %+v %v", u, err)
	}
	resp, body = b.get("/acme/panel/")
	if resp.StatusCode == 200 {
		t.Fatalf("a session after the refused login: %.300s", body)
	}
}

// A login at the old issuer that gets its token after an owner moved the
// tenant to a new issuer, and after a user linked the new issuer's
// subject of the same value, is not that user: found neither by the
// subject nor by the address (BP2).
func TestOIDCLoginAtAReplacedIssuerFindsNoLinkOfTheNewOne(t *testing.T) {
	for _, email := range []string{"someone@acme.test", "owner@acme.test"} {
		t.Run(email, func(t *testing.T) {
			f, old := newOIDCServer(t, func(c *store.OIDCConfig) { c.AutoProvision = false })
			old.Claims = map[string]any{"email": email, "email_verified": true}
			owner := f.users["owner@acme.test"]
			ctx := context.Background()
			old.Set(func(p *oidctest.Provider) {
				p.OnToken = func() {
					c, err := f.db.OIDCConfig(ctx, owner.TenantID)
					if err != nil {
						t.Error(err)
						return
					}
					c.Issuer = "https://new.example"
					if err := f.db.SetOIDCConfig(ctx, c); err != nil {
						t.Error(err)
					}
					// The owner logs in at the new issuer, whose
					// subject has the old one's value.
					if err := f.db.LinkOIDCSubject(ctx, owner.TenantID, owner.ID, p.Subject, c.Issuer, c.ClientID); err != nil {
						t.Error(err)
					}
				}
			})
			b := f.browser(t)
			resp, body := b.oidcLogin("acme", nil)
			wantStatus(t, "login at the replaced issuer", resp, body, 403)
			resp, body = b.get("/acme/panel/")
			if resp.StatusCode == 200 {
				t.Fatalf("a session after the refused login: %.300s", body)
			}
		})
	}
}

// Two first logins of one address at once (two tabs) with auto
// provisioning: the one whose user the other created meanwhile finds that
// user, rather than failing with an internal error (BP3).
func TestOIDCFirstLoginsAtOnce(t *testing.T) {
	for round := 0; round < 5; round++ {
		f, p := newOIDCServer(t, nil)
		var arrived sync.WaitGroup
		arrived.Add(2)
		p.Set(func(p *oidctest.Provider) {
			p.OnToken = func() {
				// Both logins have their token before either looks
				// for the user.
				arrived.Done()
				arrived.Wait()
			}
		})
		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i := range codes {
			b := f.browser(t)
			wg.Add(1)
			go func() {
				defer wg.Done()
				resp, _ := b.oidcLogin("acme", nil)
				codes[i] = resp.StatusCode
			}()
		}
		wg.Wait()
		if codes[0] != 303 || codes[1] != 303 {
			t.Fatalf("round %d: answers %v, want 303 for both", round, codes)
		}
	}
}
