package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestClaimJobRoundRobin(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	mk := func(id string, tenant int64) {
		t.Helper()
		if err := d.CreateJob(ctx, &Job{ID: id, TenantID: tenant, Mode: ModePoll, State: StateQueued, ExpiresAt: now.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
	}
	mk("a1", a.ID)
	mk("a2", a.ID)
	mk("a3", a.ID)
	mk("b1", b.ID)
	var got []string
	for {
		j, err := d.ClaimJob(ctx, "gw1", time.Minute)
		if errors.Is(err, ErrNotFound) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if j.State != StateRunning || j.Attempts != 1 || j.StartedAt == nil {
			t.Fatalf("%+v", j)
		}
		got = append(got, j.ID)
		now = now.Add(time.Second)
	}
	if fmt.Sprint(got) != "[a1 b1 a2 a3]" {
		t.Fatalf("claimed %v", got)
	}
}

func TestJobLeases(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	a, _ := d.CreateTenant(ctx, "acme", "")
	if err := d.CreateJob(ctx, &Job{ID: "j1", TenantID: a.ID, Mode: ModePoll, State: StateQueued, ExpiresAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	j, err := d.ClaimJob(ctx, "gw1", 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.RenewJobLease(ctx, a.ID, j.ID, "gw2", time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another owner renewed: %v", err)
	}
	now = now.Add(20 * time.Second)
	if err := d.RenewJobLease(ctx, a.ID, j.ID, "gw1", 30*time.Second); err != nil {
		t.Fatal(err)
	}
	now = now.Add(25 * time.Second) // within the renewed lease
	if n, err := d.RequeueExpiredLeases(ctx); err != nil || n != 0 {
		t.Fatalf("requeued %d under a live lease: %v", n, err)
	}
	now = now.Add(10 * time.Second) // gw1 died: the lease ran out
	if n, err := d.RequeueExpiredLeases(ctx); err != nil || n != 1 {
		t.Fatalf("requeued %d, %v", n, err)
	}
	if err := d.RenewJobLease(ctx, a.ID, j.ID, "gw1", time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the lost lease was renewed: %v", err)
	}
	j, err = d.ClaimJob(ctx, "gw2", time.Minute)
	if err != nil || j.ID != "j1" || j.Attempts != 2 {
		t.Fatalf("%+v %v", j, err)
	}
	// A job finished or started the old way (no lease) is never requeued.
	if err := d.FinishJob(ctx, a.ID, j.ID, Summary{Verdict: "valid"}, "", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if n, err := d.RequeueExpiredLeases(ctx); err != nil || n != 0 {
		t.Fatalf("requeued %d finished jobs: %v", n, err)
	}
}

// Gateways claiming at once never get the same job, and none is left.
func TestClaimJobConcurrent(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	const jobs = 60
	for i := range jobs {
		tenant := a.ID
		if i%3 == 0 {
			tenant = b.ID
		}
		if err := d.CreateJob(ctx, &Job{ID: fmt.Sprintf("job%03d", i), TenantID: tenant, Mode: ModePoll, State: StateQueued, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	seen := map[string]string{}
	var wg sync.WaitGroup
	for g := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			owner := fmt.Sprintf("gw%d", g)
			for {
				j, err := d.ClaimJob(ctx, owner, time.Minute)
				if errors.Is(err, ErrNotFound) {
					return
				}
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				if prev, ok := seen[j.ID]; ok {
					t.Errorf("%s claimed by %s and %s", j.ID, prev, owner)
				}
				seen[j.ID] = owner
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(seen) != jobs {
		t.Fatalf("%d of %d jobs claimed", len(seen), jobs)
	}
}
