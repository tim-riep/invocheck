package seal

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// A secret is sealed under the tenant's data key and bound to its name
// and tenant; without master keys it is kept in the clear.
func TestSecrets(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	acme, err := db.CreateTenant(ctx, "acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.CreateTenant(ctx, "other", "Other")
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewMaster(map[string][]byte{"k": testKey()}, "k")
	if err != nil {
		t.Fatal(err)
	}
	k := NewKeys(db, m)
	s, err := SealSecret(ctx, k, acme.ID, "mail/secret", "hunter2")
	if err != nil || !IsSealedSecret(s) || strings.Contains(s, "hunter2") {
		t.Fatalf("sealed: %q, %v", s, err)
	}
	if got, err := OpenSecret(ctx, k, acme.ID, "mail/secret", s); err != nil || got != "hunter2" {
		t.Fatalf("open: %q, %v", got, err)
	}
	if _, err := OpenSecret(ctx, k, acme.ID, "mail/smtp_secret", s); err == nil {
		t.Error("opened under another name")
	}
	if _, err := OpenSecret(ctx, k, other.ID, "mail/secret", s); err == nil {
		t.Error("opened by another tenant")
	}
	if _, err := OpenSecret(ctx, nil, acme.ID, "mail/secret", s); !errors.Is(err, ErrNoKeys) {
		t.Errorf("without keys: %v", err)
	}
	p, err := SealSecret(ctx, nil, acme.ID, "mail/secret", "hunter2")
	if err != nil || p != "p:hunter2" {
		t.Fatalf("plain: %q, %v", p, err)
	}
	if got, err := OpenSecret(ctx, k, acme.ID, "mail/secret", p); err != nil || got != "hunter2" {
		t.Fatalf("open plain: %q, %v", got, err)
	}
	if e, err := SealSecret(ctx, k, acme.ID, "mail/secret", ""); err != nil || e != "" {
		t.Fatalf("empty: %q, %v", e, err)
	}
}
