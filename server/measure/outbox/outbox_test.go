package outbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/measure"
)

// clock is a fake time source.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// recorder is a sink that keeps what it got and fails while err is set.
type recorder struct {
	mu      sync.Mutex
	batches []measure.Batch
	err     error
}

func (r *recorder) Send(_ context.Context, b measure.Batch) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.batches = append(r.batches, b)
	return nil
}

func (r *recorder) got() []measure.Batch {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]measure.Batch(nil), r.batches...)
}

func event(tenant int64, n int) measure.Event {
	e := measure.Event{TenantID: tenant, Mode: measure.ModeSync, At: measure.Minute(time.Now()), Verdict: "valid", Format: "ubl-invoice"}
	if n >= 0 {
		e.Countable = true
		e.KeyHash = measure.Key{Scheme: "VAT", Identifier: "DE123", Number: strings.Repeat("1", n+1)}.Hash(tenant)
	}
	return e
}

func open(t *testing.T, path string, sink Sink, o Options) *Outbox {
	t.Helper()
	ob, err := Open(context.Background(), path, sink, o)
	if err != nil {
		t.Fatal(err)
	}
	return ob
}

func record(t *testing.T, ob *Outbox, evs ...measure.Event) {
	t.Helper()
	for _, e := range evs {
		if err := ob.Record(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}
}

func status(t *testing.T, ob *Outbox) Status {
	t.Helper()
	st, err := ob.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return st
}

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// Events survive a crash before batching and a close after it, and are
// sent after the reopen.
func TestSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outbox.db")
	down := &recorder{err: errors.New("down")}
	ob := open(t, path, down, Options{})
	record(t, ob, event(1, 0), event(1, 1))
	ob.db.Close() // a crash: no final step
	ob = open(t, path, down, Options{})
	if st := status(t, ob); st.Events != 2 || st.Batches != 0 {
		t.Fatalf("after crash %+v", st)
	}
	record(t, ob, event(2, -1))
	if err := ob.Close(time.Second); err != nil { // batches all three, the send fails
		t.Fatal(err)
	}
	up := &recorder{}
	ob = open(t, path, up, Options{})
	defer ob.Close(time.Second)
	if st := status(t, ob); st.Events != 3 || st.Batches != 1 {
		t.Fatalf("after close %+v", st)
	}
	// The failed attempt scheduled a retry in the future of the last
	// process; a new clock past it sends.
	ob.o.Now = func() time.Time { return time.Now().Add(time.Hour) }
	if err := ob.Step(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	got := up.got()
	if len(got) != 1 || len(got[0].Events) != 3 || got[0].Events[2].TenantID != 2 || !uuidRE.MatchString(got[0].ID) {
		t.Fatalf("sent %+v", got)
	}
	if st := status(t, ob); st.Events != 0 || st.Batches != 0 || st.Delivered != 1 || st.LastDelivery.IsZero() {
		t.Errorf("after send %+v", st)
	}
}

// Batches close at BatchSize or after Interval, keep the order of the
// events and are sent in order.
func TestBatchingAndOrder(t *testing.T) {
	c := &clock{t: time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)}
	sink := &recorder{}
	ob := open(t, filepath.Join(t.TempDir(), "outbox.db"), sink, Options{BatchSize: 3, Interval: 10 * time.Second, Now: c.Now, Source: "w1"})
	defer ob.Close(time.Second)
	ctx := context.Background()
	for i := range 2 {
		record(t, ob, event(1, i))
	}
	ob.Step(ctx, false)
	if n := len(sink.got()); n != 0 {
		t.Fatalf("2 of 3 events sent %d batches", n)
	}
	record(t, ob, event(1, 2)) // exactly BatchSize
	ob.Step(ctx, false)
	if got := sink.got(); len(got) != 1 || len(got[0].Events) != 3 {
		t.Fatalf("at BatchSize: %+v", got)
	}
	for i := 3; i < 10; i++ {
		record(t, ob, event(1, i))
	}
	ob.Step(ctx, false) // 7 open: two batches, one event left
	if got := sink.got(); len(got) != 3 {
		t.Fatalf("7 more events: %d batches", len(got))
	}
	c.Add(9 * time.Second)
	ob.Step(ctx, false)
	if n := len(sink.got()); n != 3 {
		t.Fatalf("before the interval: %d batches", n)
	}
	c.Add(time.Second)
	ob.Step(ctx, false)
	got := sink.got()
	if len(got) != 4 || len(got[3].Events) != 1 {
		t.Fatalf("after the interval: %d batches", len(got))
	}
	ids := map[string]bool{}
	var keys []string
	for _, b := range got {
		if !uuidRE.MatchString(b.ID) || ids[b.ID] || b.Source != "w1" {
			t.Errorf("batch id %q source %q", b.ID, b.Source)
		}
		ids[b.ID] = true
		for _, e := range b.Events {
			keys = append(keys, e.KeyHash)
		}
	}
	for i, k := range keys {
		if k != event(1, i).KeyHash {
			t.Fatalf("event %d out of order", i)
		}
	}
}

// A failing batch holds back the later ones; the retry waits for the
// backoff, which grows up to MaxBackoff.
func TestRetryOrderAndBackoff(t *testing.T) {
	c := &clock{t: time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)}
	sink := &recorder{err: errors.New("connection refused")}
	ob := open(t, filepath.Join(t.TempDir(), "outbox.db"), sink,
		Options{BatchSize: 1, MinBackoff: 5 * time.Second, MaxBackoff: 40 * time.Second, Now: c.Now})
	defer ob.Close(time.Second)
	ctx := context.Background()
	record(t, ob, event(1, 0), event(1, 1))
	ob.Step(ctx, false)
	st := status(t, ob)
	if st.Batches != 2 || st.LastError != "connection refused" {
		t.Fatalf("%+v", st)
	}
	for _, want := range []time.Duration{5, 10, 20, 40, 40} {
		var next int64
		ob.db.QueryRow(`SELECT next_at FROM outbox_batches ORDER BY rowid LIMIT 1`).Scan(&next)
		d := time.UnixMilli(next).Sub(c.Now())
		if lo, hi := want*time.Second*8/10, want*time.Second*12/10; d < lo || d > hi {
			t.Fatalf("delay %v, want about %vs", d, want)
		}
		c.Add(d - time.Millisecond)
		ob.Step(ctx, false) // not due yet
		c.Add(time.Millisecond)
		ob.Step(ctx, false) // due, fails again
	}
	var attempts [2]int
	rows, _ := ob.db.Query(`SELECT attempts FROM outbox_batches ORDER BY rowid`)
	for i := 0; rows.Next(); i++ {
		rows.Scan(&attempts[i])
	}
	rows.Close()
	if attempts != [2]int{6, 0} {
		t.Fatalf("attempts %v: the second batch must wait behind the first", attempts)
	}
	sink.mu.Lock()
	sink.err = nil
	sink.mu.Unlock()
	c.Add(time.Minute)
	ob.Step(ctx, false)
	got := sink.got()
	if len(got) != 2 || got[0].Events[0].KeyHash != event(1, 0).KeyHash {
		t.Fatalf("after recovery %+v", got)
	}
	if st := status(t, ob); st.LastError != "" || st.Batches != 0 {
		t.Errorf("%+v", st)
	}
}

// A batch older than MaxAge is dropped with a warning.
func TestMaxAgeDrops(t *testing.T) {
	c := &clock{t: time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	sink := &recorder{err: errors.New("down")}
	ob := open(t, filepath.Join(t.TempDir(), "outbox.db"), sink,
		Options{BatchSize: 2, MaxAge: 7 * 24 * time.Hour, Now: c.Now, Log: slog.New(slog.NewTextHandler(&logs, nil))})
	defer ob.Close(time.Second)
	ctx := context.Background()
	record(t, ob, event(1, 0), event(1, 1))
	ob.Step(ctx, false)
	c.Add(7*24*time.Hour - time.Minute)
	record(t, ob, event(1, 2), event(1, 3))
	ob.Step(ctx, false)
	if st := status(t, ob); st.Batches != 2 || st.Dropped != 0 {
		t.Fatalf("%+v", st)
	}
	c.Add(2 * time.Minute)
	ob.Step(ctx, false)
	if st := status(t, ob); st.Batches != 1 || st.Events != 2 || st.Dropped != 2 {
		t.Fatalf("after max age %+v", st)
	}
	if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), "max_age") {
		t.Errorf("no warning: %s", logs.String())
	}
}

// Over MaxEvents the oldest batches go first.
func TestMaxEventsCap(t *testing.T) {
	sink := &recorder{err: errors.New("down")}
	ob := open(t, filepath.Join(t.TempDir(), "outbox.db"), sink, Options{BatchSize: 2, MaxEvents: 5})
	defer ob.Close(time.Second)
	for i := range 8 {
		record(t, ob, event(1, i))
	}
	ob.Step(context.Background(), false)
	st := status(t, ob)
	if st.Events != 4 || st.Batches != 2 || st.Dropped != 4 {
		t.Fatalf("%+v", st)
	}
	evs, _ := ob.events(context.Background(), firstBatch(t, ob))
	if len(evs) != 2 || evs[0].KeyHash != event(1, 4).KeyHash {
		t.Errorf("the oldest batches were not the ones dropped")
	}
}

func firstBatch(t *testing.T, ob *Outbox) string {
	var id string
	if err := ob.db.QueryRow(`SELECT id FROM outbox_batches ORDER BY rowid LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// measurementServer is a measurement server whose answers can fail, as
// a network problem would.
func measurementServer(t *testing.T) (*measure.Store, *httptest.Server, *atomic.Bool, *atomic.Int32) {
	t.Helper()
	ms, err := measure.Open(context.Background(), filepath.Join(t.TempDir(), "measure.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ms.Close() })
	h := measure.Handler(ms, "0123456789abcdef", nil)
	var down atomic.Bool
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			http.Error(w, "bad gateway", http.StatusBadGateway)
			return
		}
		posts.Add(1)
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return ms, srv, &down, &posts
}

func byMode(t *testing.T, ms *measure.Store) []measure.Row {
	t.Helper()
	rows, err := ms.Stats(context.Background(), measure.Query{Group: []string{measure.ByMode}})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// lostAnswer delivers a batch and then reports an error, as if the
// answer had been lost on the way back.
type lostAnswer struct {
	Sink
	once sync.Once
}

func (l *lostAnswer) Send(ctx context.Context, b measure.Batch) error {
	err := l.Sink.Send(ctx, b)
	lost := false
	l.once.Do(func() { lost = true })
	if lost && err == nil {
		return errors.New("connection reset by peer")
	}
	return err
}

// A batch sent twice (the first answer lost) counts once, end to end.
func TestSentTwiceCountsOnce(t *testing.T) {
	ms, srv, _, posts := measurementServer(t)
	c := &clock{t: time.Now()}
	client := &measure.Client{URL: srv.URL, Secret: "0123456789abcdef"}
	ob := open(t, filepath.Join(t.TempDir(), "outbox.db"), &lostAnswer{Sink: client}, Options{Now: c.Now})
	defer ob.Close(time.Second)
	e := event(4, 0)
	record(t, ob, e, e, event(4, -1))
	ctx := context.Background()
	ob.Step(ctx, true)
	if st := status(t, ob); st.Batches != 1 || st.LastError == "" {
		t.Fatalf("the lost answer must keep the batch: %+v", st)
	}
	c.Add(time.Minute)
	ob.Step(ctx, false) // the retry: 409, deleted
	if st := status(t, ob); st.Batches != 0 || st.Events != 0 {
		t.Fatalf("%+v", st)
	}
	if posts.Load() != 2 {
		t.Errorf("posts %d", posts.Load())
	}
	rows := byMode(t, ms)
	if len(rows) != 1 || rows[0] != (measure.Row{Mode: "sync", Checks: 3, Countable: 2, Uncountable: 1, Documents: 1}) {
		t.Errorf("rows %+v", rows)
	}
}

// An unreachable server keeps the batches; they are delivered when it
// is back.
func TestUnreachableThenBack(t *testing.T) {
	ms, srv, down, _ := measurementServer(t)
	down.Store(true)
	c := &clock{t: time.Now()}
	ob := open(t, filepath.Join(t.TempDir(), "outbox.db"), &measure.Client{URL: srv.URL, Secret: "0123456789abcdef"},
		Options{BatchSize: 2, Now: c.Now})
	defer ob.Close(time.Second)
	ctx := context.Background()
	for i := range 5 {
		record(t, ob, event(int64(1+i%2), i))
	}
	ob.Step(ctx, true)
	for range 3 {
		c.Add(time.Hour)
		ob.Step(ctx, false)
	}
	st := status(t, ob)
	if st.Events != 5 || st.Batches != 3 || !strings.Contains(st.LastError, "502") || !st.Remote {
		t.Fatalf("while down %+v", st)
	}
	down.Store(false)
	c.Add(time.Hour)
	ob.Step(ctx, false)
	if st := status(t, ob); st.Events != 0 || st.Batches != 0 || st.LastError != "" {
		t.Fatalf("after recovery %+v", st)
	}
	var checks int64
	for _, r := range byMode(t, ms) {
		checks += r.Checks
	}
	if checks != 5 {
		t.Errorf("checks %d", checks)
	}
}

// Record does not wait for a send, even to a server that hangs; the
// running loop delivers when the server answers.
func TestRecordDoesNotWait(t *testing.T) {
	release := make(chan struct{})
	var got atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		got.Add(1)
	}))
	defer srv.Close()
	ob := open(t, filepath.Join(t.TempDir(), "outbox.db"), &measure.Client{URL: srv.URL, Secret: "0123456789abcdef"},
		Options{BatchSize: 1, Interval: 10 * time.Millisecond, MinBackoff: 10 * time.Millisecond, MaxBackoff: 50 * time.Millisecond})
	ob.Start(context.Background())
	time.Sleep(20 * time.Millisecond)
	for i := range 20 {
		start := time.Now()
		record(t, ob, event(1, i))
		if d := time.Since(start); d > time.Second {
			t.Fatalf("record %d took %v", i, d)
		}
	}
	close(release)
	deadline := time.Now().Add(10 * time.Second)
	for status(t, ob).Events > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("not delivered: %+v", status(t, ob))
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := ob.Close(time.Second); err != nil {
		t.Fatal(err)
	}
	if got.Load() < 20 {
		t.Errorf("%d batches", got.Load())
	}
}

// In process the sink is the measurement store; Close delivers the
// open events.
func TestInProcessClose(t *testing.T) {
	ms, err := measure.Open(context.Background(), filepath.Join(t.TempDir(), "measure.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	ob := open(t, filepath.Join(t.TempDir(), "outbox.db"), SinkFunc(ms.Ingest), Options{})
	ob.Start(context.Background())
	e := event(9, 0)
	record(t, ob, e, e)
	if err := ob.Close(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	rows := byMode(t, ms)
	if len(rows) != 1 || rows[0] != (measure.Row{Mode: "sync", Checks: 2, Countable: 2, Documents: 1}) {
		t.Errorf("rows %+v", rows)
	}
}

func TestRecordRefusesBadEvent(t *testing.T) {
	ob := open(t, filepath.Join(t.TempDir(), "outbox.db"), &recorder{}, Options{})
	defer ob.Close(time.Second)
	if err := ob.Record(context.Background(), measure.Event{}); err == nil {
		t.Error("an empty event was taken")
	}
}

// A batch the measurement server refuses for its content (400) is
// dropped at once instead of holding the later batches back until
// MaxAge; a 500 is still retried.
func TestRejectedBatchDoesNotBlock(t *testing.T) {
	var calls atomic.Int64
	var mu sync.Mutex
	var stored []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			http.Error(w, `{"error":"event 0: bad"}`, http.StatusBadRequest)
		case 2:
			http.Error(w, "busy", http.StatusInternalServerError)
		default:
			var b measure.Batch
			if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
				t.Error(err)
			}
			mu.Lock()
			stored = append(stored, b.ID)
			mu.Unlock()
			w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	c := &clock{t: time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	ob := open(t, filepath.Join(t.TempDir(), "outbox.db"), &measure.Client{URL: srv.URL, Secret: "s"},
		Options{BatchSize: 1, MinBackoff: time.Second, Now: c.Now, Log: slog.New(slog.NewTextHandler(&logs, nil))})
	defer ob.Close(time.Second)
	ctx := context.Background()
	record(t, ob, event(1, 0), event(1, 1))
	ob.Step(ctx, false) // first: 400, dropped; second: 500, kept
	st := status(t, ob)
	if st.Batches != 1 || st.Dropped != 1 || !strings.Contains(st.LastError, "500") {
		t.Fatalf("after the rejection %+v", st)
	}
	if !strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "rejected") {
		t.Errorf("no error logged: %s", logs.String())
	}
	c.Add(time.Minute)
	ob.Step(ctx, false)
	if st := status(t, ob); st.Batches != 0 || st.Events != 0 || st.Delivered != 1 {
		t.Fatalf("after the retry %+v", st)
	}
	if len(stored) != 1 {
		t.Fatalf("stored %v", stored)
	}
}

// The in-process store rejects an invalid batch with measure.ErrRejected.
func TestStoreRejects(t *testing.T) {
	st, err := measure.Open(context.Background(), filepath.Join(t.TempDir(), "measure.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	err = st.Ingest(context.Background(), measure.Batch{ID: "short"})
	if !errors.Is(err, measure.ErrRejected) {
		t.Fatalf("got %v", err)
	}
}
