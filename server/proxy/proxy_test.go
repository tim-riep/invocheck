package proxy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/workerapi"
)

const secret = "0123456789abcdef"

// fakeChecker is the checker behind a test worker.
type fakeChecker struct {
	name  string
	calls atomic.Int64
	// hold, if set, blocks every check until it is closed or ctx ends.
	hold chan struct{}
	mu   sync.Mutex
	last checker.Request
}

func (f *fakeChecker) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	f.calls.Add(1)
	f.mu.Lock()
	f.last = req
	f.mu.Unlock()
	if f.hold != nil {
		select {
		case <-f.hold:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	rep := &invocheck.Report{Format: invocheck.CII, Language: f.name, Verdict: invocheck.VerdictValid, Valid: true}
	if req.HTML {
		rep.HTML = []byte("<p>" + f.name + "</p>")
	}
	return rep, nil
}

func (f *fakeChecker) InFlight() int { return 0 }

// testWorker is a worker process: the internal API over fakeChecker, with
// a switch that fails its health checks.
type testWorker struct {
	*httptest.Server
	c    *fakeChecker
	sick atomic.Bool
}

func newWorker(t *testing.T, name string) *testWorker {
	t.Helper()
	tw := &testWorker{c: &fakeChecker{name: name}}
	api := workerapi.Handler(workerapi.Options{Worker: tw.c, Secret: secret, Slots: 4, MaxBody: 1 << 20})
	tw.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tw.sick.Load() && r.URL.Path == workerapi.HealthPath {
			http.Error(w, "sick", http.StatusServiceUnavailable)
			return
		}
		api.ServeHTTP(w, r)
	}))
	t.Cleanup(tw.Close)
	return tw
}

func (tw *testWorker) remote() *RemoteWorker { return &RemoteWorker{URL: tw.URL, Secret: secret} }

func newPool(t *testing.T, o Options, ws ...Member) *Pool {
	t.Helper()
	o.Members = ws
	p := New(o)
	p.Poll(context.Background())
	return p
}

func TestDistribution(t *testing.T) {
	a, b := newWorker(t, "a"), newWorker(t, "b")
	p := newPool(t, Options{}, a.remote(), b.remote())
	if err := p.Ready(); err != nil {
		t.Fatal(err)
	}
	// One after the other: round robin.
	for range 10 {
		if _, err := p.Check(context.Background(), checker.Request{Data: []byte("<x/>")}); err != nil {
			t.Fatal(err)
		}
	}
	if a.c.calls.Load() != 5 || b.c.calls.Load() != 5 {
		t.Errorf("sequential: a %d, b %d", a.c.calls.Load(), b.c.calls.Load())
	}
	// At once: the busy worker is avoided.
	a.c.hold, b.c.hold = make(chan struct{}), make(chan struct{})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := p.Check(context.Background(), checker.Request{Data: []byte("<x/>")}); err != nil {
				t.Error(err)
			}
		}()
	}
	deadline := time.Now().Add(5 * time.Second)
	for p.InFlight() < 4 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	for _, s := range p.Status() {
		if s.InFlight != 2 {
			t.Errorf("%s: %d in flight, want 2", s.Name, s.InFlight)
		}
	}
	close(a.c.hold)
	close(b.c.hold)
	wg.Wait()
}

func TestDownAndBack(t *testing.T) {
	a, b := newWorker(t, "a"), newWorker(t, "b")
	p := newPool(t, Options{}, a.remote(), b.remote())
	b.sick.Store(true)
	for i := range DownAfter {
		p.Poll(context.Background())
		up := p.Status()[1].Up
		if want := i < DownAfter-1; up != want {
			t.Fatalf("after %d failures: up %v", i+1, up)
		}
	}
	for range 4 {
		if rep, err := p.Check(context.Background(), checker.Request{}); err != nil || rep.Language != "a" {
			t.Fatalf("checked by %v, %v", rep, err)
		}
	}
	if b.c.calls.Load() != 0 {
		t.Errorf("the down worker got %d checks", b.c.calls.Load())
	}
	b.sick.Store(false)
	p.Poll(context.Background())
	if !p.Status()[1].Up {
		t.Fatal("not up after one success")
	}
	for range 4 {
		p.Check(context.Background(), checker.Request{})
	}
	if b.c.calls.Load() == 0 {
		t.Error("the worker that came back gets no checks")
	}
}

// resetServer accepts connections and closes each check at once without
// an answer.
func resetServer(t *testing.T) (*RemoteWorker, *atomic.Int64) {
	t.Helper()
	var n atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == workerapi.HealthPath {
			return
		}
		n.Add(1)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			if tc, ok := conn.(*net.TCPConn); ok {
				tc.SetLinger(0)
			}
			conn.Close()
		}
	}))
	t.Cleanup(srv.Close)
	return &RemoteWorker{URL: srv.URL, Secret: secret}, &n
}

func TestFailoverAfterReset(t *testing.T) {
	bad, n := resetServer(t)
	good := newWorker(t, "good")
	p := newPool(t, Options{Attempts: 3}, bad, good.remote())
	for range 4 {
		rep, err := p.Check(context.Background(), checker.Request{})
		if err != nil || rep.Language != "good" {
			t.Fatalf("%v, %v", rep, err)
		}
	}
	if n.Load() == 0 {
		t.Error("the broken worker was never tried")
	}
	if p.Status()[0].Failures == 0 {
		t.Error("no failure counted")
	}
	// All broken: the check fails after the attempts.
	bad2, _ := resetServer(t)
	p2 := newPool(t, Options{Attempts: 5}, bad, bad2)
	if _, err := p2.Check(context.Background(), checker.Request{}); !errors.Is(err, ErrNoWorker) {
		t.Errorf("all broken: %v", err)
	}
}

// A worker whose connection breaks in the middle of its answer (it died
// after the headers) is failed over like one reset before, and counted
// as a failure; an answer that is not JSON is not retried.
func TestFailoverAfterBrokenAnswer(t *testing.T) {
	var n atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == workerapi.HealthPath {
			return
		}
		n.Add(1)
		conn, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 100000\r\n\r\n{\"report\": {\"verdict\": ")
		buf.Flush()
		conn.Close()
	}))
	defer srv.Close()
	good := newWorker(t, "good")
	p := newPool(t, Options{Attempts: 3}, &RemoteWorker{URL: srv.URL, Secret: secret}, good.remote())
	for range 4 {
		rep, err := p.Check(context.Background(), checker.Request{})
		if err != nil || rep.Language != "good" {
			t.Fatalf("%v, %v", rep, err)
		}
	}
	if n.Load() == 0 || p.Status()[0].Failures == 0 {
		t.Errorf("the broken worker: %d checks, %+v", n.Load(), p.Status()[0])
	}
	garbage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not json"))
	}))
	defer garbage.Close()
	if _, err := (&RemoteWorker{URL: garbage.URL, Secret: secret}).Check(context.Background(), checker.Request{}); err == nil || errors.Is(err, ErrUnavailable) {
		t.Errorf("an answer that is not JSON: %v", err)
	}
}

func TestFailoverOn503(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == workerapi.CheckPath {
			http.Error(w, "busy", http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	good := newWorker(t, "good")
	p := newPool(t, Options{}, &RemoteWorker{URL: srv.URL, Secret: secret}, good.remote())
	for range 3 {
		if rep, err := p.Check(context.Background(), checker.Request{}); err != nil || rep.Language != "good" {
			t.Fatalf("%v, %v", rep, err)
		}
	}
}

func TestTimeoutIsNotRetried(t *testing.T) {
	a, b := newWorker(t, "a"), newWorker(t, "b")
	a.c.hold, b.c.hold = make(chan struct{}), make(chan struct{})
	defer close(a.c.hold)
	defer close(b.c.hold)
	p := newPool(t, Options{Timeout: 100 * time.Millisecond, Attempts: 3}, a.remote(), b.remote())
	_, err := p.Check(context.Background(), checker.Request{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error %v, want a deadline", err)
	}
	time.Sleep(50 * time.Millisecond)
	if n := a.c.calls.Load() + b.c.calls.Load(); n != 1 {
		t.Errorf("%d checks, want 1", n)
	}
	for _, s := range p.Status() {
		if !s.Up {
			t.Errorf("%s down after a timeout", s.Name)
		}
	}
}

func TestOtherErrorsAreNotRetried(t *testing.T) {
	a := newWorker(t, "a")
	b := newWorker(t, "b")
	wrong := &RemoteWorker{URL: a.URL, Secret: "wrong-secret-123456"}
	p := newPool(t, Options{}, wrong, b.remote())
	// The wrong secret fails the health check too: only b is up.
	if s := p.Status(); s[0].Up || !s[1].Up {
		t.Fatalf("status %+v", s)
	}
	if _, err := wrong.Check(context.Background(), checker.Request{}); err == nil || errors.Is(err, ErrUnavailable) {
		t.Errorf("401: %v", err)
	}
}

func TestHeadersForwarded(t *testing.T) {
	a := newWorker(t, "a")
	p := newPool(t, Options{}, a.remote())
	rep, err := p.Check(context.Background(), checker.Request{Data: []byte("<Invoice/>"), Language: "en", HTML: true, TenantID: 42, Mode: "callback", ID: "abcdefghijklmnopqrstuvwxyz"})
	if err != nil {
		t.Fatal(err)
	}
	if string(rep.HTML) != "<p>a</p>" || rep.Verdict != invocheck.VerdictValid || rep.Format != invocheck.CII {
		t.Errorf("report %+v", rep)
	}
	got := a.c.last
	if got.TenantID != 42 || got.Mode != "callback" || got.ID != "abcdefghijklmnopqrstuvwxyz" || got.Language != "en" || !got.HTML || string(got.Data) != "<Invoice/>" {
		t.Errorf("request %+v", got)
	}
}

func TestReadiness(t *testing.T) {
	a := newWorker(t, "a")
	a.Close()
	p := newPool(t, Options{}, (&RemoteWorker{URL: a.URL, Secret: secret}))
	if err := p.Ready(); !errors.Is(err, ErrNoWorker) {
		t.Errorf("ready with no worker up: %v", err)
	}
	if _, err := p.Check(context.Background(), checker.Request{}); !errors.Is(err, ErrNoWorker) {
		t.Errorf("check: %v", err)
	}
	local := newPool(t, Options{}, Local{&fakeChecker{name: "l"}})
	if err := local.Ready(); err != nil {
		t.Errorf("local: %v", err)
	}
	if rep, err := local.Check(context.Background(), checker.Request{}); err != nil || rep.Language != "l" {
		t.Errorf("local: %v %v", rep, err)
	}
}

// A worker that answers 503 "busy" (its upload limit) is skipped for the
// check but stays up; one that answers any other 503 goes down after
// DownAfter of them.
func TestBusyIsNotDown(t *testing.T) {
	refusing := func(code string) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == workerapi.CheckPath {
				httpx.Error(w, http.StatusServiceUnavailable, code, "no")
			}
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	for code, wantUp := range map[string]bool{"busy": true, "draining": false} {
		srv := refusing(code)
		good := newWorker(t, "good")
		p := newPool(t, Options{}, &RemoteWorker{URL: srv.URL, Secret: secret}, good.remote())
		for range 10 {
			if rep, err := p.Check(context.Background(), checker.Request{}); err != nil || rep.Language != "good" {
				t.Fatalf("%s: %v, %v", code, rep, err)
			}
		}
		st := p.Status()[0]
		if st.Failures == 0 || st.Up != wantUp {
			t.Errorf("%s: %+v, want up %v", code, st, wantUp)
		}
	}
}

// A check whose connection to the workers broke after it was sent may be
// what broke them: the pool's error says so (checker.ErrWorkersFailed),
// and a job counts it as an attempt. Workers that could not be reached or
// refused with 503 did not begin the check: no ErrWorkersFailed.
func TestWorkersFailedOnlyWhenBroken(t *testing.T) {
	bad, _ := resetServer(t)
	bad2, _ := resetServer(t)
	p := newPool(t, Options{Attempts: 3}, bad, bad2)
	_, err := p.Check(context.Background(), checker.Request{})
	if !errors.Is(err, ErrNoWorker) || !errors.Is(err, checker.ErrWorkersFailed) {
		t.Errorf("all reset: %v, want ErrNoWorker and ErrWorkersFailed", err)
	}

	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == workerapi.CheckPath {
			httpx.Error(w, http.StatusServiceUnavailable, "draining", "no")
		}
	}))
	defer refusing.Close()
	p = newPool(t, Options{Attempts: 3}, &RemoteWorker{URL: refusing.URL, Secret: secret})
	_, err = p.Check(context.Background(), checker.Request{})
	if !errors.Is(err, ErrNoWorker) || errors.Is(err, checker.ErrWorkersFailed) {
		t.Errorf("503: %v, want ErrNoWorker without ErrWorkersFailed", err)
	}

	// A worker that cannot be reached: unavailable, not broken.
	gone := httptest.NewServer(http.NotFoundHandler())
	url := gone.URL
	gone.Close()
	_, err = (&RemoteWorker{URL: url, Secret: secret}).Check(context.Background(), checker.Request{})
	if !errors.Is(err, ErrUnavailable) || errors.Is(err, errBroken) {
		t.Errorf("refused connection: %v, want ErrUnavailable without errBroken", err)
	}
	_, err = bad.Check(context.Background(), checker.Request{})
	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, errBroken) {
		t.Errorf("reset connection: %v, want ErrUnavailable and errBroken", err)
	}
}

func TestProfileForwarded(t *testing.T) {
	a := newWorker(t, "a")
	p := newPool(t, Options{}, a.remote())
	prof := &checker.Profile{CIUS: "urn:x", ForceCIUS: true, Severities: map[string]string{"BR-1": "warning"}, RulesName: "r.sch", Rules: []byte("<schema/>")}
	if _, err := p.Check(context.Background(), checker.Request{Data: []byte("<Invoice/>"), TenantID: 42, Mode: "sync", Profile: prof}); err != nil {
		t.Fatal(err)
	}
	got := a.c.last
	if string(got.Data) != "<Invoice/>" || got.TenantID != 42 || got.Profile == nil || got.Profile.CIUS != "urn:x" || !got.Profile.ForceCIUS ||
		got.Profile.Severities["BR-1"] != "warning" || string(got.Profile.Rules) != "<schema/>" {
		t.Errorf("request %+v, profile %+v", got, got.Profile)
	}
}
