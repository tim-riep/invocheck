package app

import (
	"context"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/qr"
	"github.com/tim-riep/invocheck/server/store"
)

var (
	secretOnPage  = regexp.MustCompile(`<code class="secret-key">([A-Z2-7 ]+)</code>`)
	otpauthOnPage = regexp.MustCompile(`<a href="(otpauth://[^"]+)">`)
	codesOnPage   = regexp.MustCompile(`<li><code>([a-z2-9]{5}-[a-z2-9]{5})</code></li>`)
)

// codeNow is the TOTP code of the secret at the server's time.
func (f *panelFixture) codeNow(t *testing.T, secret string) string {
	t.Helper()
	c, err := auth.TOTPCode(secret, auth.TOTPStep(f.db.Now()))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// setUpTOTP turns the second factor of the logged-in user on through its
// account page (base: "/acme/panel" or "/admin") and returns the secret
// and the recovery codes shown.
func setUpTOTP(t *testing.T, f *panelFixture, b *browser, base string) (string, []string) {
	t.Helper()
	resp, body := b.get(base + "/account")
	wantStatus(t, "account page", resp, body, 200)
	if !strings.Contains(body, `value="start"`) {
		t.Fatalf("no setup button:\n%.600s", body)
	}
	resp, body = b.post(base+"/account/totp", url.Values{"action": {"start"}})
	wantStatus(t, "start", resp, body, 200)
	m := secretOnPage.FindStringSubmatch(body)
	if m == nil || !strings.Contains(body, "otpauth://totp/") {
		t.Fatalf("no secret on the page:\n%s", body[strings.Index(body, "<main"):])
	}
	secret := strings.ReplaceAll(m[1], " ", "")
	// The QR code beside the key is the otpauth link's URI.
	link := otpauthOnPage.FindStringSubmatch(body)
	if link == nil {
		t.Fatalf("no otpauth link:\n%s", body[strings.Index(body, "<main"):])
	}
	code, err := qr.Encode(html.UnescapeString(link[1]))
	if err != nil {
		t.Fatal(err)
	}
	svg := code.SVG("")
	if !strings.Contains(body, `<div class="qr"><svg `) || !strings.Contains(body, svg[strings.Index(svg, `<path`):]) {
		t.Fatalf("no QR code of %s on the page:\n%s", link[1], body[strings.Index(body, "<main"):])
	}
	resp, body = b.post(base+"/account/totp", url.Values{"action": {"confirm"}, "code": {"000000"}})
	if resp.StatusCode != http.StatusBadRequest && f.codeNow(t, secret) != "000000" {
		t.Fatalf("a wrong code turned it on: %s", resp.Status)
	}
	resp, body = b.post(base+"/account/totp", url.Values{"action": {"confirm"}, "code": {f.codeNow(t, secret)}})
	wantStatus(t, "confirm", resp, body, 200)
	var codes []string
	for _, c := range codesOnPage.FindAllStringSubmatch(body, -1) {
		codes = append(codes, c[1])
	}
	if len(codes) != auth.RecoveryCodes {
		t.Fatalf("%d recovery codes shown:\n%.800s", len(codes), body)
	}
	return secret, codes
}

func TestPanelTwoFactorLogin(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	b := f.browser(t)
	b.login("acme", "member@acme.test")
	other := f.browser(t)
	other.login("acme", "member@acme.test")
	secret, codes := setUpTOTP(t, f, b, "/acme/panel")
	// The other session, logged in without the code, has ended; this one
	// lives on.
	if resp, _ := other.get("/acme/panel/"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("the other session after turning it on: %s", resp.Status)
	}
	if resp, _ := b.get("/acme/panel/"); resp.StatusCode != 200 {
		t.Errorf("the own session after turning it on: %s", resp.Status)
	}
	f.clock.Advance(30 * time.Second)

	// The password alone gives no session, but asks for the code.
	n := f.browser(t)
	n.get("/acme/panel/login")
	resp, body := n.post("/acme/panel/login", url.Values{"email": {"member@acme.test"}, "password": {testPassword}})
	wantStatus(t, "password step", resp, body, 200)
	if !strings.Contains(body, `action="/acme/panel/login/code"`) {
		t.Fatalf("no code form:\n%.600s", body)
	}
	if resp, _ := n.get("/acme/panel/"); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("a session after the password alone: %s", resp.Status)
	}
	resp, body = n.post("/acme/panel/login/code", url.Values{"code": {"12345"}})
	wantStatus(t, "wrong code", resp, body, 401)
	code := f.codeNow(t, secret)
	resp, body = n.post("/acme/panel/login/code", url.Values{"code": {code[:3] + " " + code[3:]}})
	wantStatus(t, "code", resp, body, 303)
	if resp, _ := n.get("/acme/panel/"); resp.StatusCode != 200 {
		t.Fatalf("no session after the code: %s", resp.Status)
	}

	// The same code does not log in twice.
	n2 := f.browser(t)
	n2.get("/acme/panel/login")
	n2.post("/acme/panel/login", url.Values{"email": {"member@acme.test"}, "password": {testPassword}})
	resp, body = n2.post("/acme/panel/login/code", url.Values{"code": {code}})
	wantStatus(t, "a used code", resp, body, 401)
	// A recovery code does, once.
	resp, body = n2.post("/acme/panel/login/code", url.Values{"code": {strings.ToUpper(codes[0])}})
	wantStatus(t, "recovery code", resp, body, 303)
	n3 := f.browser(t)
	n3.get("/acme/panel/login")
	n3.post("/acme/panel/login", url.Values{"email": {"member@acme.test"}, "password": {testPassword}})
	resp, body = n3.post("/acme/panel/login/code", url.Values{"code": {codes[0]}})
	wantStatus(t, "a used recovery code", resp, body, 401)

	// Without the cookie of the password step there is nothing to pass.
	n4 := f.browser(t)
	n4.get("/acme/panel/login")
	resp, body = n4.post("/acme/panel/login/code", url.Values{"code": {codes[1]}})
	wantStatus(t, "code without a password", resp, body, 401)
	// A pending login expires.
	n3.post("/acme/panel/login", url.Values{"email": {"member@acme.test"}, "password": {testPassword}})
	f.clock.Advance(6 * time.Minute)
	resp, body = n3.post("/acme/panel/login/code", url.Values{"code": {codes[1]}})
	wantStatus(t, "expired", resp, body, 401)
	if !strings.Contains(body, `type="password"`) {
		t.Error("an expired login does not go back to the password form")
	}

	// The audit log has the logins with their second factor.
	es, err := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: f.users["member@acme.test"].TenantID, Action: store.AuditLogin, Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	var hows []string
	for _, e := range es {
		hows = append(hows, e.Detail)
	}
	all := strings.Join(hows, ",")
	if !strings.Contains(all, "password+totp") || !strings.Contains(all, "password+recovery code") {
		t.Errorf("login entries: %v", hows)
	}

	// The owner sees it and resets it; then the password alone logs in.
	o := f.browser(t)
	o.login("acme", "owner@acme.test")
	resp, body = o.get("/acme/panel/users")
	if !strings.Contains(body, "/totp\"") {
		t.Errorf("the users page does not show the second factor:\n%.600s", body)
	}
	id := f.users["member@acme.test"].ID
	resp, body = o.post("/acme/panel/users/"+itoa(id)+"/totp", nil)
	wantStatus(t, "reset", resp, body, 200)
	if resp, _ := n.get("/acme/panel/"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("the user's session after the reset: %s", resp.Status)
	}
	n.login("acme", "member@acme.test")
}

func TestPanelAccountTOTPOffAndCodes(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	secret, old := setUpTOTP(t, f, b, "/acme/panel")
	f.clock.Advance(30 * time.Second)
	resp, body := b.get("/acme/panel/account")
	if !strings.Contains(body, "10") {
		t.Errorf("the codes left are not shown:\n%.600s", body)
	}
	resp, body = b.post("/acme/panel/account/totp", url.Values{"action": {"codes"}, "code": {"000001"}})
	if f.codeNow(t, secret) != "000001" {
		wantStatus(t, "new codes with a wrong code", resp, body, 400)
	}
	resp, body = b.post("/acme/panel/account/totp", url.Values{"action": {"codes"}, "code": {f.codeNow(t, secret)}})
	wantStatus(t, "new codes", resp, body, 200)
	if len(codesOnPage.FindAllStringSubmatch(body, -1)) != auth.RecoveryCodes {
		t.Fatal("no new codes shown")
	}
	f.clock.Advance(30 * time.Second)
	// The old codes no longer work.
	n := f.browser(t)
	n.get("/acme/panel/login")
	n.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {testPassword}})
	resp, body = n.post("/acme/panel/login/code", url.Values{"code": {old[0]}})
	wantStatus(t, "an old recovery code", resp, body, 401)
	resp, body = b.post("/acme/panel/account/totp", url.Values{"action": {"disable"}, "code": {f.codeNow(t, secret)}})
	wantStatus(t, "disable", resp, body, 200)
	n2 := f.browser(t)
	n2.login("acme", "owner@acme.test")
}

func TestPanelChangeOwnPassword(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.login("acme", "member@acme.test")
	other := f.browser(t)
	other.login("acme", "member@acme.test")
	const pw = "a new password of mine"
	resp, body := b.post("/acme/panel/account/password", url.Values{"current": {"wrong"}, "new": {pw}, "confirm": {pw}})
	wantStatus(t, "wrong current", resp, body, 400)
	resp, body = b.post("/acme/panel/account/password", url.Values{"current": {testPassword}, "new": {"short"}, "confirm": {"short"}})
	wantStatus(t, "short", resp, body, 400)
	resp, body = b.post("/acme/panel/account/password", url.Values{"current": {testPassword}, "new": {pw}, "confirm": {pw + "x"}})
	wantStatus(t, "mismatch", resp, body, 400)
	resp, body = b.post("/acme/panel/account/password", url.Values{"current": {testPassword}, "new": {pw}, "confirm": {pw}, "csrf": {"-"}})
	wantStatus(t, "no token", resp, body, 403)
	resp, body = b.post("/acme/panel/account/password", url.Values{"current": {testPassword}, "new": {pw}, "confirm": {pw}})
	wantStatus(t, "change", resp, body, 200)
	if resp, _ := b.get("/acme/panel/"); resp.StatusCode != 200 {
		t.Errorf("own session after the change: %s", resp.Status)
	}
	if resp, _ := other.get("/acme/panel/"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("other session after the change: %s", resp.Status)
	}
	n := f.browser(t)
	n.get("/acme/panel/login")
	resp, body = n.post("/acme/panel/login", url.Values{"email": {"member@acme.test"}, "password": {pw}})
	wantStatus(t, "login with the new password", resp, body, 303)
}

func TestAdminTwoFactorLogin(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.adminLogin()
	secret, _ := setUpTOTP(t, f, b, "/admin")
	f.clock.Advance(30 * time.Second)
	n := f.browser(t)
	n.get("/admin/login")
	resp, body := n.post("/admin/login", url.Values{"email": {"admin@platform.test"}, "password": {testPassword}})
	wantStatus(t, "password step", resp, body, 200)
	if !strings.Contains(body, `action="/admin/login/code"`) {
		t.Fatalf("no code form:\n%.600s", body)
	}
	if resp, _ := n.get("/admin/"); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("an admin session after the password alone: %s", resp.Status)
	}
	// A pending tenant login is no admin login, nor the other way round.
	resp, body = n.post("/acme/panel/login/code", url.Values{"code": {f.codeNow(t, secret)}})
	wantStatus(t, "the admin's code at a tenant", resp, body, 401)
	// That failed attempt ended the pending login: the password again.
	n.post("/admin/login", url.Values{"email": {"admin@platform.test"}, "password": {testPassword}})
	resp, body = n.post("/admin/login/code", url.Values{"code": {f.codeNow(t, secret)}})
	wantStatus(t, "code", resp, body, 303)
	if resp, _ := n.get("/admin/"); resp.StatusCode != 200 {
		t.Fatalf("no admin session after the code: %s", resp.Status)
	}
}

func TestPanelTenantRequiresTwoFactor(t *testing.T) {
	f := newPanelServer(t, nil, true)
	o := f.browser(t)
	o.login("acme", "owner@acme.test")
	m := f.browser(t)
	m.login("acme", "member@acme.test")
	o.get("/acme/panel/settings")
	resp, body := o.post("/acme/panel/settings", url.Values{"language": {"de"}, "buffer_ttl": {""}, "require_2fa": {"on"}})
	wantStatus(t, "settings", resp, body, 200)
	if !strings.Contains(body, `name="require_2fa" checked`) {
		t.Error("the setting is not shown as on")
	}
	// Both, logged in before, are held at the account page now; the
	// owner's own session too.
	for _, b := range []*browser{o, m} {
		resp, _ = b.get("/acme/panel/jobs")
		if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/acme/panel/account" {
			t.Fatalf("a page without a second factor: %s %s", resp.Status, resp.Header.Get("Location"))
		}
	}
	resp, body = o.post("/acme/panel/settings", url.Values{"language": {"de"}, "buffer_ttl": {""}})
	wantStatus(t, "a change without a second factor", resp, body, 403)
	resp, body = m.get("/acme/panel/account")
	wantStatus(t, "account page", resp, body, 200)
	if !strings.Contains(body, "verlangt die Zwei-Faktor-Anmeldung") {
		t.Errorf("the account page does not say why:\n%s", body[strings.Index(body, "<main"):])
	}
	secret, _ := setUpTOTP(t, f, m, "/acme/panel")
	if resp, _ := m.get("/acme/panel/jobs"); resp.StatusCode != 200 {
		t.Errorf("after the setup: %s", resp.Status)
	}
	// It cannot be turned off while required.
	f.clock.Advance(30 * time.Second)
	resp, body = m.post("/acme/panel/account/totp", url.Values{"action": {"disable"}, "code": {f.codeNow(t, secret)}})
	wantStatus(t, "turning it off while required", resp, body, 400)
	if u, _ := f.db.User(context.Background(), f.users["member@acme.test"].TenantID, f.users["member@acme.test"].ID); !u.TwoFactor {
		t.Error("it was turned off")
	}
	// Logout works without it.
	resp, body = o.post("/acme/panel/logout", nil)
	wantStatus(t, "logout", resp, body, 303)
}

// A login waiting for its code ends when an administrator turns the
// tenant's password login off, or an owner sets the user's password anew
// (review BS1, BS2).
func TestPanelPendingLoginEnds(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.browser(t)
	b.login("acme", "member@acme.test")
	secret, _ := setUpTOTP(t, f, b, "/acme/panel")
	f.clock.Advance(30 * time.Second)
	pending := func() *browser {
		n := f.browser(t)
		n.get("/acme/panel/login")
		resp, body := n.post("/acme/panel/login", url.Values{"email": {"member@acme.test"}, "password": {testPassword}})
		wantStatus(t, "password step", resp, body, 200)
		return n
	}

	n := pending()
	allowOIDC(t, f, "acme", true, true)
	resp, body := n.post("/acme/panel/login/code", url.Values{"code": {f.codeNow(t, secret)}})
	wantStatus(t, "code after the password login was turned off", resp, body, 403)
	if resp, _ := n.get("/acme/panel/"); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("a session after the password login was turned off: %s", resp.Status)
	}
	allowOIDC(t, f, "acme", false, false)

	n = pending()
	o := f.browser(t)
	o.login("acme", "owner@acme.test")
	id := f.users["member@acme.test"].ID
	resp, body = o.post("/acme/panel/users/"+itoa(id)+"/password", nil)
	wantStatus(t, "new password", resp, body, 200)
	f.clock.Advance(30 * time.Second)
	resp, body = n.post("/acme/panel/login/code", url.Values{"code": {f.codeNow(t, secret)}})
	wantStatus(t, "code after a new password", resp, body, 401)
	if resp, _ := n.get("/acme/panel/"); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("a session with the old password: %s", resp.Status)
	}
}
