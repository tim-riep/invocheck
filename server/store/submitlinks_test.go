package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSubmitLinks(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0).UTC()
	d.Now = func() time.Time { return now }
	acme, _ := d.CreateTenant(ctx, "acme", "")
	beta, _ := d.CreateTenant(ctx, "beta", "")
	token, hash := NewSubmitToken()
	if !strings.HasPrefix(token, SubmitTokenPrefix) || len(token) != len(SubmitTokenPrefix)+52 || hash != ShareTokenHash(token) {
		t.Fatalf("token %q", token)
	}
	if SubmitHint(token) != token[:len(SubmitTokenPrefix)+6] {
		t.Fatalf("hint %q", SubmitHint(token))
	}
	l, err := d.CreateSubmitLink(ctx, acme.ID, "l1", "Bolt GmbH", hash, SubmitHint(token), now.Add(time.Hour), "owner@acme.test")
	if err != nil || l.Name != "Bolt GmbH" || !l.ExpiresAt.Equal(now.Add(time.Hour)) || !l.Live(now) {
		t.Fatalf("create: %+v %v", l, err)
	}
	if _, err := d.CreateSubmitLink(ctx, acme.ID, "l0", "bad\x00", "h0", "", now.Add(time.Hour), ""); !errors.Is(err, ErrBadSubmitLinkName) {
		t.Fatalf("NUL name: %v", err)
	}
	if _, err := d.OpenSubmitLink(ctx, beta.ID, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("open below beta: %v", err)
	}
	for _, bad := range []string{"", "x", token + "x", SubmitTokenPrefix, "ics_" + token[4:], token + "\x00"} {
		if _, err := d.OpenSubmitLink(ctx, acme.ID, bad); !errors.Is(err, ErrNotFound) {
			t.Fatalf("open %q: %v", bad, err)
		}
	}
	got, err := d.OpenSubmitLink(ctx, acme.ID, token)
	if err != nil || got.ID != "l1" || got.Uploads != 0 {
		t.Fatalf("open: %+v %v", got, err)
	}
	if err := d.CountSubmitUpload(ctx, acme.ID, "l1"); err != nil {
		t.Fatal(err)
	}
	if err := d.CountSubmitUpload(ctx, beta.ID, "l1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("count below beta: %v", err)
	}
	ls, err := d.SubmitLinks(ctx, acme.ID)
	if err != nil || len(ls) != 1 || ls[0].Uploads != 1 || ls[0].LastUse == nil || !ls[0].LastUse.Equal(now) || ls[0].CreatedBy != "owner@acme.test" {
		t.Fatalf("list: %+v %v", ls, err)
	}
	if ls, _ := d.SubmitLinks(ctx, beta.ID); len(ls) != 0 {
		t.Fatalf("beta's list: %v", ls)
	}
	// Expired: not opened, still listed.
	now = now.Add(time.Hour)
	if _, err := d.OpenSubmitLink(ctx, acme.ID, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("open expired: %v", err)
	}
	if ls, _ := d.SubmitLinks(ctx, acme.ID); len(ls) != 1 || ls[0].Live(now) {
		t.Fatalf("expired link listed: %v", ls)
	}
	// At most MaxSubmitLinks, expired ones counted.
	for i := 1; i < MaxSubmitLinks; i++ {
		_, h := NewSubmitToken()
		if _, err := d.CreateSubmitLink(ctx, acme.ID, fmt.Sprintf("m%d", i), "x", h, "", now.Add(time.Hour), ""); err != nil {
			t.Fatal(i, err)
		}
	}
	_, h := NewSubmitToken()
	if _, err := d.CreateSubmitLink(ctx, acme.ID, "over", "x", h, "", now.Add(time.Hour), ""); !errors.Is(err, ErrTooManySubmitLinks) {
		t.Fatalf("over the limit: %v", err)
	}
	if err := d.DeleteSubmitLink(ctx, beta.ID, "l1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete below beta: %v", err)
	}
	if err := d.DeleteSubmitLink(ctx, acme.ID, "l1"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.CreateSubmitLink(ctx, acme.ID, "again", "x", h, "", now.Add(time.Hour), ""); err != nil {
		t.Fatalf("after a delete: %v", err)
	}
}
