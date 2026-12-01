package store

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTakeRate(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Unix(1_800_000_000, 0) // a multiple of 60 s
	d.Now = func() time.Time { return now }
	take := func(key string) (bool, time.Duration) {
		t.Helper()
		ok, retry, err := d.TakeRate(ctx, key, time.Minute, 3)
		if err != nil {
			t.Fatal(err)
		}
		return ok, retry
	}
	now = now.Add(15 * time.Second)
	for i := range 3 {
		if ok, _ := take("tenant:1"); !ok {
			t.Fatalf("request %d refused", i)
		}
	}
	if ok, retry := take("tenant:1"); ok || retry != 45*time.Second {
		t.Fatalf("fourth request: %v, retry %v", ok, retry)
	}
	if ok, _ := take("tenant:2"); !ok {
		t.Fatal("another key shares the count")
	}
	now = now.Add(45 * time.Second) // the next window
	if ok, _ := take("tenant:1"); !ok {
		t.Fatal("refused in a new window")
	}
	if ok, _, err := d.TakeRate(ctx, "tenant:1", time.Minute, 0); err != nil || !ok {
		t.Fatalf("no limit: %v %v", ok, err)
	}
	// A reset forgets the key's counts, not another's.
	if err := d.ResetRate(ctx, "tenant:1"); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if ok, _ := take("tenant:1"); !ok {
			t.Fatalf("request %d after the reset refused", i)
		}
	}
	if err := d.ResetRate(ctx, "tenant:1"); err != nil {
		t.Fatal(err)
	}
	if n, err := d.PurgeRateCounters(ctx, now); err != nil || n != 1 {
		t.Fatalf("purged %d, %v", n, err)
	}
}

// Requests through several gateways at once: exactly the limit passes.
func TestTakeRateConcurrent(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Unix(1_800_000_000, 0)
	d.Now = func() time.Time { return now } // all in one window
	var passed atomic.Int64
	var wg sync.WaitGroup
	for range 30 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, _, err := d.TakeRate(ctx, "key:9", time.Hour, 10)
			if err != nil {
				t.Error(err)
			}
			if ok {
				passed.Add(1)
			}
		}()
	}
	wg.Wait()
	if passed.Load() != 10 {
		t.Fatalf("%d of 30 passed a limit of 10", passed.Load())
	}
}
