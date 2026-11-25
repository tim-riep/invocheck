// Package jobs runs the checks of the server as jobs: every check, sync
// or asynchronous, is a row of the jobs table and a directory in the
// buffer, data_dir/buffer/{tenant slug}/{job id}/, with the input
// (invoice.xml) and the reports (report.json, report.html).
//
// Asynchronous jobs wait in a bounded in-memory queue that is rebuilt from
// the table when the server starts, and a fixed number of runners checks
// them. The queue is fair between tenants: each tenant has its own FIFO
// queue and the runners take from the tenants in turn (round robin), so a
// tenant with a long backlog delays another tenant's job by at most one
// job per runner; a tenant at its limit of checks at once (Options.Slots)
// is passed over until one of its checks ends. A sweeper expires finished jobs after the buffer TTL (per tenant
// overridable), removes their files, and later deletes their rows.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
)

// Files of a job in the buffer.
const (
	InvoiceFile    = "invoice.xml"
	ReportFile     = "report.json"
	ReportHTMLFile = "report.html"
)

var (
	// ErrQueueFull: the queue holds Options.Queue jobs already.
	ErrQueueFull = errors.New("jobs: the queue is full")
	// ErrTenantQueueFull: the queue holds Options.TenantQueue jobs of the
	// tenant already.
	ErrTenantQueueFull = errors.New("jobs: the tenant's share of the queue is full")
	// ErrNotFound: no such job of the tenant.
	ErrNotFound = errors.New("jobs: not found")
	// ErrExpired: the job is past its expiry; its files are gone or about
	// to go.
	ErrExpired = errors.New("jobs: expired")
)

// Options configure a Manager.
type Options struct {
	DB     *store.DB
	Worker checker.Worker
	// Dir is the root of the buffer, data_dir/buffer.
	Dir string
	// Runners is the number of asynchronous jobs checked at once.
	Runners int
	// Queue is the most jobs waiting.
	Queue int
	// TenantQueue is the most jobs of one tenant waiting (0: Queue), so
	// one tenant cannot take the whole queue.
	TenantQueue  int
	CheckTimeout time.Duration
	MaxAttempts  int
	// NoWorkerWait is how long after its submission a job whose check
	// found no healthy worker (checker.ErrNoWorker) is queued again
	// instead of failing; 0 fails it at once. Such a start counts as an
	// attempt (MaxAttempts) only if a worker's connection broke after the
	// check was sent (checker.ErrWorkersFailed).
	NoWorkerWait time.Duration
	// NoWorkerRetry is the pause before such a job is tried again
	// (default 5 s).
	NoWorkerRetry time.Duration
	// TTL is the default buffer TTL; a tenant's setting overrides it.
	TTL time.Duration
	// MaxTTL caps the TTL a tenant chose itself (buffer.max_ttl, which
	// the panel enforces when the owner saves it): lowered in the
	// configuration later, it shortens the choices made before. 0: no cap.
	MaxTTL      time.Duration
	Sweep       time.Duration
	KeepExpired time.Duration
	// Ended, if set, is called when a callback job has ended (its
	// delivery is due).
	Ended func()
	// Done, if set, is called when a job is done (not failed), sync or
	// asynchronous; it must not block (retention archives in the
	// background).
	Done func(j *store.Job)
	// Slots, if set, bounds the checks of a tenant at once: a runner
	// takes a job of a tenant only if Acquire is true and calls Release
	// when the check ends (limits.Guard).
	Slots Slots
	// Refund, if set, is called for a job that failed by the server's
	// fault (the check could not be done, the input or the report could
	// not be read or stored, still queued at its expiry), with the time
	// it was accepted: the tenant's daily count takes it back
	// (limits.Guard.RefundJob). A job whose check took too long or that
	// broke its workers MaxAttempts times is not refunded.
	Refund func(ctx context.Context, tenantID int64, accepted time.Time)
	Log    *slog.Logger
}

// Slots are the check slots of the tenants.
type Slots interface {
	Acquire(tenantID int64) bool
	Release(tenantID int64)
}

// Manager owns the jobs.
type Manager struct {
	o Options

	mu sync.Mutex
	// queues are the waiting jobs of each tenant, in order; ring the
	// tenants with waiting jobs in turn, next the index of the tenant
	// whose turn is next; queued counts the jobs of queues.
	queues   map[int64][]ref
	ring     []int64
	next     int
	queued   int
	reserved int // places taken by submissions being written
	waiting  int // jobs waiting for a healthy worker (later)
	// pending counts the places of each tenant: in queue, reserved and
	// waiting.
	pending map[int64]int
	wake    chan struct{}

	wg       sync.WaitGroup
	runCtx   context.Context // the context of Start: done, no new work
	checkCtx context.Context // the checks run under it; cancelled by Stop
	cancel   context.CancelFunc
}

// ref is a job in the queue.
type ref struct {
	tenantID int64
	slug, id string
}

// New returns a Manager; Start starts its runners and its sweeper.
func New(o Options) *Manager {
	if o.Runners < 1 {
		o.Runners = 1
	}
	if o.MaxAttempts < 1 {
		o.MaxAttempts = 1
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.NoWorkerRetry <= 0 {
		o.NoWorkerRetry = 5 * time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{o: o, wake: make(chan struct{}, o.Runners), checkCtx: ctx, cancel: cancel, pending: map[int64]int{}, queues: map[int64][]ref{}}
}

// Start re-queues the queued and running jobs of the table (a running job
// was cut off by a stop) and starts the runners and, if Options.Sweep is
// positive, the sweeper. They take no new work once ctx is done; Stop
// waits for them.
func (m *Manager) Start(ctx context.Context) error {
	pending, err := m.o.DB.PendingJobs(ctx)
	if err != nil {
		return fmt.Errorf("jobs: %w", err)
	}
	m.mu.Lock()
	m.runCtx = ctx
	for _, j := range pending {
		m.push(ref{j.TenantID, j.TenantSlug, j.ID})
		m.pending[j.TenantID]++
	}
	m.mu.Unlock()
	if len(pending) > 0 {
		m.o.Log.Info("jobs re-queued", "count", len(pending))
	}
	for range m.o.Runners {
		m.wg.Add(1)
		go m.runner(ctx)
	}
	if m.o.Sweep > 0 {
		m.wg.Add(1)
		go m.sweeper(ctx)
	}
	return nil
}

// Stop waits for the runners until grace has passed, then cancels the
// checks in flight; their jobs stay running and are re-queued at the next
// start. The context given to Start must be done before.
func (m *Manager) Stop(grace time.Duration) {
	done := make(chan struct{})
	go func() { m.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(grace):
		m.cancel()
		<-done
	}
	m.cancel()
}

// unpend gives a place of the tenant back; m.mu is held.
func (m *Manager) unpend(tenantID int64) {
	if m.pending[tenantID]--; m.pending[tenantID] <= 0 {
		delete(m.pending, tenantID)
	}
}

// Depth is the number of jobs waiting, for a runner or for a healthy
// worker.
func (m *Manager) Depth() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.queued + m.waiting
}

// TenantDepth is the number of the tenant's jobs waiting, for a runner
// or for a healthy worker, and being submitted.
func (m *Manager) TenantDepth(tenantID int64) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pending[tenantID]
}

// push appends r to its tenant's queue; m.mu is held.
func (m *Manager) push(r ref) {
	q := m.queues[r.tenantID]
	if len(q) == 0 {
		// A tenant new to the ring gets its turn last, after the
		// tenants already waiting.
		if m.next > 0 && m.next <= len(m.ring) {
			m.ring = append(m.ring[:m.next], append([]int64{r.tenantID}, m.ring[m.next:]...)...)
			m.next++
		} else {
			m.ring = append(m.ring, r.tenantID)
		}
	}
	m.queues[r.tenantID] = append(q, r)
	m.queued++
}

// pop takes the first job of the next tenant in turn whose check slot is
// free; m.mu is held. ok is false if there is none.
func (m *Manager) pop() (r ref, ok bool) {
	n := len(m.ring)
	for i := range n {
		idx := (m.next + i) % n
		tid := m.ring[idx]
		if m.o.Slots != nil && !m.o.Slots.Acquire(tid) {
			continue
		}
		q := m.queues[tid]
		r, q = q[0], q[1:]
		m.queued--
		if len(q) == 0 {
			delete(m.queues, tid)
			m.ring = append(m.ring[:idx], m.ring[idx+1:]...)
			m.next = idx
		} else {
			m.queues[tid] = q
			m.next = idx + 1
		}
		if len(m.ring) > 0 {
			m.next %= len(m.ring)
		} else {
			m.next = 0
		}
		return r, true
	}
	return ref{}, false
}

// Submission is an invoice to check as a job.
type Submission struct {
	TenantID   int64
	TenantSlug string
	Data       []byte
	// Name is the file name the client gave, if any.
	Name     string
	Language string
	HTML     bool
	// CallbackURL, if set, makes the job a callback job; the caller has
	// checked it.
	CallbackURL string
	// Accepted, if set, is when the check was accepted and counted
	// against the tenant's daily quota (limits.Guard.Admit): the job's
	// CreatedAt, so a refund takes the count back from that day even if
	// the job was stored after midnight.
	Accepted time.Time
}

// Room reports whether the queue has a place for a job of the tenant
// now: ErrQueueFull or ErrTenantQueueFull if not. It takes no place;
// Submit checks again. The API asks before it counts a job against the
// tenant's daily quota, so a full queue refuses a job without a count
// and its refund.
func (m *Manager) Room(tenantID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.room(tenantID)
}

// room is Room; m.mu is held.
func (m *Manager) room(tenantID int64) error {
	if m.queued+m.reserved+m.waiting >= m.o.Queue {
		return ErrQueueFull
	}
	if m.o.TenantQueue > 0 && m.pending[tenantID] >= m.o.TenantQueue {
		return ErrTenantQueueFull
	}
	return nil
}

// Submit records a poll job, writes its input to the buffer and queues
// it. ErrQueueFull if the queue is full.
func (m *Manager) Submit(ctx context.Context, s Submission) (*store.Job, error) {
	m.mu.Lock()
	if err := m.room(s.TenantID); err != nil {
		m.mu.Unlock()
		return nil, err
	}
	m.reserved++
	m.pending[s.TenantID]++
	m.mu.Unlock()
	queued := false
	defer func() {
		m.mu.Lock()
		m.reserved--
		if !queued {
			m.unpend(s.TenantID)
		}
		m.mu.Unlock()
	}()
	ttl, err := m.ttl(ctx, s.TenantID)
	if err != nil {
		return nil, err
	}
	mode := store.ModePoll
	if s.CallbackURL != "" {
		mode = store.ModeCallback
	}
	j := &store.Job{
		ID: httpx.NewID(), TenantID: s.TenantID, TenantSlug: s.TenantSlug, Mode: mode, CallbackURL: s.CallbackURL,
		CreatedAt: s.Accepted, State: store.StateQueued, Language: s.Language, HTML: s.HTML, InputSize: int64(len(s.Data)),
		InputName: cleanName(s.Name),
		// A job still queued at its expiry is failed by the sweeper
		// (and leaves the buffer a TTL later).
		ExpiresAt: m.o.DB.Now().Add(ttl),
	}
	dir := m.dir(s.TenantSlug, j.ID)
	if err := writeFiles(dir, map[string][]byte{InvoiceFile: s.Data}); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	if err := m.o.DB.CreateJob(ctx, j); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	m.mu.Lock()
	m.push(ref{j.TenantID, j.TenantSlug, j.ID})
	queued = true
	m.mu.Unlock()
	select {
	case m.wake <- struct{}{}:
	default: // every runner has a wake-up pending already
	}
	return j, nil
}

// RecordSync records a sync check that is done: its row (state done) and
// its files. id is the id the check was answered with.
func (m *Manager) RecordSync(ctx context.Context, s Submission, id string, rep *invocheck.Report) (*store.Job, error) {
	ttl, err := m.ttl(ctx, s.TenantID)
	if err != nil {
		return nil, err
	}
	files, err := reportFiles(id, rep, s.HTML)
	if err != nil {
		return nil, err
	}
	files[InvoiceFile] = s.Data
	dir := m.dir(s.TenantSlug, id)
	if err := writeFiles(dir, files); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	j := &store.Job{
		ID: id, TenantID: s.TenantID, TenantSlug: s.TenantSlug, Mode: store.ModeSync, State: store.StateDone,
		Language: rep.Language, HTML: s.HTML && rep.HTML != nil, InputSize: int64(len(s.Data)),
		InputName: cleanName(s.Name), Attempts: 1, ExpiresAt: m.o.DB.Now().Add(ttl), Summary: summary(rep),
	}
	if err := m.o.DB.CreateJob(ctx, j); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	if m.o.Done != nil {
		m.o.Done(j)
	}
	return j, nil
}

var validID = regexp.MustCompile(`^[a-z2-7]{26}$`)

// Get returns the tenant's job. ErrNotFound if there is none, ErrExpired
// (with the job) if it is expired or finished and past its expiry.
func (m *Manager) Get(ctx context.Context, tenantID int64, id string) (*store.Job, error) {
	if !validID.MatchString(id) {
		return nil, ErrNotFound
	}
	j, err := m.o.DB.Job(ctx, tenantID, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// A job not yet finished is not expired by its date: the sweeper
	// fails it if it is still queued then (it stays readable).
	finished := j.State != store.StateQueued && j.State != store.StateRunning
	if j.State == store.StateExpired || (finished && !m.o.DB.Now().Before(j.ExpiresAt)) {
		return j, ErrExpired
	}
	return j, nil
}

// List lists the tenant's jobs, newest first. ErrNotFound if f.Before is
// not a job of the tenant.
func (m *Manager) List(ctx context.Context, tenantID int64, f store.JobFilter) ([]*store.Job, error) {
	js, err := m.o.DB.Jobs(ctx, tenantID, f)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	return js, err
}

// Delete removes the tenant's job, its row and its files, in any state.
// A queued job leaves the queue; a running one is dropped when its check
// ends.
func (m *Manager) Delete(ctx context.Context, tenantID int64, id string) error {
	j, err := m.Get(ctx, tenantID, id)
	if err != nil && !errors.Is(err, ErrExpired) {
		return err
	}
	if err := m.o.DB.DeleteJob(ctx, tenantID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	// A queued job gives its place back now, not when a runner takes it:
	// with the runners busy, a tenant that deleted its queued jobs would
	// get 429 tenant_queue_full for new ones.
	m.drop(tenantID, id)
	return os.RemoveAll(m.dir(j.TenantSlug, j.ID))
}

// drop takes the job out of its tenant's queue, if it is there, and
// gives its place back.
func (m *Manager) drop(tenantID int64, id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	q := m.queues[tenantID]
	i := slices.IndexFunc(q, func(r ref) bool { return r.id == id })
	if i < 0 {
		return
	}
	m.queued--
	m.unpend(tenantID)
	if q = slices.Delete(q, i, i+1); len(q) > 0 {
		m.queues[tenantID] = q
		return
	}
	delete(m.queues, tenantID)
	idx := slices.Index(m.ring, tenantID)
	m.ring = slices.Delete(m.ring, idx, idx+1)
	if idx < m.next {
		m.next--
	}
	if len(m.ring) > 0 {
		m.next %= len(m.ring)
	} else {
		m.next = 0
	}
}

// Open opens a file of the job (InvoiceFile, ReportFile, ReportHTMLFile).
func (m *Manager) Open(j *store.Job, name string) (*os.File, error) {
	return os.Open(filepath.Join(m.dir(j.TenantSlug, j.ID), name))
}

// dir is the buffer directory of a job. Slugs and ids are checked when
// they are made (and ids again in Get), so they are single path elements.
func (m *Manager) dir(slug, id string) string { return filepath.Join(m.o.Dir, slug, id) }

// TTL is the buffer TTL of the tenant's jobs: the tenant's own choice
// (capped by MaxTTL) or the configured one, capped by the administrator's
// limit.
func (m *Manager) TTL(ctx context.Context, tenantID int64) (time.Duration, error) {
	return m.ttl(ctx, tenantID)
}

// ttl is the buffer TTL of the tenant.
func (m *Manager) ttl(ctx context.Context, tenantID int64) (time.Duration, error) {
	t, err := m.o.DB.Tenant(ctx, tenantID)
	if err != nil {
		return 0, fmt.Errorf("jobs: tenant %d: %w", tenantID, err)
	}
	ttl := m.o.TTL
	if t.Settings.BufferTTL > 0 {
		ttl = t.Settings.BufferTTL
		if m.o.MaxTTL > 0 && ttl > m.o.MaxTTL {
			ttl = m.o.MaxTTL
		}
	}
	// A cap set by an administrator applies also to a TTL chosen
	// before it was set.
	if t.Settings.BufferTTLMax > 0 && ttl > t.Settings.BufferTTLMax {
		ttl = t.Settings.BufferTTLMax
	}
	return ttl, nil
}

func (m *Manager) runner(ctx context.Context) {
	defer m.wg.Done()
	for {
		m.mu.Lock()
		if r, ok := m.pop(); ok {
			m.unpend(r.tenantID)
			m.mu.Unlock()
			m.run(r)
			if m.o.Slots != nil {
				m.o.Slots.Release(r.tenantID)
				// A job of this tenant passed over for want of a
				// slot may run now.
				m.signal()
			}
			if ctx.Err() != nil {
				return
			}
			continue
		}
		// Jobs passed over for want of a slot: a slot freed elsewhere
		// (a sync check of the tenant) wakes a runner with Wake; the
		// timer is the fallback for Slots that do not.
		blocked := m.queued > 0
		m.mu.Unlock()
		var retry <-chan time.Time
		var t *time.Timer
		if blocked {
			t = time.NewTimer(SlotPoll)
			retry = t.C
		}
		select {
		case <-m.wake:
		case <-retry:
		case <-ctx.Done():
		}
		if t != nil {
			t.Stop()
		}
		if ctx.Err() != nil {
			return
		}
	}
}

// SlotPoll is how often an idle runner looks again at the jobs it passed
// over for want of a slot of their tenant.
const SlotPoll = time.Second

// Wake wakes a runner: a slot of Options.Slots was freed outside the
// manager.
func (m *Manager) Wake() { m.signal() }

// run checks one job of the queue.
func (m *Manager) run(r ref) {
	ctx := m.checkCtx
	log := m.o.Log.With("tenant", r.slug, "job_id", r.id)
	if err := m.o.DB.StartJob(ctx, r.tenantID, r.id); err != nil {
		if !errors.Is(err, store.ErrNotFound) { // deleted or expired meanwhile: nothing to do
			log.Error("job start", "error", err.Error())
		}
		return
	}
	j, err := m.o.DB.Job(ctx, r.tenantID, r.id)
	if err != nil {
		log.Error("job read", "error", err.Error())
		return
	}
	log = log.With("mode", j.Mode)
	dir := m.dir(r.slug, r.id)
	if j.Attempts > m.o.MaxAttempts {
		m.finish(log, j, nil, nil, fmt.Sprintf("gave up after %d attempts", m.o.MaxAttempts))
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, InvoiceFile))
	if err != nil {
		m.fail(log, j, "the input is missing from the buffer")
		return
	}
	cctx, cancel := context.WithTimeout(ctx, m.o.CheckTimeout)
	rep, err := m.check(cctx, log, checker.Request{Data: data, Language: j.Language, HTML: j.HTML, TenantID: j.TenantID, Mode: j.Mode, ID: j.ID})
	cancel()
	if err != nil {
		switch {
		case ctx.Err() != nil:
			log.Warn("job cut off by the shutdown; it is re-queued at the next start")
		case errors.Is(err, checker.ErrNoWorker) && m.o.NoWorkerWait > 0 && m.o.DB.Now().Sub(j.CreatedAt) < m.o.NoWorkerWait:
			// A check whose worker broke off may be what broke it: it
			// counts towards MaxAttempts, so such an invoice is not
			// sent to the workers again and again until NoWorkerWait.
			counted := errors.Is(err, checker.ErrWorkersFailed)
			if err := m.o.DB.RequeueJob(context.WithoutCancel(ctx), j.TenantID, j.ID, counted); err != nil {
				if !errors.Is(err, store.ErrNotFound) {
					log.Error("job requeue", "error", err.Error())
				}
				return
			}
			log.Warn("no healthy worker; the job waits for one", "retry_in", m.o.NoWorkerRetry.String())
			m.later(r)
		case errors.Is(err, context.DeadlineExceeded):
			m.finish(log, j, nil, nil, fmt.Sprintf("the check did not finish within %s", m.o.CheckTimeout))
		default:
			log.Error("job check", "error", err.Error())
			m.fail(log, j, "the check could not be done")
		}
		return
	}
	files, err := reportFiles(j.ID, rep, j.HTML)
	if err == nil {
		err = writeFiles(dir, files)
	}
	if err != nil {
		log.Error("job report", "error", err.Error())
		m.fail(log, j, "the report could not be stored")
		return
	}
	s := summary(rep)
	m.finish(log, j, rep, &s, "")
}

// errPanic is the error of a check that panicked.
var errPanic = errors.New("the check panicked")

// check runs the worker's check of a job. A panic of the check (a bug,
// perhaps triggered by the invoice) is the job's error instead of the end
// of the process: a runner's goroutine has no other recovery, so a panic
// stopped every tenant's checks and ran the job again at the next start,
// up to MaxAttempts crashes. checker.LocalWorker recovers the library's
// panics itself; this holds for any Worker.
func (m *Manager) check(ctx context.Context, log *slog.Logger, req checker.Request) (rep *invocheck.Report, err error) {
	defer func() {
		if p := recover(); p != nil {
			log.Error("job check panicked", "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
			rep, err = nil, fmt.Errorf("%w: %v", errPanic, p)
		}
	}()
	return m.o.Worker.Check(ctx, req)
}

// later puts r back into the queue after NoWorkerRetry, unless the
// manager stops first (the job stays queued in the table and is
// re-queued at the next start).
func (m *Manager) later(r ref) {
	m.mu.Lock()
	stop := m.runCtx
	m.waiting++
	m.pending[r.tenantID]++
	m.mu.Unlock()
	if stop == nil {
		stop = m.checkCtx
	}
	go func() {
		t := time.NewTimer(m.o.NoWorkerRetry)
		defer t.Stop()
		select {
		case <-stop.Done():
			m.mu.Lock()
			m.waiting--
			m.unpend(r.tenantID)
			m.mu.Unlock()
			return
		case <-t.C:
		}
		m.mu.Lock()
		m.waiting--
		m.push(r)
		m.mu.Unlock()
		m.signal()
	}()
}

// signal wakes a runner.
func (m *Manager) signal() {
	select {
	case m.wake <- struct{}{}:
	default: // every runner has a wake-up pending already
	}
}

// fail finishes j as failed by the server's fault and refunds it
// (Options.Refund).
func (m *Manager) fail(log *slog.Logger, j *store.Job, errText string) {
	if m.finish(log, j, nil, nil, errText) && m.o.Refund != nil {
		m.o.Refund(m.checkCtx, j.TenantID, j.CreatedAt)
	}
}

// finish records the end of a job: done with the summary, or failed with
// errText.
// It reports whether the job was recorded (not deleted or expired
// meanwhile).
func (m *Manager) finish(log *slog.Logger, j *store.Job, rep *invocheck.Report, s *store.Summary, errText string) bool {
	ctx := context.WithoutCancel(m.checkCtx)
	ttl, err := m.ttl(ctx, j.TenantID)
	if err != nil {
		ttl = m.o.TTL
	}
	var sum store.Summary
	if s != nil {
		sum = *s
	}
	err = m.o.DB.FinishJob(ctx, j.TenantID, j.ID, sum, errText, m.o.DB.Now().Add(ttl))
	switch {
	case errors.Is(err, store.ErrNotFound):
		// Deleted or expired while it ran: its files go too.
		os.RemoveAll(m.dir(j.TenantSlug, j.ID))
	case err != nil:
		log.Error("job finish", "error", err.Error())
	case errText != "":
		log.Warn("job failed", "error", errText)
	default:
		log.Info("job done", "verdict", rep.Verdict.String(), "duration", rep.Duration)
	}
	if err == nil && errText == "" && m.o.Done != nil {
		m.o.Done(j)
	}
	if err == nil && j.Mode == store.ModeCallback && m.o.Ended != nil {
		m.o.Ended()
	}
	return err == nil
}

func (m *Manager) sweeper(ctx context.Context) {
	defer m.wg.Done()
	// Once a start: the files a restore of main.db or a crash left
	// without their job (AH2).
	if n, err := m.SweepOrphans(ctx); err != nil && ctx.Err() == nil {
		m.o.Log.Error("buffer: files without their job", "error", err.Error())
	} else if n > 0 {
		m.o.Log.Info("buffer: files without their job removed", "jobs", n)
	}
	t := time.NewTicker(m.o.Sweep)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := m.SweepNow(ctx); err != nil {
				m.o.Log.Error("buffer sweep", "error", err.Error())
			}
		}
	}
}

// OrphanGrace is how old a job's directory in the buffer must be before
// SweepOrphans takes it for one without its job: a submission writes the
// files first and records the job right after.
const OrphanGrace = 10 * time.Minute

// SweepOrphans removes the directories of the buffer whose job has no row
// or is expired: after a restore of main.db, the jobs made since the
// backup, whose files no sweep removed since the sweeps go by the rows
// (the invoices stayed on the disk for good); after a crash between the
// files of a submission and its row, likewise. A tenant's directory whose
// slug has no tenant (one a restore forgot, AD4) is left. It returns the
// number of directories removed.
func (m *Manager) SweepOrphans(ctx context.Context) (int, error) {
	if m.o.Dir == "" {
		return 0, nil
	}
	tenants, err := os.ReadDir(m.o.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	removed := 0
	var errs []error
	cutoff := time.Now().Add(-OrphanGrace)
	for _, td := range tenants {
		if !td.IsDir() || ctx.Err() != nil {
			continue
		}
		t, err := m.o.DB.TenantBySlug(ctx, td.Name())
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return removed, err
		}
		f, err := os.Open(filepath.Join(m.o.Dir, td.Name()))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		// In chunks: a tenant's buffer may hold many jobs.
		for ctx.Err() == nil {
			entries, err := f.ReadDir(1000)
			for _, e := range entries {
				if !e.IsDir() || !validID.MatchString(e.Name()) {
					continue
				}
				if info, err := e.Info(); err != nil || info.ModTime().After(cutoff) {
					continue
				}
				j, err := m.o.DB.Job(ctx, t.ID, e.Name())
				if err != nil && !errors.Is(err, store.ErrNotFound) {
					errs = append(errs, err)
					continue
				}
				if err == nil && j.State != store.StateExpired {
					continue
				}
				if err := os.RemoveAll(m.dir(t.Slug, e.Name())); err != nil {
					errs = append(errs, err)
					continue
				}
				removed++
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					errs = append(errs, err)
				}
				break
			}
		}
		f.Close()
	}
	return removed, errors.Join(errs...)
}

// SweepBatch is the most jobs a sweep expires, or whose rows it
// deletes, in one transaction; it goes on batch by batch.
var SweepBatch = 1000

// DailyKeep is the number of days the daily check counts are kept.
const DailyKeep = 62

// ErrOverdue is the error of a job that was still queued at its expiry.
const ErrOverdue = "the job could not be checked before its expiry; submit it again"

// SweepNow fails the queued jobs past their expiry (so a callback still
// tells the client), expires the finished jobs past their expiry and
// removes their files, and deletes the rows of jobs expired longer than
// KeepExpired ago.
func (m *Manager) SweepNow(ctx context.Context) error {
	var errs []error
	overdue, err := m.o.DB.OverdueQueuedJobs(ctx, 1000)
	if err != nil {
		errs = append(errs, err)
	}
	ended := false
	for _, j := range overdue {
		ttl, err := m.ttl(ctx, j.TenantID)
		if err != nil {
			ttl = m.o.TTL
		}
		err = m.o.DB.FailQueuedJob(ctx, j.TenantID, j.ID, ErrOverdue, m.o.DB.Now().Add(ttl))
		switch {
		case errors.Is(err, store.ErrNotFound): // taken by a runner or deleted meanwhile
		case err != nil:
			errs = append(errs, err)
		default:
			m.drop(j.TenantID, j.ID)
			m.o.Log.Warn("job failed: still queued at its expiry", "tenant", j.TenantSlug, "job_id", j.ID, "mode", j.Mode)
			if m.o.Refund != nil {
				m.o.Refund(ctx, j.TenantID, j.CreatedAt)
			}
			ended = ended || j.Mode == store.ModeCallback
		}
	}
	if ended && m.o.Ended != nil {
		m.o.Ended()
	}
	// In batches, each its own transaction (AG3).
	expired := 0
	for ctx.Err() == nil {
		js, err := m.o.DB.ExpireJobs(ctx, SweepBatch)
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		for _, j := range js {
			if err := os.RemoveAll(m.dir(j.TenantSlug, j.ID)); err != nil {
				errs = append(errs, err)
			}
		}
		expired += len(js)
		if len(js) < SweepBatch {
			break
		}
	}
	purged, err := m.o.DB.PurgeExpiredJobs(ctx, m.o.DB.Now().Add(-m.o.KeepExpired), SweepBatch)
	if err != nil {
		errs = append(errs, err)
	}
	// The daily check counts of the tenant limits are kept for a while
	// for a look at them; only today's count is used.
	if _, err := m.o.DB.PurgeDailyBefore(ctx, m.o.DB.Now().AddDate(0, 0, -DailyKeep)); err != nil {
		errs = append(errs, err)
	}
	if expired > 0 || purged > 0 {
		m.o.Log.Info("buffer swept", "expired", expired, "purged", purged)
	}
	return errors.Join(errs...)
}

// Result is the JSON of a report: the report of the library with the id
// of the check and the explanation of the verdict. HTML holds the HTML
// report when it is asked for inline.
type Result struct {
	ID string `json:"id"`
	*invocheck.Report
	Explanation string `json:"explanation"`
	HTML        string `json:"html,omitempty"`
}

// NewResult returns the Result of rep, with an empty list of findings
// rather than null.
func NewResult(id string, rep *invocheck.Report) Result {
	if rep.Findings == nil {
		rep.Findings = []invocheck.Finding{}
	}
	return Result{ID: id, Report: rep, Explanation: rep.Explanation()}
}

// reportFiles returns report.json and, if withHTML and built, report.html.
func reportFiles(id string, rep *invocheck.Report, withHTML bool) (map[string][]byte, error) {
	b, err := json.Marshal(NewResult(id, rep))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{ReportFile: b}
	if withHTML && rep.HTML != nil {
		files[ReportHTMLFile] = rep.HTML
	}
	return files, nil
}

func summary(rep *invocheck.Report) store.Summary {
	valid, dur := rep.Valid, rep.Duration
	return store.Summary{
		Verdict: rep.Verdict.String(), Valid: &valid, Format: rep.Format.String(),
		EN16931: rep.EN16931, CIUS: rep.CIUS, Duration: &dur,
	}
}

// writeFiles writes files into dir, created with mode 0700.
func writeFiles(dir string, files map[string][]byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// cleanName keeps the base of a client's file name, at most 200 bytes of
// it; it is only shown, never used as a path.
func cleanName(s string) string {
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return strings.ToValidUTF8(s, "")
}

// Dir is the root of the buffer.
func (m *Manager) Dir() string { return m.o.Dir }
