package auth

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/store"
)

func TestPasswordLogin(t *testing.T) {
	ctx := context.Background()
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a, _ := db.CreateTenant(ctx, "acme", "")
	b, _ := db.CreateTenant(ctx, "beta", "")
	if _, err := db.CreateUser(ctx, a.ID, "ann@example.com", HashPassword("secret one", cheap), store.RoleOwner); err != nil {
		t.Fatal(err)
	}
	stronger := cheap
	stronger.Memory = 2048

	if _, err := PasswordLogin(ctx, db, a.ID, "ann@example.com", "wrong", stronger); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("wrong password: %v", err)
	}
	if _, err := PasswordLogin(ctx, db, b.ID, "ann@example.com", "secret one", stronger); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("user of acme logged in at beta: %v", err)
	}
	u, err := PasswordLogin(ctx, db, a.ID, "Ann@Example.com", "secret one", stronger)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u.PasswordHash, "m=2048,") {
		t.Errorf("hash not upgraded: %s", u.PasswordHash)
	}
	stored, _ := db.UserByEmail(ctx, a.ID, "ann@example.com")
	if stored.PasswordHash != u.PasswordHash || stored.LastLoginAt == nil {
		t.Errorf("stored %+v", stored)
	}
	if _, err := PasswordLogin(ctx, db, a.ID, "ann@example.com", "secret one", stronger); err != nil {
		t.Errorf("login with the upgraded hash: %v", err)
	}
}

// A user without a password (signed up by OIDC) costs a login the same
// verification as any other user, so its time does not tell it apart.
func TestPasswordLoginWithoutPasswordVerifies(t *testing.T) {
	ctx := context.Background()
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a, _ := db.CreateTenant(ctx, "acme", "")
	if _, err := db.CreateUser(ctx, a.ID, "oidc@example.com", "", store.RoleMember); err != nil {
		t.Fatal(err)
	}
	VerifyNothing("warm up the dummy hash")
	for _, pw := range []string{"", "anything"} {
		before := hashes.Load()
		if _, err := PasswordLogin(ctx, db, a.ID, "oidc@example.com", pw, cheap); !errors.Is(err, ErrBadCredentials) {
			t.Errorf("password %q: %v", pw, err)
		}
		if n := hashes.Load() - before; n != 1 {
			t.Errorf("password %q: %d verifications, want 1", pw, n)
		}
	}
}
