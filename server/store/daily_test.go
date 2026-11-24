package store

import (
	"context"
	"testing"
	"time"
)

func TestDailyQuota(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	now := time.Date(2026, 3, 1, 23, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	tn, err := d.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		ok, err := d.TakeDailyCheck(ctx, tn.ID, 3)
		if err != nil || !ok {
			t.Fatalf("check %d: %v %v", i, ok, err)
		}
	}
	if ok, err := d.TakeDailyCheck(ctx, tn.ID, 3); err != nil || ok {
		t.Fatalf("over the quota: %v %v", ok, err)
	}
	if err := d.RefundDailyCheck(ctx, tn.ID); err != nil {
		t.Fatal(err)
	}
	if ok, _ := d.TakeDailyCheck(ctx, tn.ID, 3); !ok {
		t.Fatal("refunded check not available")
	}
	if ok, _ := d.TakeDailyCheck(ctx, tn.ID, 0); !ok {
		t.Fatal("no quota refused")
	}
	if n, _ := d.DailyChecks(ctx, tn.ID); n != 4 {
		t.Fatalf("today: %d, want 4", n)
	}
	now = now.Add(2 * time.Hour) // the next day
	if n, _ := d.DailyChecks(ctx, tn.ID); n != 0 {
		t.Fatalf("next day: %d", n)
	}
	if ok, _ := d.TakeDailyCheck(ctx, tn.ID, 3); !ok {
		t.Fatal("new day refused")
	}
	// A job accepted yesterday and failed today is refunded from
	// yesterday's count, not from today's.
	if err := d.RefundDailyCheckOn(ctx, tn.ID, now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, _ := d.DailyChecks(ctx, tn.ID); n != 1 {
		t.Fatalf("today after a refund of yesterday: %d, want 1", n)
	}
	var y int
	if err := d.sql.QueryRowContext(ctx, `SELECT checks FROM tenant_daily WHERE tenant_id = ? AND day = ?`, tn.ID, Day(now.Add(-2*time.Hour))).Scan(&y); err != nil || y != 3 {
		t.Fatalf("yesterday after the refund: %d %v, want 3", y, err)
	}
	if n, err := d.PurgeDailyBefore(ctx, now); err != nil || n != 1 {
		t.Fatalf("purge: %d %v", n, err)
	}
}

func TestTenantLimits(t *testing.T) {
	d := open(t)
	ctx := context.Background()
	tn, _ := d.CreateTenant(ctx, "acme", "")
	if err := d.SetTenantCallbackHosts(ctx, tn.ID, []string{"a.example"}); err != nil {
		t.Fatal(err)
	}
	l := Limits{Concurrent: 2, PerMinute: 60, MaxUpload: 1 << 20, DailyQuota: 1000}
	if err := d.SetTenantLimits(ctx, tn.ID, l); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateTenantAdmin(ctx, tn.ID, TenantAdmin{Name: "Acme", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	got, _ := d.Tenant(ctx, tn.ID)
	if got.Settings.Limits != l || len(got.Settings.CallbackHosts) != 1 {
		t.Fatalf("settings: %+v", got.Settings)
	}
	if err := d.SetTenantLimits(ctx, tn.ID, Limits{}); err != nil {
		t.Fatal(err)
	}
	got, _ = d.Tenant(ctx, tn.ID)
	if got.Settings.Limits != (Limits{}) {
		t.Fatalf("limits not removed: %+v", got.Settings.Limits)
	}
}
