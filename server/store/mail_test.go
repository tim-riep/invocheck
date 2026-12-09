package store

import (
	"context"
	"testing"
	"time"
)

// TestMailOAuthProvider: the provider a mailbox was connected with is
// kept, and a rotated secret replaces only the one it was rotated from.
func TestMailOAuthProvider(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	acc := &MailAccount{TenantID: a.ID, Host: "imap.example.com", Port: 993, Security: MailTLS, Username: "in@acme.test",
		Auth: MailAuthOAuth2, Secret: "r1", Folder: "INBOX", DoneFolder: "done", Interval: 5 * time.Minute,
		Reply: MailReplyNone, SMTPPort: 465, SMTPSecurity: MailTLS, OAuthProvider: "microsoft"}
	if err := d.SetMailAccount(ctx, acc); err != nil {
		t.Fatal(err)
	}
	got, err := d.MailAccount(ctx, a.ID)
	if err != nil || got.OAuthProvider != "microsoft" || got.Secret != "r1" {
		t.Fatalf("account %+v, %v", got, err)
	}
	if ok, err := d.ReplaceMailSecret(ctx, b.ID, "r1", "x"); ok || err != nil {
		t.Fatalf("beta replaced acme's secret: %t %v", ok, err)
	}
	if ok, err := d.ReplaceMailSecret(ctx, a.ID, "r1", "r2"); !ok || err != nil {
		t.Fatalf("replace: %t %v", ok, err)
	}
	// The old secret is gone: a second rotation from it changes nothing.
	if ok, err := d.ReplaceMailSecret(ctx, a.ID, "r1", "r3"); ok || err != nil {
		t.Fatalf("replaced a secret that changed meanwhile: %t %v", ok, err)
	}
	if got, _ = d.MailAccount(ctx, a.ID); got.Secret != "r2" {
		t.Fatalf("secret %q, want r2", got.Secret)
	}
	acc.OAuthProvider, acc.Secret = "", "pw"
	if err := d.SetMailAccount(ctx, acc); err != nil {
		t.Fatal(err)
	}
	if got, _ = d.MailAccount(ctx, a.ID); got.OAuthProvider != "" || got.Secret != "pw" {
		t.Fatalf("account after a save by hand: %+v", got)
	}
}

// TestMailForward: the forwarding of an account is kept, a mail with an
// address to forward to is pending until recorded, one without is not.
func TestMailForward(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	acc := &MailAccount{TenantID: a.ID, Host: "imap.example.com", Port: 993, Security: MailTLS, Username: "in@acme.test",
		Auth: MailAuthPassword, Secret: "pw", Folder: "INBOX", DoneFolder: "done", Interval: 5 * time.Minute,
		Reply: MailReplyNone, SMTPPort: 465, SMTPSecurity: MailTLS}
	if err := d.SetMailAccount(ctx, acc); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.MailAccount(ctx, a.ID); got.Forward != MailForwardNone || got.ForwardAddress != "" {
		t.Fatalf("default forward: %+v", got)
	}
	acc.Forward, acc.ForwardAddress = MailForwardValid, "ap@acme.test"
	if err := d.SetMailAccount(ctx, acc); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.MailAccount(ctx, a.ID); got.Forward != MailForwardValid || got.ForwardAddress != "ap@acme.test" {
		t.Fatalf("forward: %+v", got)
	}
	exp := time.Now().Add(time.Hour)
	m1 := &MailMessage{TenantID: a.ID, Key: "k1", Jobs: []string{"j1"}, ForwardTo: "ap@acme.test", ForwardMode: MailForwardAll, ExpiresAt: exp}
	m2 := &MailMessage{TenantID: a.ID, Key: "k2", ForwardMode: MailForwardValid, ExpiresAt: exp}
	for _, m := range []*MailMessage{m1, m2} {
		if err := d.CreateMailMessage(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	ms, err := d.PendingForwards(ctx, 10)
	if err != nil || len(ms) != 1 || ms[0].ID != m1.ID || ms[0].ForwardMode != MailForwardAll || ms[0].ForwardTo != "ap@acme.test" {
		t.Fatalf("pending forwards: %+v, %v", ms, err)
	}
	if err := d.MailForwardedTo(ctx, m1.ID, ReplySent, 2, ""); err != nil {
		t.Fatal(err)
	}
	if ms, _ := d.PendingForwards(ctx, 10); len(ms) != 0 {
		t.Fatalf("pending after sent: %d", len(ms))
	}
	all, _ := d.MailMessages(ctx, a.ID, 10)
	for _, m := range all {
		switch m.ID {
		case m1.ID:
			if m.ForwardState != ReplySent || m.Forwarded != 2 || m.ForwardAttempts != 1 {
				t.Errorf("forwarded mail: %+v", m)
			}
		case m2.ID:
			if m.ForwardState != ReplyNone || m.ForwardMode != MailForwardNone {
				t.Errorf("mail not forwarded: %+v", m)
			}
		}
	}
}
