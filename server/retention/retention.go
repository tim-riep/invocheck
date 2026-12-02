// Package retention archives the input and the reports of finished jobs
// for the tenants that have retention on (retention_days > 0), in the
// tenant's storage provider under {slug}/{yyyy}/{mm}/{dd}/{job id}/, and
// deletes the archives when they expire.
//
// A job is archived when it is done (Archive, called in the background
// through Enqueue); the hourly sweep archives the done jobs whose
// archiving was missed, applies a shorter retention to the existing
// archives, deletes the expired archives and keeps the usage of each
// tenant (bytes and objects) up to date. Switching retention off stops new
// archives; the existing ones stay until their expiry (decision D13).
package retention

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/buffer"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

// Files are the files of a job that are archived, if the buffer has them
// (the HTML report only exists when it was asked for).
var Files = []string{"invoice.xml", "report.json", "report.html"}

// Options configure a Manager.
type Options struct {
	DB    *store.DB
	Blobs *blob.Registry
	// Keys, if set, seal the objects of new archives with the tenant's
	// data key (encryption at rest); without, objects are stored plain
	// and sealed ones do not open.
	Keys *seal.Keys
	// Buffer is the job buffer the files of the jobs are archived and
	// exported from. Without it, the buffer is the directory BufferDir
	// (data_dir/buffer).
	Buffer *buffer.Buffer
	// BufferDir is the root of the job buffer when Buffer is not set.
	BufferDir string
	// Shared runs the sweep only under the leader lease LeaseSweep:
	// several gateways share the database and the buffer (PostgreSQL).
	Shared bool
	// TempDir is where exports are written before they are handed out
	// (data_dir); default the parent of BufferDir.
	TempDir string
	// Sweep is the interval of the sweeper (default an hour).
	Sweep time.Duration
	// Concurrency is the most archivings at once in the background
	// (default 2); Queue the most waiting (default 1000; beyond it a job
	// is left to the next sweep).
	Concurrency, Queue int
	Log                *slog.Logger
}

// Manager archives jobs and sweeps the archives.
type Manager struct {
	o     Options
	queue chan *store.Job
	wg    sync.WaitGroup
	// sweepMu keeps two sweeps (the timer and a recount) apart.
	sweepMu sync.Mutex
	// busy are the jobs being archived: the background archivers and the
	// sweep may take the same job, and the one that fails would delete
	// the objects of the one that succeeded (the keys are the same).
	busyMu sync.Mutex
	busy   map[string]bool
	// countMu keeps a recount of a tenant apart from the archivings and
	// deletions that change what it counts: they hold it shared from
	// their first object to the change of the usage, a recount holds it
	// exclusively from listing a tenant's objects to setting its usage.
	// Otherwise an archive put after the listing and added before the
	// recount's SetUsage would be lost from the usage. (Deletions run in
	// the sweep, which sweepMu keeps from a recount already; they take
	// the lock so that this holds wherever they are called from.)
	countMu sync.RWMutex
	// exporting are the tenants whose export is being written or handed
	// out (MaxExports at most; BeginExport).
	exportMu  sync.Mutex
	exporting map[int64]bool
	// holder names this manager's export leases.
	holder string
}

// New returns a Manager; Start starts its background work.
func New(o Options) *Manager {
	if o.Sweep <= 0 {
		o.Sweep = time.Hour
	}
	if o.Concurrency < 1 {
		o.Concurrency = 2
	}
	if o.Queue < 1 {
		o.Queue = 1000
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Buffer == nil && o.BufferDir != "" {
		b, err := buffer.OpenDir(o.BufferDir)
		if err != nil {
			o.Log.Error("retention: the buffer", "error", err.Error())
		}
		o.Buffer = b
	}
	if o.TempDir == "" && o.BufferDir != "" {
		o.TempDir = filepath.Dir(o.BufferDir)
	}
	var r [8]byte
	rand.Read(r[:])
	return &Manager{o: o, queue: make(chan *store.Job, o.Queue), busy: map[string]bool{}, exporting: map[int64]bool{},
		holder: store.ProcessHolder() + "/" + hex.EncodeToString(r[:])}
}

// Start starts the archivers and the sweeper (the first sweep at once).
// They stop when ctx is done; Wait waits for them. It removes the
// temporary files of exports a crash or a kill left behind first.
func (m *Manager) Start(ctx context.Context) {
	m.removeStaleExports()
	for range m.o.Concurrency {
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case j := <-m.queue:
					if err := m.Archive(ctx, j); err != nil && ctx.Err() == nil {
						m.o.Log.Error("archive", "tenant", j.TenantSlug, "job_id", j.ID, "error", err.Error())
					}
				}
			}
		}()
	}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		t := time.NewTicker(m.o.Sweep)
		defer t.Stop()
		if m.o.Shared {
			// At the stop the lease goes to another gateway at once.
			defer func() {
				rctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				m.o.DB.ReleaseLease(rctx, LeaseSweep, store.ProcessHolder())
			}()
		}
		for {
			if m.lead(ctx) {
				if _, err := m.SweepNow(ctx); err != nil && ctx.Err() == nil {
					m.o.Log.Error("retention sweep", "error", err.Error())
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// LeaseSweep is the leader lease under which one gateway of a shared
// database runs the retention sweep (HA milestone H6).
const LeaseSweep = "retention.sweep"

// SweepGrace is how long ago a job must have finished before the sweep
// of a shared database archives it: until then the gateway that ran it
// archives it (Enqueue). The two would otherwise put the same objects at
// once, and the one whose provider failed midway deleted again what it
// had put, which were the other's objects of a recorded archive. In one
// process the two are kept apart by the jobs being archived (claim).
const SweepGrace = 10 * time.Minute

// lead reports whether this process runs the sweep now: always on its
// own database; with Options.Shared, while it holds LeaseSweep (three
// sweep intervals, renewed by each sweep). The sweep is idempotent, so a
// database error lets it run rather than skip.
func (m *Manager) lead(ctx context.Context) bool {
	if !m.o.Shared {
		return true
	}
	ok, err := m.o.DB.Lead(ctx, LeaseSweep, 3*m.o.Sweep)
	if err != nil {
		if ctx.Err() == nil {
			m.o.Log.Warn("retention sweep: the lease", "error", err.Error())
		}
		return true
	}
	return ok
}

// Wait waits for the background work after the context of Start is done.
func (m *Manager) Wait() { m.wg.Wait() }

// Enqueue archives the job in the background if its tenant has retention
// on. It does not block: with the queue full, the next sweep archives the
// job.
func (m *Manager) Enqueue(j *store.Job) {
	select {
	case m.queue <- j:
	default:
		m.o.Log.Warn("archive queue full; the job is archived by the next sweep", "tenant", j.TenantSlug, "job_id", j.ID)
	}
}

// Prefix is the key prefix of a job's archive.
func Prefix(slug string, finished time.Time, jobID string) string {
	f := finished.UTC()
	return fmt.Sprintf("%s/%04d/%02d/%02d/%s/", slug, f.Year(), int(f.Month()), f.Day(), jobID)
}

// Archive copies the files of the done job from the buffer to its
// tenant's provider and records the archive, if the tenant has retention
// on; otherwise it does nothing. A job archived already is left as it is.
func (m *Manager) Archive(ctx context.Context, job *store.Job) error {
	if err := m.archive(ctx, job, nil); !errors.Is(err, errBusy) {
		return err
	}
	return nil // the other archiving records it, or the next sweep
}

// ProviderError is the failure of a storage provider to take an object
// of an archive (as opposed to a problem with the job or its files).
type ProviderError struct {
	Provider string
	Err      error
}

func (e *ProviderError) Error() string { return "provider " + e.Provider + ": " + e.Err.Error() }
func (e *ProviderError) Unwrap() error { return e.Err }

// errSkipped: the job's provider failed earlier in the same sweep.
var errSkipped = errors.New("retention: provider failed earlier in this sweep")

// errBusy: the job is being archived by another goroutine.
var errBusy = errors.New("retention: the job is being archived already")

// claim marks the job as being archived; false if it is already.
func (m *Manager) claim(id string) bool {
	m.busyMu.Lock()
	defer m.busyMu.Unlock()
	if m.busy[id] {
		return false
	}
	m.busy[id] = true
	return true
}

func (m *Manager) release(id string) {
	m.busyMu.Lock()
	delete(m.busy, id)
	m.busyMu.Unlock()
}

// archive is Archive; a job whose provider is in skip is not tried.
func (m *Manager) archive(ctx context.Context, job *store.Job, skip map[string]bool) error {
	t, err := m.o.DB.Tenant(ctx, job.TenantID)
	if err != nil {
		return err
	}
	if t.RetentionDays <= 0 {
		return nil
	}
	// The row as it is now: the state and the summary of the finished job.
	j, err := m.o.DB.Job(ctx, job.TenantID, job.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil // deleted meanwhile
	}
	if err != nil {
		return err
	}
	if j.State != store.StateDone {
		return nil
	}
	if !m.claim(j.ID) {
		return errBusy
	}
	defer m.release(j.ID)
	if _, err := m.o.DB.ArchiveOfJob(ctx, j.TenantID, j.ID); err == nil {
		return nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	bs, provider, err := m.o.Blobs.Get(t.BlobProvider)
	if err != nil {
		return err
	}
	if skip[provider] {
		return errSkipped
	}
	m.countMu.RLock()
	defer m.countMu.RUnlock()
	finished := m.o.DB.Now()
	if j.FinishedAt != nil {
		finished = *j.FinishedAt
	}
	prefix := Prefix(t.Slug, finished, j.ID)
	var files []string
	var size int64
	// undo deletes the objects put so far: an archive without its row
	// is not served, deleted at its date or exported, and counts in the
	// usage of the slug's next tenant.
	undo := func() {
		// Another gateway's archiving of the job put the same keys and
		// recorded them: they are its objects now.
		if _, err := m.o.DB.ArchiveOfJob(context.WithoutCancel(ctx), j.TenantID, j.ID); err == nil {
			return
		}
		for _, f := range files {
			bs.Delete(context.WithoutCancel(ctx), prefix+f)
		}
	}
	for _, name := range Files {
		n, err := m.put(ctx, bs, t, j.ID, name, prefix+name, provider)
		if errors.Is(err, fs.ErrNotExist) {
			if name == "report.html" {
				continue
			}
			err = fmt.Errorf("%s is not in the buffer", name)
		}
		if err != nil {
			undo()
			return fmt.Errorf("retention: %s: %w", j.ID, err)
		}
		files = append(files, name)
		size += n
	}
	a := &store.Archive{
		TenantID: t.ID, JobID: j.ID, Provider: provider, KeyPrefix: prefix, Files: files, Objects: len(files),
		Size: size, Mode: j.Mode, InputName: j.InputName, Verdict: j.Summary.Verdict,
		CreatedAt: m.o.DB.Now().UTC().Truncate(time.Second), Encrypted: m.o.Keys != nil,
	}
	a.ExpiresAt = a.CreatedAt.Add(time.Duration(t.RetentionDays) * 24 * time.Hour)
	// Its objects are put: the row is recorded also when the process
	// stops meanwhile, rather than the objects deleted again (undo).
	err = m.o.DB.CreateArchive(context.WithoutCancel(ctx), a)
	if errors.Is(err, store.ErrConflict) {
		// Archived at the same time by the sweep: the same keys, the
		// same content.
		return nil
	}
	if err != nil {
		// Its row could not be recorded: the tenant was deleted
		// meanwhile (by the CLI, which takes no lock of this process),
		// or the database failed; the next sweep archives it again
		// (AF2).
		undo()
		return err
	}
	m.o.Log.Info("job archived", "tenant", t.Slug, "job_id", j.ID, "provider", provider, "bytes", size, "expires_at", a.ExpiresAt)
	return nil
}

// put copies the file at path to key, sealed with the tenant's data key
// if encryption is on, and returns the size of the stored object; an
// error of the provider is a *ProviderError.
func (m *Manager) put(ctx context.Context, bs blob.Store, t *store.Tenant, jobID, name, key, provider string) (int64, error) {
	if m.o.Buffer == nil {
		return 0, fs.ErrNotExist
	}
	f, size, err := m.o.Buffer.Open(ctx, t.ID, t.Slug, jobID, name)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	if m.o.Keys != nil {
		n, err := m.o.Keys.Put(ctx, bs, t.ID, key, f, size)
		if err != nil {
			return 0, &ProviderError{Provider: provider, Err: err}
		}
		return n, nil
	}
	n, err := seal.PutPlain(ctx, bs, key, f, size)
	if err != nil {
		return 0, &ProviderError{Provider: provider, Err: err}
	}
	return n, nil
}

// ErrPlainObject: an object of an encrypted archive is not sealed: put
// there in its place by someone with access to the provider.
var ErrPlainObject = fmt.Errorf("retention: an object of an encrypted archive is stored in the clear: %w", seal.ErrTampered)

// openObject opens the object at key of the archive a in bs and returns
// a reader of its plaintext and the plaintext's size: a sealed object is
// decrypted (a read fails with seal.ErrTampered where it does not
// authenticate), a plain one is read as it is unless the archive is
// encrypted (ErrPlainObject).
func (m *Manager) openObject(ctx context.Context, a *store.Archive, bs blob.Store, key string) (io.ReadCloser, int64, error) {
	rc, n, sealed, err := seal.Open(ctx, m.o.Keys, bs, a.TenantID, key)
	if err != nil {
		return nil, 0, err
	}
	if !sealed && a.Encrypted {
		rc.Close()
		return nil, 0, ErrPlainObject
	}
	return rc, n, nil
}

// maxSweepErrors is the most errors a sweep returns one by one.
const maxSweepErrors = 20

// SweepResult is what a sweep did.
type SweepResult struct {
	Archived, Shortened, Deleted int
}

// SweepNow archives the jobs whose archiving was missed, shortens the
// expiry of archives to the tenant's current retention days, and deletes
// the expired archives.
func (m *Manager) SweepNow(ctx context.Context) (SweepResult, error) {
	m.sweepMu.Lock()
	defer m.sweepMu.Unlock()
	var res SweepResult
	// The first errors are returned, the rest counted: a sweep may meet
	// thousands of jobs whose files are gone.
	var errs []error
	more := 0
	addErr := func(err error) {
		if len(errs) < maxSweepErrors {
			errs = append(errs, err)
		} else {
			more++
		}
	}
	// A provider that fails is not tried again in this sweep: when it is
	// down, each of its jobs would wait for its timeout, and the
	// deletions below would wait for all of them. The jobs are read page
	// by page past those that could not be archived, so a page of them
	// does not keep the jobs of other providers from their archive.
	down := map[string]bool{}
	skipped := 0
	now := m.o.DB.Now()
	var lastJob *store.Job
	for ctx.Err() == nil {
		var missed []*store.Job
		var err error
		if lastJob == nil {
			missed, err = m.o.DB.UnarchivedJobs(ctx, 1000)
		} else {
			missed, err = m.o.DB.UnarchivedJobsAfter(ctx, lastJob, 1000)
		}
		if err != nil {
			return res, err
		}
		for _, j := range missed {
			if m.o.Shared && j.FinishedAt != nil && now.Sub(*j.FinishedAt) < SweepGrace {
				// Its gateway archives it (Enqueue); the next sweep
				// takes it if that failed.
				continue
			}
			err := m.archive(ctx, j, down)
			var pe *ProviderError
			switch {
			case errors.Is(err, errSkipped):
				skipped++
				continue
			case errors.Is(err, errBusy):
				continue
			case errors.As(err, &pe):
				down[pe.Provider] = true
			}
			if err != nil {
				addErr(err)
				continue
			}
			res.Archived++
		}
		if len(missed) < 1000 {
			break
		}
		lastJob = missed[len(missed)-1]
	}
	if skipped > 0 {
		m.o.Log.Warn("retention: jobs left for the next sweep, their provider failed", "jobs", skipped)
	}
	tenants, err := m.o.DB.Tenants(ctx)
	if err != nil {
		return res, err
	}
	for _, t := range tenants {
		// Off (0) keeps the archives until their date (D13); fewer days
		// shorten them.
		if t.RetentionDays <= 0 {
			continue
		}
		n, err := m.o.DB.ShortenArchives(ctx, t.ID, t.RetentionDays)
		if err != nil {
			addErr(err)
		}
		res.Shortened += int(n)
	}
	// The expired archives, page by page past those that could not be
	// deleted: a provider that fails is not tried again in this sweep
	// (each of its archives would wait for its timeout), and its archives
	// do not keep the later ones of other providers beyond their date.
	// A provider that failed to take objects above may still delete
	// them (a full quota): it is tried again here.
	var last *store.Archive
	skipped, down = 0, map[string]bool{}
	for ctx.Err() == nil {
		var due []*store.Archive
		if last == nil {
			due, err = m.o.DB.DueArchives(ctx, 100)
		} else {
			due, err = m.o.DB.DueArchivesAfter(ctx, last, 100)
		}
		if err != nil {
			addErr(err)
			break
		}
		for _, a := range due {
			if down[a.Provider] {
				skipped++
				continue
			}
			if err := m.delete(ctx, a); err != nil {
				var pe *ProviderError
				if errors.As(err, &pe) {
					down[pe.Provider] = true
				}
				addErr(err)
				continue
			}
			res.Deleted++
		}
		if len(due) < 100 {
			break
		}
		last = due[len(due)-1]
	}
	if skipped > 0 {
		m.o.Log.Warn("retention: expired archives left for the next sweep, their provider failed", "archives", skipped)
	}
	if res != (SweepResult{}) {
		m.o.Log.Info("retention swept", "archived", res.Archived, "shortened", res.Shortened, "deleted", res.Deleted)
	}
	if more > 0 {
		errs = append(errs, fmt.Errorf("retention: and %d more errors", more))
	}
	return res, errors.Join(errs...)
}

// delete removes the objects of an archive, and then its row. A failure
// of the provider is a *ProviderError.
func (m *Manager) delete(ctx context.Context, a *store.Archive) error {
	bs, _, err := m.o.Blobs.Get(a.Provider)
	if err != nil {
		return fmt.Errorf("retention: archive %d: %w", a.ID, err)
	}
	perr := func(err error) error {
		return fmt.Errorf("retention: archive %d: %w", a.ID, &ProviderError{Provider: a.Provider, Err: err})
	}
	m.countMu.RLock()
	defer m.countMu.RUnlock()
	keys := map[string]bool{}
	for _, f := range a.Files {
		keys[a.KeyPrefix+f] = true
	}
	// Objects a failed Put may have left with the prefix go too.
	for o, err := range bs.List(ctx, a.KeyPrefix) {
		if err != nil {
			return perr(err)
		}
		keys[o.Key] = true
	}
	for k := range keys {
		if err := bs.Delete(ctx, k); err != nil {
			return perr(err)
		}
	}
	// And the temporary files of a Put cut off by a crash or a lost
	// connection: parts of the invoice, past its date too (AO2). Nothing
	// writes to the prefix of an archive at its date.
	if tr, ok := bs.(blob.TempRemover); ok {
		if _, err := tr.RemoveTemps(ctx, a.KeyPrefix, time.Time{}); err != nil {
			return perr(err)
		}
	}
	if err := m.o.DB.DeleteArchive(ctx, a.TenantID, a.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	return nil
}

// ErrNoFile: the archive has no such file.
var ErrNoFile = errors.New("retention: no such file in the archive")

// Open opens a file of the tenant's archive. ErrNoFile (or
// store.ErrNotFound for the archive) if there is none; an archive of
// another tenant is not found, nor one past its expiry that the sweep has
// not deleted yet (it runs hourly, and a provider may refuse the delete):
// the administrator set how long an invoice is kept.
func (m *Manager) Open(ctx context.Context, tenantID, archiveID int64, file string) (io.ReadCloser, int64, *store.Archive, error) {
	a, err := m.o.DB.Archive(ctx, tenantID, archiveID)
	if err != nil {
		return nil, 0, nil, err
	}
	if !m.o.DB.Now().Before(a.ExpiresAt) {
		return nil, 0, a, store.ErrNotFound
	}
	if !slices.Contains(a.Files, file) {
		return nil, 0, a, ErrNoFile
	}
	bs, _, err := m.o.Blobs.Get(a.Provider)
	if err != nil {
		return nil, 0, a, err
	}
	rc, n, err := m.openObject(ctx, a, bs, a.KeyPrefix+file)
	if errors.Is(err, blob.ErrNotFound) {
		return nil, 0, a, ErrNoFile
	}
	return rc, n, a, err
}

// Recount lists every provider below each tenant's slug and sets the
// tenant's usage to what it holds, then returns the usages.
func (m *Manager) Recount(ctx context.Context) ([]store.Usage, error) {
	m.sweepMu.Lock()
	defer m.sweepMu.Unlock()
	tenants, err := m.o.DB.Tenants(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range tenants {
		if err := m.recount(ctx, t); err != nil {
			return nil, err
		}
	}
	m.o.Log.Info("usage recounted", "tenants", len(tenants))
	return m.o.DB.Usages(ctx)
}

// recount sets the usage of tenant t to what the providers hold below its
// slug, with no archiving or deletion changing it meanwhile (countMu).
func (m *Manager) recount(ctx context.Context, t *store.Tenant) error {
	m.countMu.Lock()
	defer m.countMu.Unlock()
	var bytes, objects int64
	seen := map[blob.Store]bool{} // two names for one provider count once
	for _, name := range m.o.Blobs.Names() {
		bs, _, _ := m.o.Blobs.Get(name)
		if seen[bs] {
			continue
		}
		seen[bs] = true
		for o, err := range bs.List(ctx, t.Slug+"/") {
			if err != nil {
				return fmt.Errorf("retention: recount %s in %s: %w", t.Slug, name, err)
			}
			bytes += o.Size
			objects++
		}
	}
	return m.o.DB.SetUsage(ctx, t.ID, bytes, objects)
}

// Encrypting reports whether new archives are sealed (encryption at
// rest).
func (m *Manager) Encrypting() bool { return m.o.Keys != nil }

// Usages returns the usage of every tenant as recorded.
func (m *Manager) Usages(ctx context.Context) ([]store.Usage, error) { return m.o.DB.Usages(ctx) }

// Providers are the names of the configured providers.
func (m *Manager) Providers() []string { return m.o.Blobs.Names() }

// ProviderKind is the type of the named provider (fs, sftp, s3).
func (m *Manager) ProviderKind(name string) string { return m.o.Blobs.Kind(name) }

// Buffer is the job buffer the manager archives and exports from (nil
// without one).
func (m *Manager) Buffer() *buffer.Buffer { return m.o.Buffer }
