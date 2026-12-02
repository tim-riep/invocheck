package jobs

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/buffer"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

// flakyStore is a buffer's provider whose reads of the input and writes
// of the report fail with err as often as getFails and putFails say (-1:
// always).
type flakyStore struct {
	*blob.FS
	err                error
	getFails, putFails atomic.Int32
	gets               atomic.Int32
	// beforeReport, if set, runs before a write of the report.
	beforeReport func(key string)
}

func take(n *atomic.Int32) bool {
	for {
		v := n.Load()
		if v == 0 {
			return false
		}
		if v < 0 || n.CompareAndSwap(v, v-1) {
			return true
		}
	}
}

func (s *flakyStore) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	if strings.HasSuffix(key, "/"+InvoiceFile) {
		s.gets.Add(1)
		if take(&s.getFails) {
			return nil, 0, s.err
		}
	}
	return s.FS.Get(ctx, key)
}

func (s *flakyStore) Put(ctx context.Context, key string, r io.Reader, size int64) error {
	if strings.HasSuffix(key, "/"+ReportFile) && s.beforeReport != nil {
		s.beforeReport(key)
	}
	if strings.HasSuffix(key, "/"+ReportFile) && take(&s.putFails) {
		return s.err
	}
	return s.FS.Put(ctx, key, r, size)
}

// flakyManager is a manager on a flakyStore, with two attempts, its
// refunds counted.
func flakyManager(t *testing.T, err error, getFails, putFails int32) (*Manager, *store.DB, *store.Tenant, *flakyStore, *atomic.Int32) {
	t.Helper()
	db, tn, dir := setup(t)
	fs, ferr := blob.NewFS(dir)
	if ferr != nil {
		t.Fatal(ferr)
	}
	s := &flakyStore{FS: fs, err: err}
	s.getFails.Store(getFails)
	s.putFails.Store(putFails)
	var refunds atomic.Int32
	m := New(Options{DB: db, Worker: &fake{}, Buffer: buffer.New(s, nil), Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour, NoWorkerRetry: 10 * time.Millisecond,
		Refund: func(context.Context, int64, time.Time) { refunds.Add(1) }})
	ctx, cancel := context.WithCancel(context.Background())
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); m.Stop(time.Second) })
	return m, db, tn, s, &refunds
}

var errOutOfReach = errors.New("the buffer's provider is out of reach")

// A shared buffer's provider out of reach for a moment while a job's
// input is read, or its report stored, does not fail the job: it is
// tried again, counted as an attempt.
func TestBufferErrorRetried(t *testing.T) {
	for _, tc := range []struct {
		name               string
		getFails, putFails int32
	}{{"input", 1, 0}, {"report", 0, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			m, db, tn, _, refunds := flakyManager(t, errOutOfReach, tc.getFails, tc.putFails)
			j, err := m.Submit(context.Background(), Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
			if err != nil {
				t.Fatal(err)
			}
			got := waitState(t, db, tn.ID, j.ID, store.StateDone)
			if got.Attempts != 2 || refunds.Load() != 0 {
				t.Errorf("attempts %d, refunds %d: want 2 attempts and no refund", got.Attempts, refunds.Load())
			}
		})
	}
}

// A buffer that stays out of reach fails the job after its attempts, as
// the server's fault (refunded).
func TestBufferErrorGivesUp(t *testing.T) {
	m, db, tn, s, refunds := flakyManager(t, errOutOfReach, -1, 0)
	j, err := m.Submit(context.Background(), Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	got := waitState(t, db, tn.ID, j.ID, store.StateFailed)
	if got.Attempts != 2 || got.Error != "the input could not be read from the buffer" || s.gets.Load() != 2 {
		t.Errorf("job %+v after %d reads: want 2 attempts and reads", got, s.gets.Load())
	}
	for range 100 {
		if refunds.Load() == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if refunds.Load() != 1 {
		t.Errorf("%d refunds, want 1", refunds.Load())
	}
}

// A sealed input that cannot be opened stays so: the job fails at once.
func TestBufferPermanentErrorFails(t *testing.T) {
	m, db, tn, s, _ := flakyManager(t, seal.ErrTampered, -1, 0)
	j, err := m.Submit(context.Background(), Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	got := waitState(t, db, tn.ID, j.ID, store.StateFailed)
	if got.Attempts != 1 || s.gets.Load() != 1 {
		t.Errorf("job %+v after %d reads: want 1 attempt and read", got, s.gets.Load())
	}
}

// A job whose input read is cut off by the stop is not failed: it stays
// for the next start, as a check cut off does.
func TestBufferReadCutOffByStop(t *testing.T) {
	db, tn, dir := setup(t)
	fs, err := blob.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &flakyStore{FS: fs, err: context.Canceled}
	s.getFails.Store(-1)
	m := New(Options{DB: db, Worker: &fake{}, Buffer: buffer.New(s, nil), Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour})
	// The stop's cancellation of the checks, as after its grace.
	m.cancel()
	j, err := m.Submit(context.Background(), Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.StartJob(context.Background(), tn.ID, j.ID); err != nil {
		t.Fatal(err)
	}
	j, err = db.Job(context.Background(), tn.ID, j.ID)
	if err != nil {
		t.Fatal(err)
	}
	m.run(j)
	if got, _ := db.Job(context.Background(), tn.ID, j.ID); got.State != store.StateRunning {
		t.Errorf("job %s after a read cut off by the stop, want running (queued again at the next start)", got.State)
	}
}

// A job deleted while it ran whose report could not be stored leaves no
// file in the buffer: the report's HTML stored after the deletion and
// before the JSON failed went with the job, as in a finish (review BB1).
func TestBufferErrorDeletedJob(t *testing.T) {
	m, db, tn, s, refunds := flakyManager(t, errOutOfReach, 0, -1)
	var once atomic.Bool
	deleted := make(chan struct{})
	s.beforeReport = func(key string) {
		if !once.CompareAndSwap(false, true) {
			return
		}
		id := strings.Split(key, "/")[1]
		if err := m.Delete(context.Background(), tn.ID, id); err != nil {
			t.Errorf("delete: %v", err)
		}
		// The HTML report, stored after the deletion (the files of a
		// report are stored in no set order).
		html := strings.TrimSuffix(key, ReportFile) + ReportHTMLFile
		if err := s.FS.Put(context.Background(), html, strings.NewReader("<p>"), 3); err != nil {
			t.Error(err)
		}
		close(deleted)
	}
	j, err := m.Submit(context.Background(), Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-deleted:
	case <-time.After(10 * time.Second):
		t.Fatal("the report was not stored")
	}
	var left []string
	for range 1000 { // up to 10 s
		left = left[:0]
		for o, err := range s.FS.List(context.Background(), buffer.Prefix(tn.Slug, j.ID)) {
			if err != nil {
				t.Fatal(err)
			}
			left = append(left, o.Key)
		}
		if len(left) == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(left) != 0 {
		t.Errorf("files of the deleted job left in the buffer: %v", left)
	}
	if _, err := db.Job(context.Background(), tn.ID, j.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("job after its deletion: %v", err)
	}
	if refunds.Load() != 0 {
		t.Errorf("%d refunds of a deleted job", refunds.Load())
	}
}
