package jobs

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
	sl.mu.Lock()
	defer sl.mu.Unlock()
	if sl.peak[noisy.ID] != 2 || sl.running[noisy.ID] != 0 || sl.running[quiet.ID] != 0 {
		t.Fatalf("peak %v, running %v", sl.peak, sl.running)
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
