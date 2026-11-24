package loadtest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeAPI answers like the API of a tenant: a sync check is valid unless
// the invoice says "bad"; a job is done at its second poll; every fifth
// sync check is refused with 429 queue_full.
func fakeAPI(t *testing.T) (*httptest.Server, *atomic.Int64) {
	var syncs atomic.Int64
	var mu sync.Mutex
	polls := map[string]int{}
	jobs := 0
	verdict := func(b []byte) string {
		if bytes.Contains(b, []byte("bad")) {
			return "invalid"
		}
		return "valid"
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "POST" && r.URL.Path == "/acme/api/v1/check":
			if syncs.Add(1)%5 == 0 {
				w.WriteHeader(429)
				io.WriteString(w, `{"error":{"code":"queue_full","message":"full"}}`)
				return
			}
			b, _ := io.ReadAll(r.Body)
			json.NewEncoder(w).Encode(map[string]string{"verdict": verdict(b)})
		case r.Method == "POST" && r.URL.Path == "/acme/api/v1/jobs":
			b, _ := io.ReadAll(r.Body)
			mu.Lock()
			jobs++
			id := verdict(b) + strings.Repeat("x", jobs)
			mu.Unlock()
			w.WriteHeader(202)
			json.NewEncoder(w).Encode(map[string]string{"status": "queued", "url": "/acme/api/v1/jobs/" + id})
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/acme/api/v1/jobs/"):
			id := strings.TrimPrefix(r.URL.Path, "/acme/api/v1/jobs/")
			mu.Lock()
			polls[id]++
			n := polls[id]
			mu.Unlock()
			if n < 2 {
				io.WriteString(w, `{"status":"running"}`)
				return
			}
			v := "valid"
			if strings.HasPrefix(id, "invalid") {
				v = "invalid"
			}
			json.NewEncoder(w).Encode(map[string]any{"status": "done", "report": map[string]string{"verdict": v}})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &syncs
}

func TestRun(t *testing.T) {
	srv, syncs := fakeAPI(t)
	res, err := Run(context.Background(), Options{
		API: srv.URL + "/acme/api/v1/", Key: "k", Concurrency: 4, Requests: 60, Async: 0.5, Poll: time.Millisecond, Seed: 1,
		Invoices: []Invoice{{Name: "good", Data: []byte("<good/>")}, {Name: "bad", Data: []byte("<bad/>")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	s, a := res.Modes[Sync], res.Modes[Async]
	failed := s.Errors["429 queue_full"]
	if got := s.Done() + failed + a.Done(); got != 60 {
		t.Errorf("%d checks done or failed, want 60: %+v %+v", got, s, a)
	}
	if int64(s.Done()+failed) != syncs.Load() || failed == 0 || len(s.Errors) != 1 {
		t.Errorf("sync: %d done, errors %v, server saw %d", s.Done(), s.Errors, syncs.Load())
	}
	if a.Done() == 0 || len(a.Errors) != 0 {
		t.Errorf("async: %d done, errors %v", a.Done(), a.Errors)
	}
	if s.Verdicts["valid"] == 0 || s.Verdicts["invalid"] == 0 || a.Verdicts["valid"]+a.Verdicts["invalid"] != a.Done() {
		t.Errorf("verdicts sync %v async %v", s.Verdicts, a.Verdicts)
	}
	if a.Percentile(50) <= 0 || a.Percentile(100) < a.Percentile(50) || a.Mean() <= 0 {
		t.Errorf("latencies %v", a.Latencies)
	}
	var out bytes.Buffer
	res.Write(&out)
	for _, want := range []string{"mode", "sync", "async", "checks with a report", "sync failed (429 queue_full)", "async verdict valid"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestRunDuration(t *testing.T) {
	srv, _ := fakeAPI(t)
	start := time.Now()
	res, err := Run(context.Background(), Options{
		API: srv.URL + "/acme/api/v1", Key: "k", Concurrency: 2, Duration: 100 * time.Millisecond,
		Invoices: []Invoice{{Data: []byte("<good/>")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("a run of 100ms took %s", took)
	}
	if res.Modes[Sync].Done() == 0 {
		t.Error("no checks in 100ms")
	}
}

func TestRunWrongKey(t *testing.T) {
	srv, _ := fakeAPI(t)
	res, err := Run(context.Background(), Options{API: srv.URL + "/acme/api/v1", Key: "nope", Requests: 3, Invoices: []Invoice{{Data: []byte("<good/>")}}})
	if err != nil {
		t.Fatal(err)
	}
	if n := res.Modes[Sync].Errors["401"]; n != 3 {
		t.Errorf("errors %v", res.Modes[Sync].Errors)
	}
}

func TestRunOptions(t *testing.T) {
	for _, o := range []Options{{}, {API: "http://x"}, {API: "http://x", Invoices: []Invoice{{}}, Async: 2}} {
		if _, err := Run(context.Background(), o); err == nil {
			t.Errorf("%+v: no error", o)
		}
	}
}
