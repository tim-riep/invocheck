package jobs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/store"
)

// fake is a worker that answers a fixed report, or blocks while block is
// set.
type fake struct {
	calls atomic.Int32
	block chan struct{}
	mu    sync.Mutex
	ids   []string // the ids of the checks
}

func (f *fake) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	f.calls.Add(1)
	f.mu.Lock()
	f.ids = append(f.ids, req.ID)
	f.mu.Unlock()
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	rep := &invocheck.Report{Verdict: invocheck.VerdictValid, Valid: true, Language: req.Language, Duration: time.Millisecond}
	if req.HTML {
		rep.HTML = []byte("<html></html>")
	}
	return rep, nil
}

func setup(t *testing.T) (*store.DB, *store.Tenant, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := storetest.Open(t, filepath.Join(dir, "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	tn, err := db.CreateTenant(context.Background(), "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	return db, tn, filepath.Join(dir, "buffer")
}

func manager(db *store.DB, w checker.Worker, dir string) *Manager {
	return New(Options{DB: db, Worker: w, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour})
}

func waitState(t *testing.T, db *store.DB, tenantID int64, id, state string) *store.Job {
	t.Helper()
	for range 500 {
		j, err := db.Job(context.Background(), tenantID, id)
		if err == nil && j.State == state {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	j, err := db.Job(context.Background(), tenantID, id)
	t.Fatalf("job %s: %+v %v, want %s", id, j, err, state)
	return nil
}

// A job queued before a stop, and one cut off while running, are checked
// after the next start.
func TestRestartRequeues(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	sub := Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>"), HTML: true}

	// The first life: one job runs and is cut off, one waits.
	blocked := &fake{block: make(chan struct{})}
	m1 := manager(db, blocked, dir)
	ctx1, stop1 := context.WithCancel(ctx)
	if err := m1.Start(ctx1); err != nil {
		t.Fatal(err)
	}
	running, err := m1.Submit(ctx, sub)
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, db, tn.ID, running.ID, store.StateRunning)
	queued, err := m1.Submit(ctx, sub)
	if err != nil {
		t.Fatal(err)
	}
	stop1()
	m1.Stop(10 * time.Millisecond)
	if j, _ := db.Job(ctx, tn.ID, queued.ID); j.State != store.StateQueued {
		t.Fatalf("queued job after stop: %s", j.State)
	}
	if j, _ := db.Job(ctx, tn.ID, running.ID); j.State != store.StateRunning {
		t.Fatalf("running job after stop: %s", j.State)
	}

	// The second life checks both.
	w := &fake{}
	m2 := manager(db, w, dir)
	ctx2, stop2 := context.WithCancel(ctx)
	defer func() { stop2(); m2.Stop(time.Second) }()
	if err := m2.Start(ctx2); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{running.ID, queued.ID} {
		j := waitState(t, db, tn.ID, id, store.StateDone)
		if j.Summary.Verdict != "valid" {
			t.Errorf("job %s: %+v", id, j.Summary)
		}
		if _, err := os.Stat(filepath.Join(dir, "acme", id, ReportHTMLFile)); err != nil {
			t.Error(err)
		}
	}
	if j, _ := db.Job(ctx, tn.ID, running.ID); j.Attempts != 2 {
		t.Errorf("the cut-off job has %d attempts, want 2", j.Attempts)
	}
	// Each check carries its job's id, in both lives, so the measurement
	// of a check done again after the cut-off counts once.
	w.mu.Lock()
	defer w.mu.Unlock()
	if !slices.Contains(w.ids, running.ID) || !slices.Contains(w.ids, queued.ID) || blocked.ids[0] != running.ID {
		t.Errorf("check ids %v, then %v; want the job ids", blocked.ids, w.ids)
	}
}

// A job that has been started MaxAttempts times fails at the next start
// instead of being checked again.
func TestMaxAttempts(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	m := manager(db, &fake{}, dir)
	j, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // two lives that died during the check
		if err := db.StartJob(ctx, tn.ID, j.ID); err != nil {
			t.Fatal(err)
		}
	}
	w := &fake{}
	m2 := manager(db, w, dir)
	c, stop := context.WithCancel(ctx)
	defer func() { stop(); m2.Stop(time.Second) }()
	m2.Start(c)
	got := waitState(t, db, tn.ID, j.ID, store.StateFailed)
	if got.Error == "" || w.calls.Load() != 0 {
		t.Errorf("job %+v, %d checks", got, w.calls.Load())
	}
}

// A job deleted while it runs leaves no files when the check ends.
func TestDeleteWhileRunning(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	w := &fake{block: make(chan struct{})}
	m := manager(db, w, dir)
	c, stop := context.WithCancel(ctx)
	defer func() { stop(); m.Stop(time.Second) }()
	m.Start(c)
	j, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>"), HTML: true})
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, db, tn.ID, j.ID, store.StateRunning)
	if err := m.Delete(ctx, tn.ID, j.ID); err != nil {
		t.Fatal(err)
	}
	close(w.block)
	for range 200 {
		if m.Depth() == 0 && w.calls.Load() == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	stop()
	m.Stop(time.Second)
	if _, err := os.Stat(filepath.Join(dir, "acme", j.ID)); !os.IsNotExist(err) {
		t.Errorf("buffer of the deleted job: %v", err)
	}
	if _, err := m.Get(ctx, tn.ID, j.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get: %v", err)
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"":                             "",
		"a.xml":                        "a.xml",
		`C:\Users\x\b.xml`:             "b.xml",
		"../../etc/passwd":             "passwd",
		"dir/":                         "",
		string([]byte{0xff}) + "c.xml": "c.xml",
		"d\x00e\x1b[2J\tf.xml":         "de[2Jf.xml",
	} {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Done is called for every job that is done, sync or asynchronous, and
// not for a failed one.
func TestDoneHook(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	done := make(chan string, 4)
	m := New(Options{DB: db, Worker: &fake{}, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour, Done: func(j *store.Job) { done <- j.ID }})
	cctx, cancel := context.WithCancel(ctx)
	if err := m.Start(cctx); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); m.Stop(time.Second) }()
	sub := Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")}
	j, err := m.Submit(ctx, sub)
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, db, tn.ID, j.ID, store.StateDone)
	if got := <-done; got != j.ID {
		t.Fatalf("done %s, want %s", got, j.ID)
	}
	s, err := m.RecordSync(ctx, sub, "abcdefghijklmnopqrstuvwxyz", &invocheck.Report{Verdict: invocheck.VerdictValid, Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := <-done; got != s.ID {
		t.Fatalf("done %s, want %s", got, s.ID)
	}
}

// noWorker answers checker.ErrNoWorker for the first fails checks.
type noWorker struct {
	fake
	fails int32
}

func (w *noWorker) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	if w.calls.Load() < w.fails {
		w.calls.Add(1)
		return nil, fmt.Errorf("%w: all down", checker.ErrNoWorker)
	}
	return w.fake.Check(ctx, req)
}

// A job that finds no healthy worker waits for one (NoWorkerWait) and is
// not charged an attempt for it; without the wait, or past it, it fails.
func TestNoWorkerWaits(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	w := &noWorker{fails: 4}
	m := New(Options{DB: db, Worker: w, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour, NoWorkerWait: time.Minute, NoWorkerRetry: 10 * time.Millisecond})
	cctx, cancel := context.WithCancel(ctx)
	if err := m.Start(cctx); err != nil {
		t.Fatal(err)
	}
	j, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	got := waitState(t, db, tn.ID, j.ID, store.StateDone)
	if w.calls.Load() != 5 || got.Attempts != 1 {
		t.Errorf("calls %d, attempts %d: want 5 calls and 1 attempt", w.calls.Load(), got.Attempts)
	}
	cancel()
	m.Stop(time.Second)

	// Without a wait: failed at once.
	w = &noWorker{fails: 1}
	m = New(Options{DB: db, Worker: w, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour})
	cctx, cancel = context.WithCancel(ctx)
	defer func() { cancel(); m.Stop(time.Second) }()
	if err := m.Start(cctx); err != nil {
		t.Fatal(err)
	}
	j, err = m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	if got := waitState(t, db, tn.ID, j.ID, store.StateFailed); got.Error == "" {
		t.Errorf("%+v", got)
	}
}

// A job waiting for a worker when the manager stops stays queued in the
// table, so the next start picks it up.
func TestNoWorkerWaitingSurvivesStop(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	w := &noWorker{fails: 1}
	m := New(Options{DB: db, Worker: w, Dir: dir, Runners: 1, Queue: 1, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour, NoWorkerWait: time.Minute, NoWorkerRetry: time.Hour})
	cctx, cancel := context.WithCancel(ctx)
	if err := m.Start(cctx); err != nil {
		t.Fatal(err)
	}
	j, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	for w.calls.Load() < 1 {
		time.Sleep(5 * time.Millisecond)
	}
	waitState(t, db, tn.ID, j.ID, store.StateQueued)
	// A job waiting for a worker takes its place in the queue.
	for i := 0; m.Depth() != 1; i++ {
		if i == 200 {
			t.Fatalf("depth %d, want 1", m.Depth())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")}); !errors.Is(err, ErrQueueFull) {
		t.Errorf("submit beyond the queue: %v", err)
	}
	cancel()
	m.Stop(time.Second)
	m = manager(db, w, dir)
	cctx, cancel = context.WithCancel(ctx)
	defer func() { cancel(); m.Stop(time.Second) }()
	if err := m.Start(cctx); err != nil {
		t.Fatal(err)
	}
	waitState(t, db, tn.ID, j.ID, store.StateDone)
}

// A job still queued at its expiry (it waited for a worker, or behind a
// long queue) is failed by the sweeper, not expired without a word: the
// poller reads the failure, and a callback job gets its delivery. A job
// that is running is left to finish.
func TestOverdueQueuedJobFails(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	now := time.Now()
	db.Now = func() time.Time { return now }
	var ended atomic.Int32
	m := New(Options{DB: db, Worker: &fake{}, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour, Ended: func() { ended.Add(1) }})
	// Not started: the jobs stay queued.
	cb, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>"), CallbackURL: "https://example.com/cb"})
	if err != nil {
		t.Fatal(err)
	}
	poll, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	running, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.StartJob(ctx, tn.ID, running.ID); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Hour)
	// Until the sweeper comes, the overdue job is still served.
	if _, err := m.Get(ctx, tn.ID, poll.ID); err != nil {
		t.Errorf("overdue queued job before the sweep: %v", err)
	}
	if err := m.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{cb.ID, poll.ID} {
		j, err := db.Job(ctx, tn.ID, id)
		if err != nil || j.State != store.StateFailed || j.Error != ErrOverdue || !j.ExpiresAt.After(now) {
			t.Fatalf("overdue job %s: %+v %v", id, j, err)
		}
		if _, err := os.Stat(filepath.Join(dir, tn.Slug, id, InvoiceFile)); err != nil {
			t.Errorf("the input of a failed job is gone: %v", err)
		}
	}
	if d, err := db.Delivery(ctx, tn.ID, cb.ID); err != nil || d.State != store.DeliveryPending {
		t.Fatalf("delivery of the overdue callback job: %+v %v", d, err)
	}
	if ended.Load() != 1 {
		t.Errorf("Ended called %d times, want 1", ended.Load())
	}
	// The failed jobs left the queue, which is the table's queued jobs;
	// the one started behind the manager's back is running, not queued.
	if d := m.Depth(); d != 0 {
		t.Errorf("depth after the overdue jobs failed: %d, want 0", d)
	}
	if j, _ := db.Job(ctx, tn.ID, running.ID); j.State != store.StateRunning {
		t.Errorf("running job: %s, want running", j.State)
	}
	// A TTL later the failed jobs expire as usual.
	now = now.Add(90 * time.Minute)
	if err := m.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	if j, _ := db.Job(ctx, tn.ID, poll.ID); j.State != store.StateExpired {
		t.Errorf("failed job a TTL later: %s, want expired", j.State)
	}
}

// brokenWorkers answers like a pool whose workers all broke off the
// check (an invoice that kills them): checker.ErrNoWorker with
// checker.ErrWorkersFailed.
type brokenWorkers struct{ fake }

func (w *brokenWorkers) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	w.calls.Add(1)
	return nil, fmt.Errorf("%w: %w: connection reset", checker.ErrNoWorker, checker.ErrWorkersFailed)
}

// A job whose workers broke off its check waits for another worker, but
// each such start counts as an attempt: after MaxAttempts it fails,
// instead of being sent to the workers every few seconds until
// NoWorkerWait. Such a job stays counted against the daily quota (its
// invoice may be what broke the workers), as the API guide says.
func TestBrokenWorkersCountAttempts(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	w := &brokenWorkers{}
	rf := &refunds{}
	m := New(Options{DB: db, Worker: w, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour, NoWorkerWait: time.Hour, NoWorkerRetry: 10 * time.Millisecond,
		Refund: rf.refund})
	cctx, cancel := context.WithCancel(ctx)
	defer func() { cancel(); m.Stop(time.Second) }()
	if err := m.Start(cctx); err != nil {
		t.Fatal(err)
	}
	j, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	got := waitState(t, db, tn.ID, j.ID, store.StateFailed)
	if w.calls.Load() != 2 || !strings.Contains(got.Error, "gave up after 2 attempts") {
		t.Errorf("calls %d, error %q: want 2 calls, then given up", w.calls.Load(), got.Error)
	}
	// The refund would follow the end in the table: stopping the
	// manager waits for the runner to be through with the job.
	cancel()
	m.Stop(time.Second)
	if rf.n() != 0 {
		t.Errorf("%d refunds of a job given up after its attempts, want 0", rf.n())
	}
}

// A TTL the tenant chose is capped by MaxTTL (buffer.max_ttl lowered after
// it was chosen), and by the administrator's cap; the configured default
// is not the tenant's choice and is left as it is.
func TestTTLCaps(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	m := New(Options{DB: db, Worker: &fake{}, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: 48 * time.Hour, MaxTTL: 7 * 24 * time.Hour, KeepExpired: time.Hour})
	want := func(what string, d time.Duration) {
		t.Helper()
		got, err := m.TTL(ctx, tn.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got != d {
			t.Errorf("%s: TTL %s, want %s", what, got, d)
		}
	}
	want("default", 48*time.Hour)
	if err := db.SetTenantBufferTTL(ctx, tn.ID, 3*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	want("own choice below the cap", 3*24*time.Hour)
	// Chosen while buffer.max_ttl was 30 days.
	if err := db.SetTenantBufferTTL(ctx, tn.ID, 30*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	want("own choice above buffer.max_ttl", 7*24*time.Hour)
	if err := db.UpdateTenantAdmin(ctx, tn.ID, store.TenantAdmin{Name: tn.Name, Enabled: true, BufferTTLMax: 24 * time.Hour}); err != nil {
		t.Fatal(err)
	}
	want("the administrator's cap", 24*time.Hour)
	j, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	if d := j.ExpiresAt.Sub(db.Now()); d > 24*time.Hour {
		t.Errorf("a job expires in %s, want at most 24h", d)
	}
}

// panicky panics on its first check, as a bug of the checker triggered
// by an invoice would, and answers the next ones.
type panicky struct {
	fake
	panicked atomic.Bool
}

func (p *panicky) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	if !p.panicked.Swap(true) {
		panic("index out of range")
	}
	return p.fake.Check(ctx, req)
}

// A check that panics fails its job, refunded as the server's fault,
// instead of ending the process; the runner goes on with the next job
// (AA2).
func TestCheckPanicFailsJob(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	rf := &refunds{}
	m := New(Options{DB: db, Worker: &panicky{}, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour, Refund: rf.refund})
	cctx, cancel := context.WithCancel(ctx)
	defer func() { cancel(); m.Stop(time.Second) }()
	if err := m.Start(cctx); err != nil {
		t.Fatal(err)
	}
	j, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	got := waitState(t, db, tn.ID, j.ID, store.StateFailed)
	if got.Attempts != 1 || got.Error != "the check could not be done" || rf.n() != 1 {
		t.Errorf("attempts %d, error %q, refunds %d: want 1 attempt, failed by the server, refunded", got.Attempts, got.Error, rf.n())
	}
	next, err := m.Submit(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	waitState(t, db, tn.ID, next.ID, store.StateDone)
}

// A sweep expires and purges any number of jobs in batches of
// SweepBatch, each its own transaction, and removes the files of all
// (AG3).
func TestSweepInBatches(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	now := time.Now()
	db.Now = func() time.Time { return now }
	m := manager(db, &fake{}, dir)
	defer func(n int) { SweepBatch = n }(SweepBatch)
	SweepBatch = 2
	var ids []string
	for i := range 5 {
		j, err := m.RecordSync(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")}, fmt.Sprintf("%026d", i),
			&invocheck.Report{Verdict: invocheck.VerdictValid, Valid: true})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, j.ID)
	}
	now = now.Add(90 * time.Minute)
	if err := m.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if j, err := db.Job(ctx, tn.ID, id); err != nil || j.State != store.StateExpired {
			t.Errorf("job %s: %+v %v, want expired", id, j, err)
		}
		if _, err := os.Stat(filepath.Join(dir, tn.Slug, id)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("files of %s: %v, want gone", id, err)
		}
	}
	// KeepExpired later the rows go, all of them.
	now = now.Add(3 * time.Hour)
	if err := m.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if _, err := db.Job(ctx, tn.ID, id); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("job %s after the purge: %v", id, err)
		}
	}
}

// The buffer's directories without their job (a restore of main.db, a
// crash between a submission's files and its row) are removed once a
// start; a fresh one, one of a slug without a tenant and a job's own are
// left (AH2).
func TestSweepOrphans(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	m := manager(db, &fake{}, dir)
	kept, err := m.RecordSync(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")}, "aaaaaaaaaaaaaaaaaaaaaaaaaa",
		&invocheck.Report{Verdict: invocheck.VerdictValid, Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	mk := func(slug, id string, at time.Time) string {
		t.Helper()
		p := filepath.Join(dir, slug, id)
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(p, InvoiceFile), []byte("<x/>"), 0o600)
		// A provider knows the times of the objects, not of directories.
		if err := os.Chtimes(filepath.Join(p, InvoiceFile), at, at); err != nil {
			t.Fatal(err)
		}
		return p
	}
	orphan := mk(tn.Slug, "bbbbbbbbbbbbbbbbbbbbbbbbbb", old)
	fresh := mk(tn.Slug, "cccccccccccccccccccccccccc", time.Now())
	other := mk("gone", "dddddddddddddddddddddddddd", old)
	odd := mk(tn.Slug, "not-a-job", old)
	for _, name := range []string{InvoiceFile, ReportFile} {
		os.Chtimes(filepath.Join(dir, tn.Slug, kept.ID, name), old, old)
	}
	n, err := m.SweepOrphans(ctx)
	if err != nil || n != 1 {
		t.Errorf("SweepOrphans: %d, %v; want 1", n, err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the orphan: %v, want it gone", err)
	}
	for _, p := range []string{fresh, other, odd, filepath.Join(dir, tn.Slug, kept.ID)} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s: %v, want it left", p, err)
		}
	}
	// No buffer at all is no error.
	if n, err := manager(db, &fake{}, filepath.Join(dir, "none")).SweepOrphans(ctx); n != 0 || err != nil {
		t.Errorf("no buffer: %d %v", n, err)
	}
}

// The sweeper removes the files without their job also between starts,
// every OrphanSweep: a job deleted while its files could not be removed
// (a shared provider out of reach) left the client's invoice in the
// buffer until the next start (review BD2).
func TestSweepOrphansPeriodically(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	defer func(d time.Duration) { OrphanSweep = d }(OrphanSweep)
	OrphanSweep = 50 * time.Millisecond
	m := New(Options{DB: db, Worker: &fake{}, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour, Sweep: 20 * time.Millisecond})
	sctx, cancel := context.WithCancel(ctx)
	if err := m.Start(sctx); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); m.Stop(5 * time.Second) }()
	// Made after the start's sweep: only a later one removes it.
	time.Sleep(50 * time.Millisecond)
	p := filepath.Join(dir, tn.Slug, "bbbbbbbbbbbbbbbbbbbbbbbbbb")
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(p, InvoiceFile)
	os.WriteFile(f, []byte("<x/>"), 0o600)
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(f, old, old); err != nil {
		t.Fatal(err)
	}
	for range 500 {
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the files without their job are still there")
}

// With Shared the expiry sweep runs only under the lease jobs.sweep (HA
// milestone H6): while another gateway holds it, an expired job keeps its
// files here; once it is free, this gateway sweeps.
func TestSharedSweepUnderLease(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	start := time.Now()
	db.Now = func() time.Time { return start }
	m := New(Options{DB: db, Worker: &fake{}, Dir: dir, Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour, Shared: true, Sweep: 20 * time.Millisecond})
	j, err := m.RecordSync(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")}, fmt.Sprintf("%026d", 1),
		&invocheck.Report{Verdict: invocheck.VerdictValid, Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	later := start.Add(90 * time.Minute)
	db.Now = func() time.Time { return later }
	if _, held, err := db.HoldLease(ctx, LeaseSweep, "other-gateway", 3*time.Hour); err != nil || !held {
		t.Fatalf("the other gateway's lease: %v %v", held, err)
	}
	sctx, cancel := context.WithCancel(ctx)
	if err := m.Start(sctx); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); m.Stop(5 * time.Second) }()
	time.Sleep(200 * time.Millisecond)
	if got, _ := db.Job(ctx, tn.ID, j.ID); got == nil || got.State == store.StateExpired {
		t.Errorf("swept under another gateway's lease: %+v", got)
	}
	if err := db.ReleaseLease(ctx, LeaseSweep, "other-gateway"); err != nil {
		t.Fatal(err)
	}
	waitState(t, db, tn.ID, j.ID, store.StateExpired)
	for range 200 {
		if _, err := os.Stat(filepath.Join(dir, tn.Slug, j.ID)); errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the expired job's files stayed")
}
