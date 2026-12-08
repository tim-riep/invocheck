package store

import (
	"context"
	"errors"
	"testing"
)

func TestProfiles(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	if _, err := d.Profile(ctx, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no profile: %v", err)
	}
	p := &Profile{TenantID: a.ID, CIUS: "urn:x", ForceCIUS: true, Severities: map[string]string{"BR-DE-15": "warning"},
		RulesName: "acme.sch", Rules: "<schema/>", UpdatedBy: "owner@acme.test"}
	if err := d.SetProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	got, err := d.Profile(ctx, a.ID)
	if err != nil || got.CIUS != "urn:x" || !got.ForceCIUS || got.Severities["BR-DE-15"] != "warning" || got.RulesName != "acme.sch" ||
		got.Rules != "<schema/>" || got.UpdatedBy != "owner@acme.test" || got.UpdatedAt.IsZero() || got.Empty() {
		t.Fatalf("%v %+v", err, got)
	}
	// Replaced as a whole.
	if err := d.SetProfile(ctx, &Profile{TenantID: a.ID, UpdatedBy: "x"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Profile(ctx, a.ID); got.ForceCIUS || got.Rules != "" || len(got.Severities) != 0 || !got.Empty() {
		t.Fatalf("replaced: %+v", got)
	}
	if _, err := d.Profile(ctx, b.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("another tenant's profile: %v", err)
	}
	if err := d.DeleteProfile(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Profile(ctx, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted: %v", err)
	}
	// A tenant's deletion takes its profile along.
	if err := d.SetProfile(ctx, &Profile{TenantID: b.ID, CIUS: "urn:y"}); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteTenant(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Profile(ctx, b.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("profile of a deleted tenant: %v", err)
	}
}
