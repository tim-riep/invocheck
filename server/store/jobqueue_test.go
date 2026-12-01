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
		j, err := d.ClaimJob(ctx, "gw1", time.Minute, nil)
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
	j, err := d.ClaimJob(ctx, "gw1", 30*time.Second, nil)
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
	j, err = d.ClaimJob(ctx, "gw2", time.Minute, nil)
	if err != nil || j.ID != "j1" || j.Attempts != 2 {
		t.Fatalf("%+v %v", j, err)
	}
	// A job finished or started the old way (no lease) is never requeued.
	if err := d.FinishJob(ctx, a.ID, j.ID, "gw2", Summary{Verdict: "valid"}, "", now.Add(time.Hour)); err != nil {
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
				j, err := d.ClaimJob(ctx, owner, time.Minute, nil)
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

// A tenant passed over by accept leaves its jobs queued for the next
// claim; a job requeued to wait is not claimed before its time, unless
// it is made ready; a tenant whose queue ran empty waits behind the
// tenants already waiting.
func TestClaimJobAcceptAndWait(t *testing.T) {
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
	}
	mk("a1", a.ID)
	mk("b1", b.ID)
	notA := func(id int64) bool { return id != a.ID }
	j, err := d.ClaimJob(ctx, "gw1", time.Minute, notA)
	if err != nil || j.ID != "b1" {
		t.Fatalf("%+v %v", j, err)
	}
	if _, err := d.ClaimJob(ctx, "gw1", time.Minute, notA); !errors.Is(err, ErrNotFound) {
		t.Fatalf("claimed a passed-over tenant's job: %v", err)
	}
	// b1 finds no worker and waits ten seconds.
	if err := d.RequeueJob(ctx, b.ID, "b1", "", false, now.Add(10*time.Second)); err != nil {
		t.Fatal(err)
	}
	if n, err := d.QueuedCount(ctx, 0); err != nil || n != 2 {
		t.Fatalf("queued %d, %v", n, err)
	}
	if n, err := d.QueuedCount(ctx, b.ID); err != nil || n != 1 {
		t.Fatalf("queued of beta %d, %v", n, err)
	}
	if _, err := d.ClaimJob(ctx, "gw1", time.Minute, notA); !errors.Is(err, ErrNotFound) {
		t.Fatalf("claimed a waiting job: %v", err)
	}
	now = now.Add(10 * time.Second)
	if j, err := d.ClaimJob(ctx, "gw1", time.Minute, notA); err != nil || j.ID != "b1" || j.Attempts != 1 {
		t.Fatalf("%+v %v", j, err)
	}
	if err := d.RequeueJob(ctx, b.ID, "b1", "", true, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := d.ReadyJob(ctx, b.ID, "b1"); err != nil {
		t.Fatal(err)
	}
	if j, err := d.ClaimJob(ctx, "gw1", time.Minute, notA); err != nil || j.ID != "b1" || j.Attempts != 2 {
		t.Fatalf("%+v %v", j, err)
	}
	// acme waited since a1; beta's queue ran empty and its new job waits
	// behind acme's although beta's last claim is older than nothing.
	mk("b2", b.ID)
	mk("a2", a.ID)
	var got []string
	for {
		j, err := d.ClaimJob(ctx, "gw1", time.Minute, nil)
		if errors.Is(err, ErrNotFound) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, j.ID)
	}
	if fmt.Sprint(got) != "[a1 b2 a2]" {
		t.Fatalf("claimed %v", got)
	}
	// A single node's start queues the running jobs again.
	if n, err := d.RequeueAllJobs(ctx); err != nil || n != 4 {
		t.Fatalf("requeued to %d queued, %v", n, err)
	}
}

// A gateway whose lease ran out cannot record the job's end or queue it
// again once another gateway took it: the end is recorded once, by the
// holder of the lease.
func TestJobEndFencedByLease(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	a, _ := d.CreateTenant(ctx, "acme", "")
	if err := d.CreateJob(ctx, &Job{ID: "j1", TenantID: a.ID, Mode: ModePoll, State: StateQueued, ExpiresAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ClaimJob(ctx, "gw1", 30*time.Second, nil); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute) // gw1 stalled: its lease ran out
	if n, err := d.RequeueExpiredLeases(ctx); err != nil || n != 1 {
		t.Fatalf("requeued %d, %v", n, err)
	}
	// Queued again, not yet claimed: gw1 may not finish it either.
	if err := d.FinishJob(ctx, a.ID, "j1", "gw1", Summary{Verdict: "valid"}, "", now.Add(time.Hour)); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("finish of a requeued job: %v", err)
	}
	if _, err := d.ClaimJob(ctx, "gw2", 30*time.Second, nil); err != nil {
		t.Fatal(err)
	}
	if err := d.FinishJob(ctx, a.ID, "j1", "gw1", Summary{Verdict: "invalid"}, "", now.Add(time.Hour)); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("finish by the old holder: %v", err)
	}
	if err := d.RequeueJob(ctx, a.ID, "j1", "gw1", true, time.Time{}); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("requeue by the old holder: %v", err)
	}
	if err := d.FinishJob(ctx, a.ID, "j1", "gw2", Summary{Verdict: "valid"}, "", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := d.FinishJob(ctx, a.ID, "j1", "gw1", Summary{Verdict: "invalid"}, "", now.Add(time.Hour)); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("finish of a done job by the old holder: %v", err)
	}
	j, err := d.Job(ctx, a.ID, "j1")
	if err != nil || j.State != StateDone || j.Summary.Verdict != "valid" || j.Attempts != 2 {
		t.Fatalf("%+v %v", j, err)
	}
	if err := d.DeleteJob(ctx, a.ID, "j1"); err != nil {
		t.Fatal(err)
	}
	if err := d.FinishJob(ctx, a.ID, "j1", "gw2", Summary{}, "x", now.Add(time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("finish of a deleted job: %v", err)
	}
}

// A claim stays quick when the tenants keep many finished jobs: the
// order of the tenants once read every finished job of a tenant for each
// queued job, about a second a claim with 40 000 jobs kept and 200
// queued, while the claim held the database's write lock.
func TestClaimJobManyFinished(t *testing.T) {
	if testing.Short() {
		t.Skip("seeds 40 000 jobs")
	}
	ctx := context.Background()
	d := open(t)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	d.Now = func() time.Time { return now }
	a, _ := d.CreateTenant(ctx, "acme", "")
	b, _ := d.CreateTenant(ctx, "beta", "")
	err := d.tx(ctx, func(tx *dbTx) error {
		for i := 0; i < 40000; i += 500 {
			q := `INSERT INTO jobs (id, tenant_id, mode, state, created_at, expires_at, turn) VALUES `
			var args []any
			for k := i; k < i+500; k++ {
				if k > i {
					q += ", "
				}
				q += "(?, ?, 'poll', ?, ?, ?, ?)"
				state, tenant := StateDone, a.ID
				if k%200 == 0 {
					state = StateQueued
				}
				if k%2 == 1 {
					tenant = b.ID
				}
				args = append(args, fmt.Sprintf("j%05d", k), tenant, state, now.Unix(), now.Add(time.Hour).Unix(), int64(k+1))
			}
			if _, err := tx.ExecContext(ctx, q, args...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	for range 10 {
		if _, err := d.ClaimJob(ctx, "gw1", time.Minute, nil); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("10 claims took %v", took)
	}
}

// TestTurnOnDatabaseClock checks that a job's turn, which the round robin
// compares across the gateways, is taken on the database server's clock
// (the process's clock corrected by ClockOffset), as the leases are: the
// turns of a gateway whose clock ran ahead put the tenants it claimed
// behind every other tenant for as long as it ran ahead.
func TestTurnOnDatabaseClock(t *testing.T) {
	ctx := context.Background()
	d := open(t)
	a, _ := d.CreateTenant(ctx, "acme", "")
	// This process's clock runs an hour ahead of the database server's.
	// (On PostgreSQL the offset measured at the open is replaced; the
	// next measurement is a minute away.)
	if d.clock == nil {
		d.clock = &dbClock{stop: make(chan struct{})}
	}
	d.clock.off.Store(int64(-time.Hour))
	turn := func(id string) time.Time {
		t.Helper()
		var n int64
		if err := d.sql.QueryRowContext(ctx, `SELECT turn FROM jobs WHERE id = ?`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return time.Unix(0, n)
	}
	near := func(what string, got time.Time) {
		t.Helper()
		want := time.Now().Add(-time.Hour)
		if d := got.Sub(want); d < -time.Minute || d > time.Minute {
			t.Errorf("%s: turn %v, want about %v (the database's clock)", what, got, want)
		}
	}
	if err := d.CreateJob(ctx, &Job{ID: "a1", TenantID: a.ID, Mode: ModePoll, State: StateQueued, ExpiresAt: d.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	near("created", turn("a1"))
	if _, err := d.ClaimJob(ctx, "gw1", time.Minute, nil); err != nil {
		t.Fatal(err)
	}
	near("claimed", turn("a1"))
}
