package store

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Two gateways share a tenant's slots; a dead gateway's slots run out; a
// regular hold corrects the count.
func TestCheckSlots(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	a, _ := d.CreateTenant(ctx, "acme", "")
	take := func(holder string) bool {
		t.Helper()
		ok, err := d.TakeSlot(ctx, a.ID, holder, 3, 30*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !take("gw1") || !take("gw2") || !take("gw1") {
		t.Fatal("a free slot was refused")
	}
	if take("gw2") {
		t.Fatal("a fourth slot was taken")
	}
	if err := d.GiveSlot(ctx, a.ID, "gw1"); err != nil {
		t.Fatal(err)
	}
	if !take("gw2") {
		t.Fatal("a given slot was not free")
	}
	if n, _ := d.Slots(ctx, a.ID); n != 3 {
		t.Fatalf("%d slots, want 3", n)
	}
	// gw2 died (its two slots are not renewed); gw1 renews its one.
	now = now.Add(20 * time.Second)
	if err := d.HoldSlots(ctx, "gw1", map[int64]int{a.ID: 1}, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	now = now.Add(15 * time.Second)
	if n, _ := d.Slots(ctx, a.ID); n != 1 {
		t.Fatalf("%d slots after gw2 died, want 1", n)
	}
	if !take("gw1") || !take("gw1") || take("gw1") {
		t.Fatal("the dead gateway's slots did not run out")
	}
	// A hold sets the count (a failed give is corrected); limit 0 allows.
	if err := d.HoldSlots(ctx, "gw1", map[int64]int{}, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if n, _ := d.Slots(ctx, a.ID); n != 0 {
		t.Fatalf("%d slots after gw1 gave all up", n)
	}
	if ok, err := d.TakeSlot(ctx, a.ID, "gw1", 0, time.Second); !ok || err != nil {
		t.Fatalf("no limit: %v %v", ok, err)
	}
}

// Gateways taking a tenant's slots at once take no more than its limit.
func TestCheckSlotsConcurrent(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	var taken atomic.Int32
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 4 {
				ok, err := d.TakeSlot(ctx, a.ID, string(rune('a'+i)), 5, time.Minute)
				if err != nil {
					t.Error(err)
					return
				}
				if ok {
					taken.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if n := taken.Load(); n != 5 {
		t.Fatalf("%d slots taken, want 5", n)
	}
}
