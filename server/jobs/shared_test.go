package jobs

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/buffer"
	"github.com/tim-riep/invocheck/server/store"
)

// shared starts a manager for a gateway among several on db, with a
// lease of a second, so a dead gateway's job comes back quickly.
func shared(t *testing.T, db *store.DB, w *fake, dir string, runners int) (*Manager, context.CancelFunc) {
	return sharedLease(t, db, w, dir, runners, time.Second)
}

// sharedLease is shared with the lease given.
func sharedLease(t *testing.T, db *store.DB, w *fake, dir string, runners int, lease time.Duration) (*Manager, context.CancelFunc) {
	t.Helper()
	m := New(Options{DB: db, Worker: w, Dir: dir, Runners: runners, Queue: 1000, CheckTimeout: time.Minute,
		MaxAttempts: 3, TTL: time.Hour, KeepExpired: time.Hour, Shared: true, Lease: lease, Poll: 20 * time.Millisecond})
	ctx, stop := context.WithCancel(context.Background())
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	return m, stop
}

// Two gateways on one database share one queue: each job submitted on
// either is checked once, and both gateways check jobs.
func TestSharedQueueTwoGateways(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	beta, _ := db.CreateTenant(ctx, "beta", "")
	wa, wb := &fake{}, &fake{}
	// No gateway dies here, so no lease has to run out: a lease of a
	// second ran out on a machine under load (the race detector and
	// other suites), between the renewals every third of it or after
	// the last one before the job's end, and the other gateway checked
	// the job again, as it should then (a flake, not a fault).
	a, stopA := sharedLease(t, db, wa, dir, 2, time.Minute)
	b, stopB := sharedLease(t, db, wb, dir, 2, time.Minute)
	defer func() { stopA(); stopB(); a.Stop(time.Second); b.Stop(time.Second) }()
	var ids []*store.Job
	for i := range 40 {
		m, tenant := a, tn
		if i%2 == 1 {
			m = b
		}
		if i%3 == 0 {
			tenant = beta
		}
		j, err := m.Submit(ctx, Submission{TenantID: tenant.ID, TenantSlug: tenant.Slug, Data: []byte("<x/>")})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, j)
	}
	for _, j := range ids {
		if got := waitState(t, db, j.TenantID, j.ID, store.StateDone); got.Attempts != 1 {
			t.Errorf("job %s: %d attempts", j.ID, got.Attempts)
		}
	}
	seen := map[string]int{}
	for _, w := range []*fake{wa, wb} {
		w.mu.Lock()
		for _, id := range w.ids {
			seen[id]++
		}
		w.mu.Unlock()
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("job %s checked %d times", id, n)
		}
	}
	if len(seen) != len(ids) {
		t.Errorf("%d of %d jobs checked", len(seen), len(ids))
	}
	if wa.calls.Load() == 0 || wb.calls.Load() == 0 {
		t.Errorf("checks per gateway: %d and %d, want both to work", wa.calls.Load(), wb.calls.Load())
	}
	if d := a.Depth(); d != 0 {
		t.Errorf("depth %d", d)
	}
}

// A job claimed by a gateway that died (its lease is never renewed) is
// queued again once the lease ran out and checked by another gateway;
// the dead gateway's attempt stays counted.
func TestSharedDeadGatewaysJob(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	if err := db.CreateJob(ctx, &store.Job{ID: "dead0000000000000000000000", TenantID: tn.ID, Mode: store.ModePoll,
		State: store.StateQueued, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	b, err := buffer.OpenDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Write(ctx, tn.ID, "acme", "dead0000000000000000000000", map[string][]byte{InvoiceFile: []byte("<x/>")}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ClaimJob(ctx, "dead-gateway", time.Second, nil); err != nil {
		t.Fatal(err)
	}
	w := &fake{}
	m, stop := shared(t, db, w, dir, 1)
	defer func() { stop(); m.Stop(time.Second) }()
	var got *store.Job
	for range 3 { // the lease and the recovery are by the second
		if j, _ := db.Job(ctx, tn.ID, "dead0000000000000000000000"); j.State == store.StateDone {
			got = j
			break
		}
		waitDone(db, tn.ID, "dead0000000000000000000000")
	}
	if got == nil {
		t.Fatal("the dead gateway's job was not checked again")
	}
	if got.Attempts != 2 || w.calls.Load() != 1 {
		t.Errorf("attempts %d, checks %d: want 2 and 1", got.Attempts, w.calls.Load())
	}
}

// waitDone waits up to five seconds for the job to be done.
func waitDone(db *store.DB, tenantID int64, id string) {
	for range 500 {
		if j, err := db.Job(context.Background(), tenantID, id); err == nil && j.State == store.StateDone {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A gateway that stops while a check runs queues the job again at once,
// so another gateway checks it without waiting for the lease.
func TestSharedStopHandsJobOver(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	blocked := &fake{block: make(chan struct{})}
	a, stopA := shared(t, db, blocked, dir, 1)
	j, err := a.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, db, tn.ID, j.ID, store.StateRunning)
	stopA()
	a.Stop(10 * time.Millisecond)
	if got, _ := db.Job(ctx, tn.ID, j.ID); got.State != store.StateQueued || got.Attempts != 1 {
		t.Fatalf("job after the stop: %s, %d attempts", got.State, got.Attempts)
	}
	w := &fake{}
	b, stopB := shared(t, db, w, dir, 1)
	defer func() { stopB(); b.Stop(time.Second) }()
	if got := waitState(t, db, tn.ID, j.ID, store.StateDone); got.Attempts != 2 {
		t.Errorf("attempts %d, want 2", got.Attempts)
	}
}

// A stopping gateway gives the lease recovery's leader lease up, so
// another gateway takes it at once rather than when it runs out.
func TestSharedStopReleasesLease(t *testing.T) {
	db, _, dir := setup(t)
	m, stop := shared(t, db, &fake{}, dir, 1)
	held := func() bool {
		ls, err := db.Leases(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range ls {
			if l.Name == LeaseRecovery && l.Holder == store.ProcessHolder() && l.Until.After(db.Now()) {
				return true
			}
		}
		return false
	}
	for i := 0; !held(); i++ {
		if i == 300 {
			t.Fatal("the lease recovery never took its lease")
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	m.Stop(time.Second)
	if held() {
		t.Fatal("the lease is still held after the stop")
	}
}

// A gateway whose lease ran out while its check stalled, and whose job
// another gateway took and finished meanwhile, drops its result: the
// other gateway's end and report stay, nothing is removed, and the job
// is not reported done twice.
func TestSharedStalledGatewayDropsResult(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	w := &fake{block: make(chan struct{})}
	var done atomic.Int32
	m := New(Options{DB: db, Worker: w, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 3, TTL: time.Hour, KeepExpired: time.Hour, Shared: true, Lease: time.Minute, Poll: 20 * time.Millisecond,
		Done: func(*store.Job) { done.Add(1) }})
	runCtx, stop := context.WithCancel(context.Background())
	if err := m.Start(runCtx); err != nil {
		t.Fatal(err)
	}
	j, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; w.calls.Load() == 0; i++ {
		if i == 500 {
			t.Fatal("the check did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	// The lease ran out (as if the recovery ran) and gw2 checked the job.
	if err := db.RequeueJob(ctx, tn.ID, j.ID, "", true, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ClaimJob(ctx, "gw2", time.Minute, nil); err != nil {
		t.Fatal(err)
	}
	if err := m.Buffer().Write(ctx, tn.ID, tn.Slug, j.ID, map[string][]byte{ReportFile: []byte(`"gw2"`)}); err != nil {
		t.Fatal(err)
	}
	if err := db.FinishJob(ctx, tn.ID, j.ID, "gw2", store.Summary{Verdict: "invalid"}, "", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	close(w.block)
	stop()
	m.Stop(5 * time.Second) // the runner ends its job first
	got, err := db.Job(ctx, tn.ID, j.ID)
	if err != nil || got.State != store.StateDone || got.Summary.Verdict != "invalid" {
		t.Fatalf("%+v %v", got, err)
	}
	data, err := m.Buffer().ReadFile(ctx, tn.ID, tn.Slug, j.ID, ReportFile)
	if err != nil || string(data) != `"gw2"` {
		t.Fatalf("report %q, %v: want gw2's", data, err)
	}
	if _, err := m.Buffer().ReadFile(ctx, tn.ID, tn.Slug, j.ID, InvoiceFile); err != nil {
		t.Fatalf("input: %v", err)
	}
	if n := done.Load(); n != 0 {
		t.Errorf("done reported %d times by the stalled gateway", n)
	}
}

// sharedSlots counts a tenant's checks on all gateways in one counter,
// as limits.Guard does in the database with Share.
type sharedSlots struct {
	mu     sync.Mutex
	limit  int
	shared int // the checks on all gateways
	peak   int
}

type gatewaySlots struct {
	s   *sharedSlots
	n   int // running here
	got int // taken in shared
}

func (g *gatewaySlots) Acquire(int64) bool {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	g.n++
	return true
}

func (g *gatewaySlots) ShareSlot(context.Context, int64) bool {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	if g.s.shared >= g.s.limit {
		return false
	}
	g.s.shared++
	g.got++
	g.s.peak = max(g.s.peak, g.s.shared)
	return true
}

func (g *gatewaySlots) Release(int64) {
	g.s.mu.Lock()
	defer g.s.mu.Unlock()
	g.n--
	if g.got > g.n {
		g.got--
		g.s.shared--
	}
}

// Two gateways whose slots are counted together run no more of a
// tenant's checks at once than its limit, and still check every job.
func TestSharedSlotsAcrossGateways(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	s := &sharedSlots{limit: 1}
	var ms []*Manager
	var stops []context.CancelFunc
	for range 2 {
		m := New(Options{DB: db, Worker: &fake{}, Dir: dir, Runners: 2, Queue: 1000, CheckTimeout: time.Minute,
			MaxAttempts: 3, TTL: time.Hour, KeepExpired: time.Hour, Shared: true, Lease: time.Second, Poll: 20 * time.Millisecond,
			Slots: &gatewaySlots{s: s}})
		rctx, stop := context.WithCancel(context.Background())
		if err := m.Start(rctx); err != nil {
			t.Fatal(err)
		}
		ms, stops = append(ms, m), append(stops, stop)
	}
	defer func() {
		for i, m := range ms {
			stops[i]()
			m.Stop(time.Second)
		}
	}()
	var js []*store.Job
	for i := range 6 {
		j, err := ms[i%2].Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
		if err != nil {
			t.Fatal(err)
		}
		js = append(js, j)
	}
	for _, j := range js {
		if got := waitState(t, db, tn.ID, j.ID, store.StateDone); got.Attempts != 1 {
			t.Errorf("job %s: %d attempts, want 1 (a deferred claim is not an attempt)", j.ID, got.Attempts)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.peak != 1 || s.shared != 0 {
		t.Fatalf("peak %d, left %d: want 1 and 0", s.peak, s.shared)
	}
}
