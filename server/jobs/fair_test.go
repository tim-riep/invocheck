package jobs

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/store"
)

// slots is a fake Options.Slots: at most max checks of a tenant at once.
type slots struct {
	mu      sync.Mutex
	max     map[int64]int
	running map[int64]int
	peak    map[int64]int
}

func (s *slots) Acquire(id int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.max[id]; m > 0 && s.running[id] >= m {
		return false
	}
	s.running[id]++
	s.peak[id] = max(s.peak[id], s.running[id])
	return true
}

func (s *slots) Release(id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.running[id]--
}

// A tenant with a long backlog does not starve another: with one runner,
// the quiet tenant's jobs submitted after twenty of the noisy tenant's
// are checked among the next ones, not after the backlog.
func TestFairBetweenTenants(t *testing.T) {
	ctx := context.Background()
	db, noisy, dir := setup(t)
	quiet, err := db.CreateTenant(ctx, "quiet", "")
	if err != nil {
		t.Fatal(err)
	}
	w := &fake{block: make(chan struct{})}
	m := New(Options{DB: db, Worker: w, Dir: dir, Runners: 1, Queue: 100, CheckTimeout: time.Minute,
		MaxAttempts: 1, TTL: time.Hour, KeepExpired: time.Hour})
	rctx, stop := context.WithCancel(ctx)
	defer func() { stop(); m.Stop(time.Second) }()
	if err := m.Start(rctx); err != nil {
		t.Fatal(err)
	}
	tenantOf := map[string]string{}
	submit := func(tn *store.Tenant) *store.Job {
		j, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
		if err != nil {
			t.Fatal(err)
		}
		tenantOf[j.ID] = tn.Slug
		return j
	}
	first := submit(noisy)
	waitState(t, db, noisy.ID, first.ID, store.StateRunning) // the runner is busy
	for range 20 {
		submit(noisy)
	}
	q1, q2 := submit(quiet), submit(quiet)
	close(w.block)
	waitState(t, db, quiet.ID, q2.ID, store.StateDone)
	waitState(t, db, quiet.ID, q1.ID, store.StateDone)
	w.mu.Lock()
	order := make([]string, len(w.ids))
	for i, id := range w.ids {
		order[i] = tenantOf[id]
	}
	w.mu.Unlock()
	// The busy job, then the tenants in turn: noisy, quiet, noisy, quiet.
	want := []string{"acme", "acme", "quiet", "acme", "quiet"}
	if len(order) < len(want) {
		t.Fatalf("order %v", order)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order of the checks %v, want it to start with %v", order, want)
		}
	}
}

// A tenant at its limit of checks at once is passed over: the other
// tenant's job runs on a free runner while the noisy tenant's backlog
// waits, and the noisy tenant never runs more checks than its limit.
func TestTenantSlots(t *testing.T) {
	ctx := context.Background()
	db, noisy, dir := setup(t)
	quiet, _ := db.CreateTenant(ctx, "quiet", "")
	w := &fake{block: make(chan struct{})}
	sl := &slots{max: map[int64]int{noisy.ID: 2}, running: map[int64]int{}, peak: map[int64]int{}}
	m := New(Options{DB: db, Worker: w, Dir: dir, Runners: 4, Queue: 100, CheckTimeout: time.Minute,
		MaxAttempts: 1, TTL: time.Hour, KeepExpired: time.Hour, Slots: sl})
	rctx, stop := context.WithCancel(ctx)
	defer func() { stop(); m.Stop(time.Second) }()
	if err := m.Start(rctx); err != nil {
		t.Fatal(err)
	}
	var noisyJobs []*store.Job
	for range 10 {
		j, err := m.Submit(ctx, Submission{TenantID: noisy.ID, TenantSlug: noisy.Slug, Data: []byte("<x/>")})
		if err != nil {
			t.Fatal(err)
		}
		noisyJobs = append(noisyJobs, j)
	}
	q, err := m.Submit(ctx, Submission{TenantID: quiet.ID, TenantSlug: quiet.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	// The quiet job runs although the noisy tenant has eight waiting
	// and two runners are idle for want of its slots.
	waitState(t, db, quiet.ID, q.ID, store.StateRunning)
	time.Sleep(50 * time.Millisecond)
	if n := w.calls.Load(); n != 3 {
		t.Fatalf("%d checks running, want 2 of the noisy tenant and 1 of the quiet", n)
	}
	if d := m.TenantDepth(noisy.ID); d != 8 {
		t.Fatalf("noisy tenant's depth %d, want 8", d)
	}
	close(w.block)
	for _, j := range noisyJobs {
		waitState(t, db, noisy.ID, j.ID, store.StateDone)
	}
	// A runner gives the slot back after it recorded the job's end: the
	// last slots may still be held for a moment after the state is done.
	deadline := time.Now().Add(5 * time.Second)
	for {
		sl.mu.Lock()
		peak, idle := sl.peak[noisy.ID], sl.running[noisy.ID] == 0 && sl.running[quiet.ID] == 0
		if peak != 2 || idle || time.Now().After(deadline) {
			defer sl.mu.Unlock()
			if peak != 2 || !idle {
				t.Fatalf("peak %v, running %v", sl.peak, sl.running)
			}
			break
		}
		sl.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
}

// gated slots refuse every slot until open is set, and tell nobody when
// it is.
type gated struct{ open atomic.Bool }

func (g *gated) Acquire(int64) bool { return g.open.Load() }
func (g *gated) Release(int64)      {}

// Slots that do not wake the manager when they free up are looked at
// again after SlotPoll.
func TestSlotPoll(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	sl := &gated{}
	m := New(Options{DB: db, Worker: &fake{}, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 1, TTL: time.Hour, KeepExpired: time.Hour, Slots: sl})
	rctx, stop := context.WithCancel(ctx)
	defer func() { stop(); m.Stop(time.Second) }()
	if err := m.Start(rctx); err != nil {
		t.Fatal(err)
	}
	j, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if got, _ := db.Job(ctx, tn.ID, j.ID); got.State != store.StateQueued {
		t.Fatalf("job without a slot: %s", got.State)
	}
	sl.open.Store(true)
	waitState(t, db, tn.ID, j.ID, store.StateDone)
}

// failing answers every check with an error: err, or a deadline.
type failing struct{ err error }

func (f failing) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	return nil, f.err
}

// refunds records the calls of Options.Refund.
type refunds struct {
	mu    sync.Mutex
	calls []time.Time
}

func (r *refunds) refund(_ context.Context, _ int64, at time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, at)
}

// wait waits up to five seconds for n refunds: the refund follows the
// job's end in the table, so a test that saw the end may be early.
func (r *refunds) wait(n int) int {
	for range 500 {
		if r.n() >= n {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return r.n()
}

func (r *refunds) n() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

// A job the server failed to check is refunded with the time it was
// accepted; one whose check took too long is not; neither is a job done.
func TestRefundFailedJobs(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name   string
		w      checker.Worker
		state  string
		refund bool
	}{
		{"done", &fake{}, store.StateDone, false},
		{"internal error", failing{errors.New("boom")}, store.StateFailed, true},
		{"too long", failing{context.DeadlineExceeded}, store.StateFailed, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			db, tn, dir := setup(t)
			rf := &refunds{}
			m := New(Options{DB: db, Worker: c.w, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
				MaxAttempts: 1, TTL: time.Hour, KeepExpired: time.Hour, Refund: rf.refund})
			rctx, stop := context.WithCancel(ctx)
			defer func() { stop(); m.Stop(time.Second) }()
			if err := m.Start(rctx); err != nil {
				t.Fatal(err)
			}
			j, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
			if err != nil {
				t.Fatal(err)
			}
			waitState(t, db, tn.ID, j.ID, c.state)
			// The refund follows the end in the table; stopping the
			// manager waits for the runner to be through with the job.
			stop()
			m.Stop(time.Second)
			if got := rf.n(); got != map[bool]int{false: 0, true: 1}[c.refund] {
				t.Fatalf("%d refunds, want refund %v", got, c.refund)
			}
			if c.refund && !rf.calls[0].Equal(j.CreatedAt) {
				t.Errorf("refunded at %v, want the job's creation %v", rf.calls[0], j.CreatedAt)
			}
		})
	}
	// A job still queued at its expiry is refunded too.
	t.Run("overdue", func(t *testing.T) {
		db, tn, dir := setup(t)
		now := time.Now()
		db.Now = func() time.Time { return now }
		rf := &refunds{}
		m := New(Options{DB: db, Worker: &fake{}, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
			MaxAttempts: 1, TTL: time.Hour, KeepExpired: time.Hour, Refund: rf.refund})
		if _, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")}); err != nil {
			t.Fatal(err)
		}
		now = now.Add(2 * time.Hour)
		if err := m.SweepNow(ctx); err != nil {
			t.Fatal(err)
		}
		if rf.n() != 1 {
			t.Fatalf("%d refunds of the overdue job, want 1", rf.n())
		}
	})
}

// A job accepted just before midnight and stored after it keeps the time
// it was accepted (counted against the daily quota) as its CreatedAt, and
// a refund takes the count back from that day.
func TestRefundDayOfAcceptance(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	accepted := time.Date(2026, 3, 1, 23, 59, 59, 700_000_000, time.UTC)
	stored := accepted.Add(2 * time.Second) // the next day
	db.Now = func() time.Time { return stored }
	rf := &refunds{}
	m := New(Options{DB: db, Worker: failing{errors.New("boom")}, Dir: dir, Runners: 1, Queue: 10,
		CheckTimeout: time.Minute, MaxAttempts: 1, TTL: time.Hour, KeepExpired: time.Hour, Refund: rf.refund})
	rctx, stop := context.WithCancel(ctx)
	defer func() { stop(); m.Stop(time.Second) }()
	if err := m.Start(rctx); err != nil {
		t.Fatal(err)
	}
	j, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>"), Accepted: accepted})
	if err != nil {
		t.Fatal(err)
	}
	if store.Day(j.CreatedAt) != "2026-03-01" {
		t.Errorf("created at %v, want the day it was accepted", j.CreatedAt)
	}
	waitState(t, db, tn.ID, j.ID, store.StateFailed)
	if n := rf.wait(1); n != 1 {
		t.Fatalf("%d refunds, want 1", n)
	}
	rf.mu.Lock()
	defer rf.mu.Unlock()
	if got := store.Day(rf.calls[0]); got != "2026-03-01" {
		t.Errorf("refunded on %s, want 2026-03-01, the day the job was accepted", got)
	}
	// Without Accepted, the job is created now.
	j2, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	if !j2.CreatedAt.Equal(stored.Truncate(time.Second)) {
		t.Errorf("created at %v, want %v", j2.CreatedAt, stored.Truncate(time.Second))
	}
}

// A deleted queued job gives its place back at once: with no runner
// taking it, the tenant's share and the queue are free again, and the
// round robin goes on with the other tenants' jobs.
func TestDeleteQueuedGivesPlaceBack(t *testing.T) {
	ctx := context.Background()
	db, acme, dir := setup(t)
	beta, err := db.CreateTenant(ctx, "beta", "")
	if err != nil {
		t.Fatal(err)
	}
	m := New(Options{DB: db, Worker: &fake{}, Dir: dir, Runners: 1, Queue: 10, TenantQueue: 2, CheckTimeout: time.Minute,
		MaxAttempts: 1, TTL: time.Hour, KeepExpired: time.Hour})
	submit := func(tn *store.Tenant) (*store.Job, error) {
		return m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	}
	// Not started: the jobs stay queued.
	var queued []*store.Job
	for _, tn := range []*store.Tenant{acme, beta, acme, beta} {
		j, err := submit(tn)
		if err != nil {
			t.Fatal(err)
		}
		queued = append(queued, j)
	}
	if _, err := submit(acme); !errors.Is(err, ErrTenantQueueFull) {
		t.Fatalf("acme's third job: %v, want ErrTenantQueueFull", err)
	}
	if err := m.Room(acme.ID); !errors.Is(err, ErrTenantQueueFull) {
		t.Fatalf("room for acme: %v, want ErrTenantQueueFull", err)
	}
	for _, j := range []*store.Job{queued[0], queued[2]} {
		if err := m.Delete(ctx, acme.ID, j.ID); err != nil {
			t.Fatal(err)
		}
	}
	if d, td := m.Depth(), m.TenantDepth(acme.ID); d != 2 || td != 0 {
		t.Errorf("after deleting acme's queued jobs: depth %d, acme's %d; want 2 and 0", d, td)
	}
	if err := m.Room(acme.ID); err != nil {
		t.Errorf("room for acme after deleting its queued jobs: %v", err)
	}
	j, err := submit(acme)
	if err != nil {
		t.Fatalf("acme's job after its queued jobs were deleted: %v", err)
	}
	rctx, stop := context.WithCancel(ctx)
	defer func() { stop(); m.Stop(time.Second) }()
	if err := m.Start(rctx); err != nil {
		t.Fatal(err)
	}
	waitState(t, db, acme.ID, j.ID, store.StateDone)
	waitState(t, db, beta.ID, queued[1].ID, store.StateDone)
	waitState(t, db, beta.ID, queued[3].ID, store.StateDone)
}
