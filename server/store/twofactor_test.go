package store

import (
	"context"
	"testing"
	"time"
)

func TestTwoFactor(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	u, _ := d.CreateUser(ctx, a.ID, "u@acme.test", "hash", RoleMember)
	if u.TwoFactor {
		t.Fatal("a new user has a second factor")
	}
	for _, id := range []string{"s1", "s2"} {
		if err := d.CreateSession(ctx, &Session{ID: id, TenantID: a.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *u}, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	// No login waits for a code without a second factor.
	if err := d.StartChallenge(ctx, a.ID, u.ID, "hash", "ch", time.Now().Add(time.Minute)); err != ErrNotFound {
		t.Fatalf("a challenge without a second factor: %v", err)
	}
	if err := d.SetTOTPNew(ctx, b.ID, u.ID, "SECRET"); err != ErrNotFound {
		t.Fatalf("beta set up acme's user: %v", err)
	}
	if err := d.SetTOTPNew(ctx, a.ID, u.ID, "SECRET"); err != nil {
		t.Fatal(err)
	}
	if err := d.EnableTOTP(ctx, a.ID, u.ID, "OTHER", 5, nil, "s1"); err != ErrNotFound {
		t.Fatalf("enabled a secret not being set up: %v", err)
	}
	if err := d.EnableTOTP(ctx, a.ID, u.ID, "SECRET", 5, []string{"h1", "h2"}, "s1"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SessionByID(ctx, "s2"); err != ErrNotFound {
		t.Error("the other session lived on after the second factor was turned on")
	}
	if _, err := d.SessionByID(ctx, "s1"); err != nil {
		t.Error("the session that turned it on ended")
	}
	f, err := d.TwoFactorOf(ctx, a.ID, u.ID)
	if err != nil || f.Secret != "SECRET" || f.New != "" || f.Step != 5 || len(f.Codes) != 2 {
		t.Fatalf("after enabling: %+v %v", f, err)
	}
	if got, _ := d.User(ctx, a.ID, u.ID); !got.TwoFactor {
		t.Fatal("User does not say the second factor is on")
	}

	// A login: the password's hash must still be the user's.
	until := time.Now().Add(time.Minute)
	if err := d.StartChallenge(ctx, a.ID, u.ID, "old", "ch", until); err != ErrNotFound {
		t.Fatalf("a challenge for another password: %v", err)
	}
	if err := d.StartChallenge(ctx, a.ID, u.ID, "hash", "ch", until); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.ChallengeUser(ctx, b.ID, "ch"); err != ErrNotFound {
		t.Fatalf("beta found acme's challenge: %v", err)
	}
	cu, cf, err := d.ChallengeUser(ctx, a.ID, "ch")
	if err != nil || cu.ID != u.ID || cf.Secret != "SECRET" {
		t.Fatalf("ChallengeUser: %+v %+v %v", cu, cf, err)
	}
	// A used step is refused, a later one passes once.
	if err := d.PassChallenge(ctx, a.ID, u.ID, "ch", 5, ""); err != ErrNotFound {
		t.Fatalf("a used step passed: %v", err)
	}
	if err := d.PassChallenge(ctx, a.ID, u.ID, "ch", 6, ""); err != nil {
		t.Fatal(err)
	}
	if err := d.PassChallenge(ctx, a.ID, u.ID, "ch", 7, ""); err != ErrNotFound {
		t.Fatalf("a challenge passed twice: %v", err)
	}
	// A recovery code is used up.
	d.StartChallenge(ctx, a.ID, u.ID, "hash", "ch2", until)
	if err := d.PassChallenge(ctx, a.ID, u.ID, "ch2", 0, "nope"); err != ErrNotFound {
		t.Fatalf("an unknown recovery code passed: %v", err)
	}
	if err := d.PassChallenge(ctx, a.ID, u.ID, "ch2", 0, "h1"); err != nil {
		t.Fatal(err)
	}
	d.StartChallenge(ctx, a.ID, u.ID, "hash", "ch3", until)
	if err := d.PassChallenge(ctx, a.ID, u.ID, "ch3", 0, "h1"); err != ErrNotFound {
		t.Fatalf("a recovery code was used twice: %v", err)
	}
	if f, _ := d.TwoFactorOf(ctx, a.ID, u.ID); f.Step != 6 || len(f.Codes) != 1 || f.Codes[0] != "h2" {
		t.Fatalf("after the logins: %+v", f)
	}
	// An expired challenge is none.
	d.StartChallenge(ctx, a.ID, u.ID, "hash", "old", time.Now().Add(-time.Second))
	if _, _, err := d.ChallengeUser(ctx, a.ID, "old"); err != ErrNotFound {
		t.Fatalf("an expired challenge: %v", err)
	}
	if err := d.UseTOTPStep(ctx, a.ID, u.ID, 6); err != ErrNotFound {
		t.Fatalf("a used step again: %v", err)
	}
	if err := d.UseTOTPStep(ctx, a.ID, u.ID, 9); err != nil {
		t.Fatal(err)
	}

	// An owner resets it; the user's sessions end.
	o, _ := d.CreateUser(ctx, a.ID, "o@acme.test", "x", RoleOwner)
	d.CreateSession(ctx, &Session{ID: "os", TenantID: a.ID, CSRFToken: "c", ExpiresAt: time.Now().Add(time.Hour), User: *o}, "", "")
	if err := d.ResetTOTPBy(ctx, a.ID, u.ID, Actor{UserID: o.ID, Session: "gone"}); err != ErrActorGone {
		t.Fatalf("a reset by an ended session: %v", err)
	}
	if err := d.ResetTOTPBy(ctx, a.ID, u.ID, Actor{UserID: o.ID, Session: "os"}); err != nil {
		t.Fatal(err)
	}
	if f, _ := d.TwoFactorOf(ctx, a.ID, u.ID); f.Secret != "" || len(f.Codes) != 0 {
		t.Fatalf("after the reset: %+v", f)
	}
	if _, err := d.SessionByID(ctx, "s1"); err != ErrNotFound {
		t.Error("the user's session lived on after the reset")
	}
	if _, err := d.SessionByID(ctx, "os"); err != nil {
		t.Error("the owner's session ended")
	}
}

// A login pending for its code ends when the user's password is set anew
// or the user is disabled: the old password, perhaps a stolen one, must
// not finish it (review BS1).
func TestChallengeEndsWithPasswordOrDisable(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	u, _ := d.CreateUser(ctx, a.ID, "u@acme.test", "hash", RoleMember)
	if err := d.SetTOTPNew(ctx, a.ID, u.ID, "SECRET"); err != nil {
		t.Fatal(err)
	}
	if err := d.EnableTOTP(ctx, a.ID, u.ID, "SECRET", 5, nil, ""); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Minute)
	for _, end := range []struct {
		name string
		fn   func() error
	}{
		{"new password", func() error { return d.ResetPassword(ctx, a.ID, u.ID, "hash", "") }},
		{"disabled", func() error { return d.SetUserEnabled(ctx, a.ID, u.ID, false) }},
	} {
		if err := d.SetUserEnabled(ctx, a.ID, u.ID, true); err != nil {
			t.Fatal(err)
		}
		if err := d.StartChallenge(ctx, a.ID, u.ID, "hash", "ch", until); err != nil {
			t.Fatal(err)
		}
		if err := end.fn(); err != nil {
			t.Fatal(err)
		}
		if err := d.SetUserEnabled(ctx, a.ID, u.ID, true); err != nil {
			t.Fatal(err)
		}
		if _, _, err := d.ChallengeUser(ctx, a.ID, "ch"); err != ErrNotFound {
			t.Errorf("%s: the pending login lived on: %v", end.name, err)
		}
	}
}
