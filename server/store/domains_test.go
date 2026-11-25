package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestTenantDomains(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	if err := d.AddTenantDomain(ctx, "acme.test", a.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.AddTenantDomain(ctx, "acme.test", b.ID); !errors.Is(err, ErrConflict) {
		t.Errorf("second mapping of a domain: %v", err)
	}
	if err := d.AddTenantDomain(ctx, "beta.test", b.ID); err != nil {
		t.Fatal(err)
	}
	ms, err := d.TenantDomains(ctx)
	if err != nil || len(ms) != 2 || ms[0].Domain != "acme.test" || ms[0].Slug != "acme" || ms[1].TenantID != b.ID {
		t.Fatalf("%v %+v", err, ms)
	}
	got, err := d.TenantByDomain(ctx, "beta.test")
	if err != nil || got.ID != b.ID {
		t.Errorf("by domain: %v %+v", err, got)
	}
	if _, err := d.TenantByDomain(ctx, "gamma.test"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown domain: %v", err)
	}
	if id, err := d.DeleteTenantDomain(ctx, "acme.test"); err != nil || id != a.ID {
		t.Fatalf("delete: %d %v", id, err)
	}
	if _, err := d.DeleteTenantDomain(ctx, "acme.test"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
	if ms, _ := d.TenantDomains(ctx); len(ms) != 1 {
		t.Errorf("after delete: %+v", ms)
	}
}

func TestUpdateTenantAdmin(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	if err := d.SetTenantBufferTTL(ctx, a.ID, 48*time.Hour); err != nil {
		t.Fatal(err)
	}
	set := TenantAdmin{Name: "Acme AG", Enabled: false, PasswordLoginOff: true, OIDCAllowed: true,
		BufferTTLMax: 72 * time.Hour, RetentionDays: 30, BlobProvider: "fs"}
	if err := d.UpdateTenantAdmin(ctx, a.ID, set); err != nil {
		t.Fatal(err)
	}
	got, _ := d.Tenant(ctx, a.ID)
	if got.Name != "Acme AG" || got.Enabled || !got.Settings.PasswordLoginOff || !got.Settings.OIDCAllowed ||
		got.Settings.BufferTTLMax != 72*time.Hour || got.RetentionDays != 30 || got.BlobProvider != "fs" {
		t.Errorf("%+v", got)
	}
	if got.Settings.BufferTTL != 48*time.Hour {
		t.Errorf("the tenant's own TTL is lost: %+v", got.Settings)
	}
	set = TenantAdmin{Name: "Acme", Enabled: true}
	if err := d.UpdateTenantAdmin(ctx, a.ID, set); err != nil {
		t.Fatal(err)
	}
	got, _ = d.Tenant(ctx, a.ID)
	if !got.Enabled || got.Settings.PasswordLoginOff || got.Settings.OIDCAllowed || got.Settings.BufferTTLMax != 0 || got.RetentionDays != 0 {
		t.Errorf("%+v", got)
	}
	if err := d.UpdateTenantAdmin(ctx, 999, set); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id: %v", err)
	}
}
