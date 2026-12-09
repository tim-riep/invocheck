// Package jobs runs the checks of the server as jobs: every check, sync
// or asynchronous, is a row of the jobs table and the files in the
// buffer (package buffer), {tenant slug}/{job id}/ in data_dir/buffer or
// in the provider of buffer.provider, with the input (invoice.xml) and
// the reports (report.json, report.html).
//
// Asynchronous jobs wait in the jobs table, which is the queue (HA
// milestone H2): a fixed number of runners claims them (store.ClaimJob),
// so several gateways on one database share one queue and never check a
// job twice. The claim is fair between tenants (round robin by the turn
// of each tenant), so a tenant with a long backlog delays another
// tenant's job by at most one job per runner; a tenant at its limit of
// checks at once (Options.Slots) is passed over until one of its checks
// ends. A claimed job is held under a lease that its runner renews while
// the check runs; with Options.Shared, a job whose lease ran out (its
// gateway died) is queued again by whichever gateway leads the lease
// recovery. A sweeper expires finished jobs after the buffer TTL (per
// tenant overridable), removes their files, and later deletes their rows.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/buffer"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/measure"
	"github.com/tim-riep/invocheck/server/seal"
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
	// Buffer keeps the files of the jobs. Without it, the buffer is the
	// directory Dir (data_dir/buffer).
	Buffer *buffer.Buffer
	// Dir is the root of the buffer when Buffer is not set.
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
	// Ended, if set, is called when a callback job or a file of a batch
	// has ended (a delivery may be due).
	Ended func()
	// Done, if set, is called when a job is done (not failed), sync or
	// asynchronous; it must not block (retention archives in the
	// background).
	Done func(j *store.Job)
	// Slots, if set, bounds the checks of a tenant at once: a runner
	// takes a job of a tenant only if Acquire is true and calls Release
	// when the check ends (limits.Guard.Claims).
	Slots Slots
	// Shared says other processes may run jobs from the same database
	// (several gateways on PostgreSQL). Without it the manager is the only
	// one: its start queues every running job again at once (they were cut
	// off by its last stop). With it, a running job is queued again only
	// when its lease ran out, and a job cut off by a stop is queued again
	// at once for the other gateways.
	Shared bool
	// Lease is how long a claimed job stays held without a renewal
	// (default 30 s); the runner renews it every third of it.
	Lease time.Duration
	// Poll is how often an idle runner looks into the table for jobs it
	// was not woken for: submitted on another gateway, or passed over for
	// want of a slot (default SlotPoll).
	Poll time.Duration
	// Refund, if set, is called for a job that failed by the server's
	// fault (the check could not be done, the input or the report could
	// not be read or stored, at once or after MaxAttempts for an error
	// that may pass, still queued at its expiry), with the time
	// it was accepted: the tenant's daily count takes it back
	// (limits.Guard.RefundJob). A job whose check took too long or that
	// broke its workers MaxAttempts times is not refunded.
	Refund func(ctx context.Context, tenantID int64, accepted time.Time)
	Log    *slog.Logger
}

// Slots are the check slots of the tenants.
type Slots interface {
	// Acquire is called inside the claim's transaction: it must be quick
	// and must not wait for the database (limits.Guard.Claims takes the
	// limits read last and reads them again in the background).
	Acquire(tenantID int64) bool
	Release(tenantID int64)
}

// SharedSlots are Slots also counted across the gateways of a database
// (limits.Guard with Share): after a claim, the runner takes the slot
// there too (ShareSlot, outside the claim's transaction); if the tenant
// runs its limit of checks on all gateways together, the job goes back
// to the queue for SlotPoll.
type SharedSlots interface {
	Slots
	ShareSlot(ctx context.Context, tenantID int64) bool
}

// Manager owns the jobs.
type Manager struct {
	o Options
	// owner names this manager's leases of the jobs it claims.
	owner string

	mu sync.Mutex
	// reserved counts the places taken by submissions being written, all
	// and of each tenant: they are not in the table yet.
	reserved   int
	reservedOf map[int64]int
	wake       chan struct{}

	wg       sync.WaitGroup
	runCtx   context.Context // the context of Start: done, no new work
	checkCtx context.Context // the checks run under it; cancelled by Stop
	cancel   context.CancelFunc

	// expireFrom is the job after which the next sweep starts to expire
	// (nil: from the first): set where a sweep stopped for failed
	// removals, so the jobs whose files cannot be removed do not keep
	// the later ones from expiring (review BE1).
	expireFrom atomic.Pointer[store.Job]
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
	if o.Lease <= 0 {
		o.Lease = 30 * time.Second
	}
	if o.Poll <= 0 {
		o.Poll = SlotPoll
	}
	if o.Buffer == nil && o.Dir != "" {
		b, err := buffer.OpenDir(o.Dir)
		if err != nil {
			o.Log.Error("jobs: the buffer", "error", err.Error())
		}
		o.Buffer = b
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{o: o, owner: store.ProcessHolder() + "/" + httpx.NewID(), wake: make(chan struct{}, o.Runners),
		checkCtx: ctx, cancel: cancel, reservedOf: map[int64]int{}}
}

// Start starts the runners and, if Options.Sweep is positive, the
// sweeper. Without Options.Shared it first queues again the jobs its last
// stop cut off; with it, the lease recovery runs beside the runners. They
// take no new work once ctx is done; Stop waits for them.
func (m *Manager) Start(ctx context.Context) error {
	m.mu.Lock()
	m.runCtx = ctx
	m.mu.Unlock()
	if !m.o.Shared {
		n, err := m.o.DB.RequeueAllJobs(ctx)
		if err != nil {
			return fmt.Errorf("jobs: %w", err)
		}
		if n > 0 {
			m.o.Log.Info("jobs queued", "count", n)
		}
	} else {
		m.wg.Add(1)
		go m.recoverer(ctx)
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

// LeaseRecovery is the leader lease under which one gateway queues again
// the jobs whose lease ran out.
const LeaseRecovery = "jobs.leases"

// recoverer queues again, under the leader lease LeaseRecovery, the
// running jobs whose lease ran out, every third of a lease.
func (m *Manager) recoverer(ctx context.Context) {
	defer m.wg.Done()
	// At the stop the lease goes to another gateway at once, not after
	// it ran out.
	defer releaseLease(m.o.DB, LeaseRecovery)
	every := m.o.Lease / 3
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if lead, err := m.o.DB.Lead(ctx, LeaseRecovery, 3*every); err != nil || !lead {
			if err != nil && ctx.Err() == nil {
				m.o.Log.Error("jobs: lease recovery", "error", err.Error())
			}
			continue
		}
		n, err := m.o.DB.RequeueExpiredLeases(ctx)
		if err != nil {
			if ctx.Err() == nil {
				m.o.Log.Error("jobs: lease recovery", "error", err.Error())
			}
			continue
		}
		if n > 0 {
			m.o.Log.Warn("jobs whose lease ran out queued again", "count", n)
			m.signal()
		}
	}
}

// releaseLease gives the leader lease name up, if this process holds it.
func releaseLease(db *store.DB, name string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db.ReleaseLease(ctx, name, store.ProcessHolder())
}

// Stop waits for the runners until grace has passed, then cancels the
// checks in flight; their jobs stay running and are queued again at the
// next start (with Options.Shared: queued again at once). The context
// given to Start must be done before.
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

// Depth is the number of jobs waiting, for a runner or for a healthy
// worker, on every gateway.
func (m *Manager) Depth() int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	n, err := m.o.DB.QueuedCount(ctx, 0)
	if err != nil {
		m.o.Log.Error("jobs: queue depth", "error", err.Error())
	}
	return n
}

// TenantDepth is the number of the tenant's jobs waiting, for a runner
// or for a healthy worker, and being submitted.
func (m *Manager) TenantDepth(tenantID int64) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	n, err := m.o.DB.QueuedCount(ctx, tenantID)
	if err != nil {
		m.o.Log.Error("jobs: queue depth", "error", err.Error())
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return n + m.reservedOf[tenantID]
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
	// Origin is store.OriginMail for an attachment of a mail.
	Origin string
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
// and its refund. The queue is counted in the table, so it is the queue
// of every gateway on the database (two gateways admitting at once may
// overshoot it by the jobs being submitted).
func (m *Manager) Room(tenantID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.room(tenantID, 1)
}

// room is Room; m.mu is held. A database error leaves the room to
// Submit, whose insert then fails as well.
func (m *Manager) room(tenantID int64, n int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	all, err := m.o.DB.QueuedCount(ctx, 0)
	if err != nil {
		return nil
	}
	if all+m.reserved+n > m.o.Queue {
		return ErrQueueFull
	}
	if m.o.TenantQueue > 0 {
		if q, err := m.o.DB.QueuedCount(ctx, tenantID); err == nil && q+m.reservedOf[tenantID]+n > m.o.TenantQueue {
			return ErrTenantQueueFull
		}
	}
	return nil
}

// Submit records a poll job, writes its input to the buffer and queues
// it. ErrQueueFull if the queue is full.
func (m *Manager) Submit(ctx context.Context, s Submission) (*store.Job, error) {
	m.mu.Lock()
	if err := m.room(s.TenantID, 1); err != nil {
		m.mu.Unlock()
		return nil, err
	}
	m.reserved++
	m.reservedOf[s.TenantID]++
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.reserved--
		if m.reservedOf[s.TenantID]--; m.reservedOf[s.TenantID] <= 0 {
			delete(m.reservedOf, s.TenantID)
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
		InputName: cleanName(s.Name), Origin: s.Origin,
		// A job still queued at its expiry is failed by the sweeper
		// (and leaves the buffer a TTL later).
		ExpiresAt: m.o.DB.Now().Add(ttl),
	}
	if err := m.write(ctx, s.TenantID, s.TenantSlug, j.ID, map[string][]byte{InvoiceFile: s.Data}); err != nil {
		m.remove(ctx, s.TenantSlug, j.ID)
		return nil, err
	}
	if err := m.o.DB.CreateJob(ctx, j); err != nil {
		m.remove(ctx, s.TenantSlug, j.ID)
		return nil, err
	}
	m.signal()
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
	if err := m.write(ctx, s.TenantID, s.TenantSlug, id, files); err != nil {
		m.remove(ctx, s.TenantSlug, id)
		return nil, err
	}
	j := &store.Job{
		ID: id, TenantID: s.TenantID, TenantSlug: s.TenantSlug, Mode: store.ModeSync, State: store.StateDone,
		Language: rep.Language, HTML: s.HTML && rep.HTML != nil, InputSize: int64(len(s.Data)),
		InputName: cleanName(s.Name), Attempts: 1, ExpiresAt: m.o.DB.Now().Add(ttl), Summary: summary(s.TenantID, rep), Origin: s.Origin,
	}
	if err := m.o.DB.CreateJob(ctx, j); err != nil {
		m.remove(ctx, s.TenantSlug, id)
		return nil, err
	}
	if m.o.Done != nil {
		m.o.Done(j)
	}
	return j, nil
}

// Get returns the tenant's job. ErrNotFound if there is none, ErrExpired
// (with the job) if it is expired or finished and past its expiry.
func (m *Manager) Get(ctx context.Context, tenantID int64, id string) (*store.Job, error) {
	if !httpx.ValidID(id) {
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

// Sellers groups the tenant's done checks in the buffer by seller
// (store.DB.Sellers).
func (m *Manager) Sellers(ctx context.Context, tenantID int64, f store.SellerFilter) ([]store.Seller, int, error) {
	return m.o.DB.Sellers(ctx, tenantID, f)
}

// WeeklyTally is the store's tally of the tenant's week.
func (m *Manager) WeeklyTally(ctx context.Context, tenantID int64, week string, top int) (*store.Tally, error) {
	return m.o.DB.WeeklyTally(ctx, tenantID, week, top)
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
	// A queued job gives its place back with its row: the queue is
	// counted in the table. Past its row the job is gone, and a
	// deletion cannot be run again (404): files the buffer could not
	// remove (a shared provider out of reach) are logged and left to
	// the sweep of orphans (SweepOrphans), not answered as a deletion
	// that failed, which the panel did not audit (review BF3).
	if err := m.remove(ctx, j.TenantSlug, j.ID); err != nil {
		m.o.Log.Error("job deleted, its files left to the sweep of orphans", "tenant", j.TenantSlug, "job_id", j.ID, "error", err.Error())
	}
	return nil
}

// Open opens a file of the job (InvoiceFile, ReportFile, ReportHTMLFile)
// and returns a reader of it with its size. buffer.ErrNotFound (which is
// also fs.ErrNotExist) if the file is not in the buffer.
func (m *Manager) Open(ctx context.Context, j *store.Job, name string) (io.ReadCloser, int64, error) {
	if m.o.Buffer == nil {
		return nil, 0, errNoBuffer
	}
	return m.o.Buffer.Open(ctx, j.TenantID, j.TenantSlug, j.ID, name)
}

// errNoBuffer: the manager has no buffer (its directory could not be
// opened).
var errNoBuffer = errors.New("jobs: no buffer")

// write stores files of a job in the buffer. Slugs and ids are checked
// when they are made (and ids again in Get), so they are single path
// elements.
func (m *Manager) write(ctx context.Context, tenantID int64, slug, id string, files map[string][]byte) error {
	if m.o.Buffer == nil {
		return errNoBuffer
	}
	return m.o.Buffer.Write(ctx, tenantID, slug, id, files)
}

// remove removes the files of a job from the buffer, also when ctx is
// done.
func (m *Manager) remove(ctx context.Context, slug, id string) error {
	if m.o.Buffer == nil {
		return nil
	}
	return m.o.Buffer.Remove(context.WithoutCancel(ctx), slug, id)
}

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
		if ctx.Err() != nil {
			return
		}
		j, err := m.claim(ctx)
		if err == nil && !m.share(ctx, j) {
			continue
		}
		if err == nil {
			m.run(j)
			if m.o.Slots != nil {
				m.o.Slots.Release(j.TenantID)
				// A job of this tenant passed over for want of a slot
				// may run now.
				m.signal()
			}
			continue
		}
		if !errors.Is(err, store.ErrNotFound) && ctx.Err() == nil {
			m.o.Log.Error("job claim", "error", err.Error())
		}
		// Nothing to claim: a submission or a freed slot wakes a runner
		// (Wake); the poll finds jobs submitted on another gateway and
		// those passed over for want of a slot whose Slots do not wake.
		t := time.NewTimer(m.o.Poll)
		select {
		case <-m.wake:
		case <-t.C:
		case <-ctx.Done():
		}
		t.Stop()
	}
}

// claim claims the next job whose tenant has a free slot.
func (m *Manager) claim(ctx context.Context) (*store.Job, error) {
	var accept func(int64) bool
	held := int64(-1)
	if m.o.Slots != nil {
		accept = func(tenantID int64) bool {
			if held >= 0 { // a claim tried again: the slot of the first try goes back
				m.o.Slots.Release(held)
				held = -1
			}
			if !m.o.Slots.Acquire(tenantID) {
				return false
			}
			held = tenantID
			return true
		}
	}
	j, err := m.o.DB.ClaimJob(ctx, m.owner, m.o.Lease, accept)
	if err != nil && held >= 0 {
		m.o.Slots.Release(held)
	}
	return j, err
}

// share takes the slot of the claimed job j across the gateways
// (SharedSlots). If the tenant has none free, it releases the slot in
// memory and queues the job again (the attempt not counted) for any
// gateway to claim after SlotPoll, and reports false.
func (m *Manager) share(ctx context.Context, j *store.Job) bool {
	ss, ok := m.o.Slots.(SharedSlots)
	if !ok || ss.ShareSlot(ctx, j.TenantID) {
		return true
	}
	ss.Release(j.TenantID)
	err := m.o.DB.RequeueJob(context.WithoutCancel(ctx), j.TenantID, j.ID, m.owner, false, m.o.DB.Now().Add(SlotPoll))
	if err != nil && !gone(err) {
		m.o.Log.Error("job requeue", "job_id", j.ID, "error", err.Error())
	}
	// Wait a little: the job is not claimable before SlotPoll anyway.
	t := time.NewTimer(m.o.Poll)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
	return false
}

// SlotPoll is how often an idle runner looks again at the jobs it passed
// over for want of a slot of their tenant.
const SlotPoll = time.Second

// Wake wakes a runner: a slot of Options.Slots was freed outside the
// manager.
func (m *Manager) Wake() { m.signal() }

// run checks a job claimed from the queue, holding its lease meanwhile.
func (m *Manager) run(j *store.Job) {
	ctx := m.checkCtx
	log := m.o.Log.With("tenant", j.TenantSlug, "job_id", j.ID, "mode", j.Mode)
	if j.Attempts > m.o.MaxAttempts {
		m.finish(log, j, nil, nil, fmt.Sprintf("gave up after %d attempts", m.o.MaxAttempts))
		return
	}
	var data []byte
	err := errNoBuffer
	if m.o.Buffer != nil {
		data, err = m.o.Buffer.ReadFile(ctx, j.TenantID, j.TenantSlug, j.ID, InvoiceFile)
	}
	if err != nil {
		switch {
		case errors.Is(err, buffer.ErrNotFound):
			m.fail(log, j, "the input is missing from the buffer")
		case permanent(err):
			log.Error("job input", "error", err.Error())
			m.fail(log, j, "the input could not be read from the buffer")
		default:
			// A shared buffer out of reach for a moment, or the stop:
			// the input is there, the job is not failed for it.
			m.retry(ctx, log, j, err, "the input could not be read from the buffer")
		}
		return
	}
	cctx, cancel := context.WithTimeout(ctx, m.o.CheckTimeout)
	lost := m.hold(cctx, cancel, j)
	rep, err := m.check(cctx, log, checker.Request{Data: data, Language: j.Language, HTML: j.HTML, TenantID: j.TenantID, Mode: j.MeasureMode(), ID: j.ID})
	cancel()
	if lost() {
		// Deleted, or its lease ran out and the job is another
		// gateway's now: this check's result is not recorded.
		log.Warn("job lease lost; the check's result is dropped")
		return
	}
	if err != nil {
		switch {
		case ctx.Err() != nil && m.o.Shared:
			if err := m.o.DB.RequeueJob(context.WithoutCancel(ctx), j.TenantID, j.ID, m.owner, true, time.Time{}); err != nil && !gone(err) {
				log.Error("job requeue", "error", err.Error())
			}
			log.Warn("job cut off by the shutdown; it is queued again for the other gateways")
		case ctx.Err() != nil:
			log.Warn("job cut off by the shutdown; it is queued again at the next start")
		case errors.Is(err, checker.ErrNoWorker) && m.o.NoWorkerWait > 0 && m.o.DB.Now().Sub(j.CreatedAt) < m.o.NoWorkerWait:
			// A check whose worker broke off may be what broke it: it
			// counts towards MaxAttempts, so such an invoice is not
			// sent to the workers again and again until NoWorkerWait.
			counted := errors.Is(err, checker.ErrWorkersFailed)
			notBefore := m.o.DB.Now().Add(m.o.NoWorkerRetry)
			if err := m.o.DB.RequeueJob(context.WithoutCancel(ctx), j.TenantID, j.ID, m.owner, counted, notBefore); err != nil {
				if !gone(err) {
					log.Error("job requeue", "error", err.Error())
				}
				return
			}
			log.Warn("no healthy worker; the job waits for one", "retry_in", m.o.NoWorkerRetry.String())
			m.later(j)
		case errors.Is(err, context.DeadlineExceeded):
			m.finish(log, j, nil, nil, fmt.Sprintf("the check did not finish within %s", m.o.CheckTimeout))
		default:
			log.Error("job check", "error", err.Error())
			m.fail(log, j, "the check could not be done")
		}
		return
	}
	// The lease may have run out unnoticed between two renewals (a
	// stalled process, a database out of reach): the files are another
	// gateway's then, which may have written them already.
	if err := m.o.DB.RenewJobLease(context.WithoutCancel(ctx), j.TenantID, j.ID, m.owner, m.o.Lease); errors.Is(err, store.ErrNotFound) {
		log.Warn("job lease lost; the check's result is dropped")
		return
	}
	files, err := reportFiles(j.ID, rep, j.HTML)
	if err == nil {
		err = m.write(context.WithoutCancel(ctx), j.TenantID, j.TenantSlug, j.ID, files)
	}
	if err != nil {
		if permanent(err) {
			log.Error("job report", "error", err.Error())
			m.fail(log, j, "the report could not be stored")
			return
		}
		m.retry(ctx, log, j, err, "the report could not be stored")
		return
	}
	s := summary(j.TenantID, rep)
	m.finish(log, j, rep, &s, "")
}

// permanent reports whether err, of the buffer, stays when the job is
// tried again: no buffer, or a sealed file that cannot be opened (no
// master keys, damaged, an unknown version). Others (a shared buffer's
// provider or the database of the data keys out of reach) may pass.
func permanent(err error) bool {
	return errors.Is(err, errNoBuffer) || errors.Is(err, seal.ErrNoKeys) || errors.Is(err, seal.ErrTampered) ||
		errors.Is(err, seal.ErrFormat)
}

// retry handles a job whose input could not be read or whose report could
// not be stored for an error that may pass (err): cut off by the stop, it
// is left as a check cut off is (queued again for the other gateways if
// shared, else at the next start); otherwise it is queued again, counted
// as an attempt, for after NoWorkerRetry, unless it had its MaxAttempts:
// then it fails with errText (refunded). Before, such a job failed at
// once: a moment of a shared buffer's provider (S3, SFTP) out of reach,
// or a stop while it read, failed the client's invoice for good.
func (m *Manager) retry(ctx context.Context, log *slog.Logger, j *store.Job, err error, errText string) {
	if ctx.Err() != nil {
		if m.o.Shared {
			if err := m.o.DB.RequeueJob(context.WithoutCancel(ctx), j.TenantID, j.ID, m.owner, true, time.Time{}); err != nil && !gone(err) {
				log.Error("job requeue", "error", err.Error())
			}
		}
		log.Warn("job cut off by the shutdown; it is queued again", "error", err.Error())
		return
	}
	if j.Attempts >= m.o.MaxAttempts {
		log.Error(errText, "error", err.Error(), "attempts", j.Attempts)
		m.fail(log, j, errText)
		return
	}
	if err := m.o.DB.RequeueJob(context.WithoutCancel(ctx), j.TenantID, j.ID, m.owner, true, m.o.DB.Now().Add(m.o.NoWorkerRetry)); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			// Deleted while it ran, as in finish: a file of the report
			// stored before the one that failed would stay in the
			// buffer without its job until the next start (review BB1).
			m.remove(ctx, j.TenantSlug, j.ID)
		case !gone(err):
			log.Error("job requeue", "error", err.Error())
		}
		return
	}
	log.Warn(errText+"; the job is tried again", "error", err.Error(), "attempts", j.Attempts, "retry_in", m.o.NoWorkerRetry.String())
	m.later(j)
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

// hold renews the lease of the claimed job j every third of a lease
// while ctx (the check's) lasts. Once a renewal finds the lease lost (the
// job was deleted, or the lease ran out and another gateway took it), it
// cancels the check; lost then reports true.
func (m *Manager) hold(ctx context.Context, cancel context.CancelFunc, j *store.Job) (lost func() bool) {
	var gone atomic.Bool
	go func() {
		t := time.NewTicker(m.o.Lease / 3)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			err := m.o.DB.RenewJobLease(ctx, j.TenantID, j.ID, m.owner, m.o.Lease)
			if errors.Is(err, store.ErrNotFound) {
				gone.Store(true)
				cancel()
				return
			}
			if err != nil && ctx.Err() == nil {
				m.o.Log.Error("job lease renewal", "job_id", j.ID, "error", err.Error())
			}
		}
	}()
	return gone.Load
}

// later lets the job, queued again to wait for a healthy worker, be
// claimed after NoWorkerRetry, unless the manager stops first (the job
// stays queued in the table: the next start, or another gateway after
// the wait, takes it).
func (m *Manager) later(j *store.Job) {
	m.mu.Lock()
	stop := m.runCtx
	m.mu.Unlock()
	if stop == nil {
		stop = m.checkCtx
	}
	go func() {
		t := time.NewTimer(m.o.NoWorkerRetry)
		defer t.Stop()
		select {
		case <-stop.Done():
			return
		case <-t.C:
		}
		if err := m.o.DB.ReadyJob(context.WithoutCancel(stop), j.TenantID, j.ID); err != nil {
			m.o.Log.Error("job ready", "job_id", j.ID, "error", err.Error())
		}
		m.signal()
	}()
}

// gone reports whether err says the job is no longer this process's to
// change: deleted or expired, or its lease lost to another process.
func gone(err error) bool {
	return errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrLeaseLost)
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
	err = m.o.DB.FinishJob(ctx, j.TenantID, j.ID, m.owner, sum, errText, m.o.DB.Now().Add(ttl))
	switch {
	case errors.Is(err, store.ErrLeaseLost):
		// The lease ran out and another gateway took the job: the job
		// and its files are that gateway's, so neither is touched.
		log.Warn("job lease lost; the check's result is dropped")
	case errors.Is(err, store.ErrNotFound):
		// Deleted or expired while it ran: its files go too.
		m.remove(ctx, j.TenantSlug, j.ID)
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
	if err == nil && (j.Mode == store.ModeCallback || j.BatchID != "") && m.o.Ended != nil {
		m.o.Ended()
	}
	return err == nil
}

// LeaseSweep is the leader lease under which one gateway of a shared
// database runs the buffer's expiry sweep.
const LeaseSweep = "jobs.sweep"

func (m *Manager) sweeper(ctx context.Context) {
	defer m.wg.Done()
	if m.o.Shared {
		defer releaseLease(m.o.DB, LeaseSweep)
	}
	// At a start: the files a restore of main.db or a crash left
	// without their job (AH2); and then every OrphanSweep by the
	// sweeping gateway: the files of a job deleted, or expired before
	// BD1, whose removal failed (a shared provider out of reach) stayed
	// until the next start, which may be months away.
	orphans := func() {
		if n, err := m.SweepOrphans(ctx); err != nil && ctx.Err() == nil {
			m.o.Log.Error("buffer: files without their job", "error", err.Error())
		} else if n > 0 {
			m.o.Log.Info("buffer: files without their job removed", "jobs", n)
		}
	}
	orphans()
	lastOrphans := time.Now()
	t := time.NewTicker(m.o.Sweep)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if m.o.Shared {
				// One gateway of a shared database sweeps (H6); the
				// sweep is idempotent, so an error of the lease lets
				// it run.
				lead, err := m.o.DB.Lead(ctx, LeaseSweep, 3*m.o.Sweep)
				if err == nil && !lead {
					continue
				}
			}
			if err := m.SweepNow(ctx); err != nil {
				m.o.Log.Error("buffer sweep", "error", err.Error())
			}
			if time.Since(lastOrphans) >= OrphanSweep {
				orphans()
				lastOrphans = time.Now()
			}
		}
	}
}

// OrphanSweep is how often the sweeping gateway removes the buffer's
// files without their job (SweepOrphans) beside the start; a variable
// for the tests.
var OrphanSweep = 6 * time.Hour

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
	if m.o.Buffer == nil {
		return 0, nil
	}
	cutoff := time.Now().Add(-OrphanGrace)
	// What crashed writes left (temporary files of an fs or sftp
	// provider), as old.
	if _, err := m.o.Buffer.RemoveTemps(ctx, cutoff); err != nil {
		m.o.Log.Warn("buffer: temporary files", "error", err.Error())
	}
	removed := 0
	var errs []error
	tenants := map[string]*store.Tenant{}
	err := m.o.Buffer.Jobs(ctx, func(bj buffer.Job) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !httpx.ValidID(bj.ID) || bj.Modified.After(cutoff) {
			return nil
		}
		t, ok := tenants[bj.Slug]
		if !ok {
			var err error
			t, err = m.o.DB.TenantBySlug(ctx, bj.Slug)
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
			tenants[bj.Slug] = t // nil: no tenant of the slug
		}
		if t == nil {
			return nil
		}
		j, err := m.o.DB.Job(ctx, t.ID, bj.ID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			errs = append(errs, err)
			return nil
		}
		if err == nil && j.State != store.StateExpired {
			return nil
		}
		if err := m.remove(ctx, t.Slug, bj.ID); err != nil {
			errs = append(errs, err)
			return nil
		}
		removed++
		return nil
	})
	if err != nil {
		errs = append(errs, err)
	}
	return removed, errors.Join(errs...)
}

// jobBefore reports whether a comes before b in the order of
// ExpiringJobs (expiry in seconds, then id).
func jobBefore(a, b *store.Job) bool {
	ea, eb := a.ExpiresAt.Unix(), b.ExpiresAt.Unix()
	return ea < eb || ea == eb && a.ID < b.ID
}

// maxRemoveErrors is the most removals of expired jobs' files that may
// fail in one sweep before it leaves the rest to the next.
const maxRemoveErrors = 20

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
			m.o.Log.Warn("job failed: still queued at its expiry", "tenant", j.TenantSlug, "job_id", j.ID, "mode", j.Mode)
			if m.o.Refund != nil {
				m.o.Refund(ctx, j.TenantID, j.CreatedAt)
			}
			ended = ended || j.Mode == store.ModeCallback || j.BatchID != ""
		}
	}
	if ended && m.o.Ended != nil {
		m.o.Ended()
	}
	// In batches, each marked in its own transaction (AG3). A job is
	// expired once its files are removed: expired first, a job whose
	// files the buffer could not remove (a shared provider out of
	// reach) was never swept again, and the client's invoice stayed in
	// the buffer past its TTL until the next start's sweep of orphans.
	// Now it stays finished past its expiry (served as expired) and the
	// next sweep tries again. After maxRemoveErrors failures the rest
	// waits for the next sweep: the provider is down, and each removal
	// would wait for its timeout.
	// A sweep stopped for failed removals leaves a mark, and the next
	// one starts after it: the same jobs, whose files cannot be removed
	// for good (a directory the server may not write), would otherwise
	// stop each sweep before any later job expired (review BE1). A sweep
	// that gets to the last job goes on at the first, up to the mark,
	// and the next starts at the first again.
	expired, failed := 0, 0
	start := m.expireFrom.Load()
	after, wrapped := start, false
	var tried *store.Job
	for ctx.Err() == nil && failed < maxRemoveErrors {
		js, err := m.o.DB.ExpiringJobs(ctx, after, SweepBatch)
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		var gone []string
		end := len(js) < SweepBatch
		for _, j := range js {
			if failed >= maxRemoveErrors {
				break
			}
			if wrapped && jobBefore(start, j) {
				end = true
				break
			}
			tried = j
			if err := m.remove(ctx, j.TenantSlug, j.ID); err != nil {
				failed++
				errs = append(errs, err)
				continue
			}
			gone = append(gone, j.ID)
		}
		if err := m.o.DB.MarkExpired(context.WithoutCancel(ctx), gone); err != nil {
			return errors.Join(append(errs, err)...)
		}
		expired += len(gone)
		if end {
			if start == nil || wrapped {
				break
			}
			after, wrapped = nil, true
			continue
		}
		after = js[len(js)-1]
	}
	switch {
	case failed >= maxRemoveErrors:
		m.expireFrom.Store(tried)
	case ctx.Err() == nil:
		m.expireFrom.Store(nil)
	}
	if failed >= maxRemoveErrors {
		errs = append(errs, fmt.Errorf("jobs: %d removals failed; the other expired jobs wait for the next sweep", failed))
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
	// The weekly tallies of the summary mails (store.WeeklyKeep weeks).
	if _, err := m.o.DB.PurgeWeeklyBefore(ctx, m.o.DB.Now().AddDate(0, 0, -7*store.WeeklyKeep)); err != nil {
		errs = append(errs, err)
	}
	// Expired share links of the reports (a job's go with its row).
	if _, err := m.o.DB.DeleteExpiredShares(ctx, SweepBatch); err != nil {
		errs = append(errs, err)
	}
	// A batch's row goes once its jobs are gone.
	if _, err := m.o.DB.PurgeBatches(ctx, m.o.DB.Now().Add(-m.o.KeepExpired)); err != nil {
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

func summary(tenantID int64, rep *invocheck.Report) store.Summary {
	valid, dur := rep.Valid, rep.Duration
	return store.Summary{
		Verdict: rep.Verdict.String(), Valid: &valid, Format: rep.Format.String(),
		EN16931: rep.EN16931, CIUS: rep.CIUS, Duration: &dur,
		Key: measure.FromReport(tenantID, "", rep).KeyHash, Invoice: invoiceFacts(rep), Rules: fatalRules(rep),
	}
}

// fatalRules returns the rules of the fatal findings of rep, a finding
// without a rule by its source ("schema"); the store keeps each once.
func fatalRules(rep *invocheck.Report) []string {
	var rs []string
	for _, f := range rep.Findings {
		if f.Severity != invocheck.Fatal {
			continue
		}
		if f.Rule != "" {
			rs = append(rs, f.Rule)
		} else {
			rs = append(rs, f.Source.String())
		}
	}
	return rs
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
	// Control characters go too: a NUL byte made PostgreSQL refuse the
	// job (500), and a name is only shown.
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
}

// Dir is the root of the buffer if it is a directory, else "".
func (m *Manager) Dir() string {
	if m.o.Buffer == nil {
		return m.o.Dir
	}
	return m.o.Buffer.Dir()
}

// Buffer is the buffer of the jobs' files (nil if its directory could
// not be opened).
func (m *Manager) Buffer() *buffer.Buffer { return m.o.Buffer }
