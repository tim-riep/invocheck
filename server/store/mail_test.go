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
