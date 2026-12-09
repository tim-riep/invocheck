package app

import (
	"context"
	"crypto/rand"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/limits"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

// The mail page saves a tenant's mailbox with its secrets sealed, never
// shows them, keeps a stored one for an empty field, asks for it again
// when the server changes, and refuses bad settings.
func TestMailPage(t *testing.T) {
	f := newPanelServer(t, func(c *config.Config) { c.Mail.MinInterval = config.Duration(2 * time.Minute) }, true)
	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	resp, body := b.get("/acme/panel/mail")
	wantStatus(t, "page without the poller", resp, body, 404)

	k := make([]byte, seal.KeyLen)
	rand.Read(k)
	master, err := seal.NewMaster(map[string][]byte{"k1": k}, "k1")
	if err != nil {
		t.Fatal(err)
	}
	keys := seal.NewKeys(f.db, master)
	c := testConfig(nil)
	c.Mail.MinInterval = config.Duration(2 * time.Minute)
	mp, err := NewMailPoller(c, f.db, f.jobs, limits.New(f.db, nil, nil), keys, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.pn.SetMail(mp, MailRedirect(c))
	resp, body = b.get("/acme/panel/mail")
	wantStatus(t, "page", resp, body, 200)
	if !strings.Contains(body, `name="host"`) || !strings.Contains(body, "/acme/panel/mail\"") {
		t.Fatalf("no form or nav link:\n%s", body)
	}
	form := url.Values{"enabled": {"on"}, "host": {"imap.example.com"}, "port": {"993"}, "security": {"tls"},
		"username": {"invoices@acme.test"}, "auth": {"password"}, "secret": {"imap-password"}, "folder": {"INBOX"},
		"done_folder": {"Done"}, "interval": {"5"}, "reply": {"sender"}, "smtp_host": {"smtp.example.com"},
		"smtp_port": {"465"}, "smtp_security": {"tls"}}
	for name, mod := range map[string]url.Values{
		"incomplete":      {"secret": {""}},
		"bad port":        {"port": {"0"}},
		"plain":           {"security": {"plain"}},
		"short interval":  {"interval": {"1"}},
		"same folder":     {"done_folder": {"INBOX"}},
		"bad address":     {"reply": {"address"}, "reply_address": {"nobody"}},
		"bad host":        {"host": {"imap.example.com/x"}},
		"http token URL":  {"auth": {"oauth2"}, "token_url": {"http://idp.example.com/token"}},
		"secret with NUL": {"secret": {"a\x00b"}},
		"bad forward":     {"forward": {"some"}, "forward_address": {"ap@acme.test"}},
		"forward nowhere": {"forward": {"valid"}},
		"forward bad":     {"forward": {"valid"}, "forward_address": {"ap"}},
		"forward loop":    {"forward": {"all"}, "forward_address": {"Invoices@acme.test"}},
	} {
		bad := url.Values{}
		for k, v := range form {
			bad[k] = v
		}
		for k, v := range mod {
			bad[k] = v
		}
		resp, body = b.post("/acme/panel/mail", bad)
		wantStatus(t, name, resp, body, 400)
	}
	resp, body = b.post("/acme/panel/mail", form)
	wantStatus(t, "save", resp, body, 200)
	if strings.Contains(body, "imap-password") {
		t.Error("the page shows the password")
	}
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	a, err := f.db.MailAccount(ctx, acme.ID)
	if err != nil || !a.Enabled || a.Host != "imap.example.com" || a.Interval != 5*time.Minute || a.Reply != store.MailReplySender {
		t.Fatalf("stored: %+v, %v", a, err)
	}
	if !seal.IsSealedSecret(a.Secret) || strings.Contains(a.Secret, "imap-password") {
		t.Fatalf("secret not sealed: %q", a.Secret)
	}
	if s, err := seal.OpenSecret(ctx, keys, acme.ID, "mail/secret", a.Secret); err != nil || s != "imap-password" {
		t.Fatalf("open: %q, %v", s, err)
	}
	// An empty field keeps the stored secret.
	form.Del("secret")
	resp, body = b.post("/acme/panel/mail", form)
	wantStatus(t, "save again", resp, body, 200)
	if b2, _ := f.db.MailAccount(ctx, acme.ID); b2.Secret != a.Secret {
		t.Error("the stored secret changed")
	}
	// Another server does not get the stored secret.
	form.Set("host", "imap.attacker.example")
	resp, body = b.post("/acme/panel/mail", form)
	wantStatus(t, "new host without secret", resp, body, 400)
	form.Set("secret", "new-password")
	resp, body = b.post("/acme/panel/mail", form)
	wantStatus(t, "new host with secret", resp, body, 200)
	// Forwarding is kept with the account and shown.
	form.Set("forward", "valid")
	form.Set("forward_address", "ap@acme.test")
	form.Del("secret")
	resp, body = b.post("/acme/panel/mail", form)
	wantStatus(t, "forward", resp, body, 200)
	if a, _ := f.db.MailAccount(ctx, acme.ID); a.Forward != store.MailForwardValid || a.ForwardAddress != "ap@acme.test" {
		t.Fatalf("forward stored: %+v", a)
	}
	if !strings.Contains(body, `value="ap@acme.test"`) || !strings.Contains(body, `<option value="valid" selected>`) {
		t.Errorf("the page does not show the forward")
	}
	// Members do not see the page.
	m := f.browser(t)
	m.login("acme", "member@acme.test")
	resp, body = m.get("/acme/panel/mail")
	if resp.StatusCode == 200 {
		t.Errorf("a member sees the mail page")
	}
	// The audit log has the changes.
	entries, err := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditMailChange})
	if err != nil || len(entries) != 4 {
		t.Errorf("audit: %d, %v", len(entries), err)
	}
}
