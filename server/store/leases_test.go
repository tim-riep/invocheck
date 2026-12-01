package store

import (
	"context"
	"testing"
	"time"
)

func TestLeaderLeases(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Unix(1_800_000_000, 0)
	d.Now = func() time.Time { return now }
	hold := func(holder string) (int64, bool) {
		t.Helper()
		f, ok, err := d.HoldLease(ctx, "sweep", holder, 30*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return f, ok
	}
	if f, ok := hold("a"); !ok || f != 1 {
		t.Fatalf("a takes a free lease: %d %v", f, ok)
	}
	if _, ok := hold("b"); ok {
		t.Fatal("b took a's lease before it ran out")
	}
	now = now.Add(20 * time.Second)
	if f, ok := hold("a"); !ok || f != 1 {
		t.Fatalf("a renews: %d %v", f, ok)
	}
	now = now.Add(29 * time.Second)
	if _, ok := hold("b"); ok {
		t.Fatal("b took the renewed lease")
	}
	now = now.Add(time.Second) // a's renewal runs out
	if f, ok := hold("b"); !ok || f != 2 {
		t.Fatalf("b takes the lease that ran out: %d %v", f, ok)
	}
	if _, ok := hold("a"); ok {
		t.Fatal("a got its lease back from b")
	}
	// Released, it is free at once; another name is another lease.
	if err := d.ReleaseLease(ctx, "sweep", "a"); err != nil { // not a's: no change
		t.Fatal(err)
	}
	if _, ok := hold("a"); ok {
		t.Fatal("a released b's lease")
	}
	if err := d.ReleaseLease(ctx, "sweep", "b"); err != nil {
		t.Fatal(err)
	}
	if f, ok := hold("a"); !ok || f != 3 {
		t.Fatalf("a takes the released lease: %d %v", f, ok)
	}
	if f, ok, err := d.HoldLease(ctx, "other", "b", time.Minute); err != nil || !ok || f != 1 {
		t.Fatalf("another lease: %d %v %v", f, ok, err)
	}
	ls, err := d.Leases(ctx)
	if err != nil || len(ls) != 2 || ls[0].Name != "other" || ls[1].Holder != "a" || ls[1].Fence != 3 || !ls[1].Until.Equal(now.Add(30*time.Second).UTC()) {
		t.Fatalf("%+v %v", ls, err)
	}
	// A dropped lease is gone, only by its holder.
	if err := d.DropLease(ctx, "other", "a"); err != nil {
		t.Fatal(err)
	}
	if ls, _ := d.Leases(ctx); len(ls) != 2 {
		t.Fatalf("a dropped b's lease: %+v", ls)
	}
	if err := d.DropLease(ctx, "other", "b"); err != nil {
		t.Fatal(err)
	}
	if ls, _ := d.Leases(ctx); len(ls) != 1 || ls[0].Name != "sweep" {
		t.Fatalf("after the drop: %+v", ls)
	}
}

// Two processes asking at once: exactly one holds the lease.
func TestLeaderLeaseRace(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	const n = 8
	held := make(chan bool, n)
	for i := range n {
		go func() {
			_, ok, err := d.HoldLease(ctx, "race", string(rune('a'+i)), time.Minute)
			if err != nil {
				t.Error(err)
			}
			held <- ok
		}()
	}
	got := 0
	for range n {
		if <-held {
			got++
		}
	}
	if got != 1 {
		t.Fatalf("%d holders", got)
	}
}
