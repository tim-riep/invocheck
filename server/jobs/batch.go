package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
)

// BatchSubmission is a batch of invoices to check, each as a job of its
// own.
type BatchSubmission struct {
	TenantID   int64
	TenantSlug string
	// Name is the name of the upload (the ZIP), if any.
	Name        string
	Language    string
	HTML        bool
	CallbackURL string
	Accepted    time.Time
	// Files are the files to check, in their order; Next returns the
	// next one's name and data, io.EOF after the last. It may fail (a
	// ZIP entry larger than it said): the batch is then not created.
	Files int
	Next  func() (name string, data []byte, err error)
	// Skipped are the entries of the upload that are not checked.
	Skipped []store.Skipped
}

// SubmitBatch records a batch and queues a job for each of its files.
// The queue must have room for all of them (ErrQueueFull,
// ErrTenantQueueFull); an error of Next or of the store removes what was
// created, so a batch is queued whole or not at all.
func (m *Manager) SubmitBatch(ctx context.Context, s BatchSubmission) (*store.Batch, error) {
	m.mu.Lock()
	if err := m.room(s.TenantID, s.Files); err != nil {
		m.mu.Unlock()
		return nil, err
	}
	m.reserved += s.Files
	m.reservedOf[s.TenantID] += s.Files
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.reserved -= s.Files
		if m.reservedOf[s.TenantID] -= s.Files; m.reservedOf[s.TenantID] <= 0 {
			delete(m.reservedOf, s.TenantID)
		}
		m.mu.Unlock()
	}()
	ttl, err := m.ttl(ctx, s.TenantID)
	if err != nil {
		return nil, err
	}
	b := &store.Batch{
		ID: httpx.NewID(), TenantID: s.TenantID, TenantSlug: s.TenantSlug, InputName: cleanName(s.Name),
		Skipped: s.Skipped, Language: s.Language, HTML: s.HTML, CallbackURL: s.CallbackURL, CreatedAt: s.Accepted,
		ExpiresAt: m.o.DB.Now().Add(ttl),
	}
	if err := m.o.DB.CreateBatch(ctx, b); err != nil {
		return nil, err
	}
	var ids []string
	undo := func() {
		uctx := context.WithoutCancel(ctx)
		if err := m.o.DB.DeleteBatch(uctx, s.TenantID, b.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
			m.o.Log.Error("removing a batch that failed", "batch_id", b.ID, "error", err.Error())
		}
		for _, id := range ids {
			m.remove(uctx, s.TenantSlug, id)
		}
	}
	for pos := range s.Files {
		name, data, err := s.Next()
		if err != nil {
			undo()
			return nil, err
		}
		j := &store.Job{
			ID: httpx.NewID(), TenantID: s.TenantID, TenantSlug: s.TenantSlug, Mode: store.ModePoll,
			CreatedAt: s.Accepted, State: store.StateQueued, Language: s.Language, HTML: s.HTML,
			InputSize: int64(len(data)), InputName: cleanName(name), ExpiresAt: m.o.DB.Now().Add(ttl),
			BatchID: b.ID, BatchPos: pos,
		}
		ids = append(ids, j.ID)
		if err := m.write(ctx, s.TenantID, s.TenantSlug, j.ID, map[string][]byte{InvoiceFile: data}); err != nil {
			undo()
			return nil, err
		}
		if err := m.o.DB.CreateJob(ctx, j); err != nil {
			undo()
			return nil, err
		}
		if pos%16 == 15 {
			// The runners start on the first files while the rest are
			// written.
			m.signal()
		}
	}
	if err := m.o.DB.SetBatchFiles(ctx, s.TenantID, b.ID, s.Files); err != nil {
		undo()
		return nil, err
	}
	b.Files = s.Files
	m.signal()
	return b, nil
}

// Batch returns the tenant's batch with its jobs. ErrNotFound if there
// is none; ErrExpired (with the batch) if every job of it is expired or
// deleted.
func (m *Manager) Batch(ctx context.Context, tenantID int64, id string) (*store.Batch, []*store.Job, error) {
	if !httpx.ValidID(id) {
		return nil, nil, ErrNotFound
	}
	b, err := m.o.DB.Batch(ctx, tenantID, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	js, err := m.o.DB.BatchJobs(ctx, tenantID, id)
	if err != nil {
		return nil, nil, err
	}
	live := 0
	for _, j := range js {
		if j.State != store.StateExpired {
			live++
		}
	}
	if live == 0 && b.Files > 0 {
		return b, js, ErrExpired
	}
	return b, js, nil
}

// Batches lists the tenant's batches, newest first. ErrNotFound if
// before is not a batch of the tenant.
func (m *Manager) Batches(ctx context.Context, tenantID int64, before string, limit int) ([]*store.Batch, error) {
	bs, err := m.o.DB.Batches(ctx, tenantID, before, limit)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	return bs, err
}

// DeleteBatch removes the tenant's batch with its jobs and their files.
func (m *Manager) DeleteBatch(ctx context.Context, tenantID int64, id string) error {
	if !httpx.ValidID(id) {
		return ErrNotFound
	}
	js, err := m.o.DB.BatchJobs(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if err := m.o.DB.DeleteBatch(ctx, tenantID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	for _, j := range js {
		if err := m.remove(ctx, j.TenantSlug, j.ID); err != nil {
			m.o.Log.Error("batch deleted, a job's files left to the sweep of orphans", "tenant", j.TenantSlug, "job_id", j.ID, "error", err.Error())
		}
	}
	return nil
}

// BatchState is the state of a batch from its jobs: running while one is
// queued or running, else done (expired when all are expired).
func BatchState(js []*store.Job) string {
	expired := len(js) > 0
	for _, j := range js {
		switch j.State {
		case store.StateQueued, store.StateRunning:
			return store.StateRunning
		case store.StateExpired:
		default:
			expired = false
		}
	}
	if expired {
		return store.StateExpired
	}
	return store.StateDone
}

// ErrBatchTooLarge: a batch has more files than the queue, or the
// tenant's share of it, can ever hold; waiting does not help.
var ErrBatchTooLarge = errors.New("jobs: the batch has more files than the queue holds")

// Capacity is the most jobs of one tenant the queue can hold at once.
func (m *Manager) Capacity() int {
	if m.o.TenantQueue > 0 && m.o.TenantQueue < m.o.Queue {
		return m.o.TenantQueue
	}
	return m.o.Queue
}

// RoomFor is Room for n jobs of the tenant at once (a batch);
// ErrBatchTooLarge if n is beyond Capacity.
func (m *Manager) RoomFor(tenantID int64, n int) error {
	if n > m.Capacity() {
		return ErrBatchTooLarge
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.room(tenantID, n)
}

// BatchJobs returns the jobs of the tenant's batch in their order.
func (m *Manager) BatchJobs(ctx context.Context, tenantID int64, id string) ([]*store.Job, error) {
	return m.o.DB.BatchJobs(ctx, tenantID, id)
}
