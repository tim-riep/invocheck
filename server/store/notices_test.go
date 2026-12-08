package store

import (
	"context"
	"reflect"
	"testing"
)

func TestNotices(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	tn, err := d.CreateTenant(ctx, "acme", "Acme")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetTenantNotify(ctx, tn.ID, NotifyAddresses, []string{"ops@acme.example", "it@acme.example"}); err != nil {
		t.Fatal(err)
	}
	got, err := d.Tenant(ctx, tn.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Settings.Notify != NotifyAddresses || !reflect.DeepEqual(got.Settings.NotifyTo, []string{"ops@acme.example", "it@acme.example"}) {
		t.Fatalf("settings %+v", got.Settings)
	}
	if err := d.SetTenantNotify(ctx, tn.ID, NotifyOwners, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ = d.Tenant(ctx, tn.ID); got.Settings.Notify != "" || got.Settings.NotifyTo != nil {
		t.Fatalf("settings after reset %+v", got.Settings)
	}
	if err := d.SetTenantNotify(ctx, 999, NotifyOff, nil); err == nil {
		t.Fatal("unknown tenant accepted")
	}

	if err := d.AddNotices(ctx, tn.ID, []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if err := d.AddNotices(ctx, tn.ID, []string{"b", "c"}); err != nil {
		t.Fatal(err)
	}
	other, _ := d.CreateTenant(ctx, "other", "Other")
	if err := d.AddNotices(ctx, other.ID, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if err := d.DropNotices(ctx, tn.ID, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	n, err := d.Notices(ctx, tn.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(n, map[string]bool{"b": true, "c": true}) {
		t.Fatalf("notices %v", n)
	}
	if n, _ := d.Notices(ctx, other.ID); !n["a"] || len(n) != 1 {
		t.Fatalf("other tenant's notices %v", n)
	}
	if err := d.DeleteTenant(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := d.Notices(ctx, other.ID); len(n) != 0 {
		t.Fatalf("notices of a deleted tenant %v", n)
	}
}
