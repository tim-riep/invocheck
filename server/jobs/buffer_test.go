package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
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
	// delFails are the deletes that fail (-1: all).
	delFails atomic.Int32
	gets     atomic.Int32
	// delFail, if set, fails the deletes of the keys it is true for.
	delFail func(key string) bool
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

func (s *flakyStore) Delete(ctx context.Context, key string) error {
	if take(&s.delFails) || s.delFail != nil && s.delFail(key) {
		return s.err
	}
	return s.FS.Delete(ctx, key)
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

// A job past its expiry whose files the buffer could not remove (its
// provider out of reach during the sweep) is not expired yet: the next
// sweep removes its files and expires it. Expired at once, it was never
// swept again, and the client's invoice stayed in the buffer past its
// TTL until the next start's sweep of orphans (review BD1).
func TestSweepRemoveRetried(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	now := time.Now()
	db.Now = func() time.Time { return now }
	fs, err := blob.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &flakyStore{FS: fs, err: errOutOfReach}
	m := New(Options{DB: db, Worker: &fake{}, Buffer: buffer.New(s, nil), Runners: 1, Queue: 10, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour})
	defer func(n int) { SweepBatch = n }(SweepBatch)
	SweepBatch = 2
	var ids []string
	for i := range 5 {
		j, err := m.RecordSync(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")}, strings.Repeat(string(rune('a'+i)), 26),
			&invocheck.Report{Verdict: invocheck.VerdictValid, Valid: true})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, j.ID)
	}
	files := func(id string) bool {
		_, err := os.Stat(filepath.Join(dir, tn.Slug, id, InvoiceFile))
		return err == nil
	}
	now = now.Add(90 * time.Minute)
	// The provider is out of reach: no file goes, and no job is expired.
	s.delFails.Store(-1)
	if err := m.SweepNow(ctx); !errors.Is(err, errOutOfReach) {
		t.Fatalf("sweep with the provider out of reach: %v", err)
	}
	for _, id := range ids {
		j, err := db.Job(ctx, tn.ID, id)
		if err != nil || j.State != store.StateDone || !files(id) {
			t.Errorf("job %s: %+v %v, files %v: want done, its files kept for the next sweep", id, j, err, files(id))
		}
		// Past its expiry, it is served as expired already.
		if _, err := m.Get(ctx, tn.ID, id); !errors.Is(err, ErrExpired) {
			t.Errorf("job %s past its expiry: %v, want ErrExpired", id, err)
		}
	}
	// One delete fails: that job waits, the others (also those after it
	// in the order of expiry) are expired.
	s.delFails.Store(1)
	if err := m.SweepNow(ctx); !errors.Is(err, errOutOfReach) {
		t.Fatalf("sweep with one failed delete: %v", err)
	}
	expired := 0
	for _, id := range ids {
		if j, _ := db.Job(ctx, tn.ID, id); j.State == store.StateExpired {
			expired++
			if files(id) {
				t.Errorf("job %s expired with its files", id)
			}
		}
	}
	if expired != 4 {
		t.Errorf("%d jobs expired after a sweep with one failed delete, want 4", expired)
	}
	// Back in reach: the last job goes too.
	if err := m.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if j, err := db.Job(ctx, tn.ID, id); err != nil || j.State != store.StateExpired || files(id) {
			t.Errorf("job %s: %+v %v, files %v: want expired, its files gone", id, j, err, files(id))
		}
	}
}

// Jobs whose files cannot be removed for good, as many as stop a sweep,
// do not keep the later jobs from expiring: the next sweep starts after
// them. Each sweep stopped at the same first jobs, and no later job
// expired again (review BE1).
func TestSweepRemoveStuck(t *testing.T) {
	ctx := context.Background()
	db, tn, dir := setup(t)
	now := time.Now()
	db.Now = func() time.Time { return now }
	fs, err := blob.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &flakyStore{FS: fs, err: errOutOfReach}
	m := New(Options{DB: db, Worker: &fake{}, Buffer: buffer.New(s, nil), Runners: 1, Queue: 100, CheckTimeout: time.Minute,
		MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour})
	defer func(n int) { SweepBatch = n }(SweepBatch)
	SweepBatch = 7
	const stuck, free = maxRemoveErrors, 5
	for i := range stuck + free {
		if _, err := m.RecordSync(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")}, fmt.Sprintf("%026d", i),
			&invocheck.Report{Verdict: invocheck.VerdictValid, Valid: true}); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(90 * time.Minute)
	order, err := db.ExpiringJobs(ctx, nil, 100)
	if err != nil || len(order) != stuck+free {
		t.Fatalf("%d jobs due, %v", len(order), err)
	}
	bad := map[string]bool{}
	for _, j := range order[:stuck] {
		bad[j.ID] = true
	}
	s.delFail = func(key string) bool {
		for id := range bad {
			if strings.Contains(key, "/"+id+"/") {
				return true
			}
		}
		return false
	}
	countExpired := func() int {
		n := 0
		for _, j := range order {
			if j, _ := db.Job(ctx, tn.ID, j.ID); j.State == store.StateExpired {
				n++
			}
		}
		return n
	}
	// The first sweep stops at the stuck jobs, the second starts after
	// them and tries them again at its end; so does the third.
	for i := range 3 {
		if err := m.SweepNow(ctx); !errors.Is(err, errOutOfReach) {
			t.Errorf("sweep %d: %v", i, err)
		}
		want := free
		if i == 0 {
			want = 0
		}
		if n := countExpired(); n != want {
			t.Errorf("%d jobs expired after sweep %d, want %d", n, i, want)
		}
	}
	for _, j := range order {
		if j, _ := db.Job(ctx, tn.ID, j.ID); bad[j.ID] && j.State == store.StateExpired {
			t.Errorf("job %s expired with its files left", j.ID)
		}
	}
	// Removable again: they go too.
	s.delFail = nil
	if err := m.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	if n := countExpired(); n != stuck+free {
		t.Errorf("%d jobs expired, want all %d", n, stuck+free)
	}
}

// A job whose row is deleted but whose files the buffer could not
// remove is deleted: a second deletion would be 404, so the first is not
// answered as failed; the sweep of orphans takes the files (review BF3).
func TestDeleteRemoveFails(t *testing.T) {
	ctx := context.Background()
	m, db, tn, s, _ := flakyManager(t, errOutOfReach, 0, 0)
	j, err := m.RecordSync(ctx, Submission{TenantID: tn.ID, TenantSlug: tn.Slug, Data: []byte("<x/>")}, "aaaaaaaaaaaaaaaaaaaaaaaaaa",
		&invocheck.Report{Verdict: invocheck.VerdictValid, Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	s.delFails.Store(-1)
	if err := m.Delete(ctx, tn.ID, j.ID); err != nil {
		t.Errorf("delete with the buffer's removal failing: %v, want done", err)
	}
	if _, err := db.Job(ctx, tn.ID, j.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the job's row: %v, want deleted", err)
	}
}
