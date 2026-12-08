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
			json.NewEncoder(w).Encode(map[string]string{"id": id, "status": "queued", "url": "/acme/api/v1/jobs/" + id})
			if cb := r.Header.Get("X-Callback-Url"); cb != "" {
				// The callback: the job's JSON, after the answer.
				go func() {
					now := time.Now()
					body, _ := json.Marshal(map[string]any{"id": id, "status": "done", "created_at": now.Add(-time.Second), "started_at": now,
						"report": map[string]string{"verdict": verdict(b)}})
					http.Post(cb, "application/json", bytes.NewReader(body))
				}()
			}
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

// TestRunTenants loads two tenants, a noisy one with a burst and a quiet
// one, with sync checks, polled jobs and callback jobs, and measures
// them per tenant.
func TestRunTenants(t *testing.T) {
	srv, _ := fakeAPI(t)
	cr := &Receiver{Timeout: 5 * time.Second}
	cbs := httptest.NewServer(cr)
	defer cbs.Close()
	cr.Base = cbs.URL + "/cb"
	mix := []Invoice{{Name: "good", Data: []byte("<good/>")}, {Name: "pdf", Data: []byte("%PDF-1.7 good")}}
	res, err := Run(context.Background(), Options{
		Poll: time.Millisecond, Seed: 2, Callbacks: cr,
		Tenants: []Tenant{
			{Name: "noisy", API: srv.URL + "/acme/api/v1", Key: "k", Invoices: mix, Clients: 4, Requests: 40, Async: 0.3, Callback: 0.3,
				Burst: &Burst{At: time.Millisecond, Clients: 3, Requests: 12}},
			{Name: "quiet", API: srv.URL + "/acme/api/v1", Key: "k", Invoices: mix, Requests: 6, Callback: 1, Think: time.Millisecond},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	count := func(tr *TenantResult) (n int) {
		for _, m := range tr.Modes {
			n += m.Done() + m.Failed()
		}
		return n
	}
	if len(res.Tenants) != 2 || res.Tenants[0].Name != "noisy" || count(res.Tenants[0]) != 52 || count(res.Tenants[1]) != 6 {
		t.Fatalf("tenants %d, noisy %d checks (want 40+12), quiet %d (want 6)", len(res.Tenants), count(res.Tenants[0]), count(res.Tenants[1]))
	}
	q := res.Tenants[1].Modes[Callback]
	if q.Done() != 6 || len(q.Waits) != 6 || q.WaitPercentile(50) != time.Second {
		t.Errorf("quiet callbacks: %d done, waits %v, errors %v", q.Done(), q.Waits, q.Errors)
	}
	if res.Modes[Callback].Done() != q.Done()+res.Tenants[0].Modes[Callback].Done() || res.Tenants[0].Modes[Async].Done() == 0 {
		t.Errorf("modes %+v", res.Modes)
	}
	var out bytes.Buffer
	res.Write(&out)
	for _, want := range []string{"tenant", "noisy", "quiet", "callback", "wait p95", "1000ms", "checks with a report"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestRunTenantsOptions(t *testing.T) {
	inv := []Invoice{{Data: []byte("<good/>")}}
	for _, o := range []Options{
		{Tenants: []Tenant{{API: "http://x", Invoices: inv, Callback: 0.5}}},
		{Tenants: []Tenant{{API: "http://x", Invoices: inv, Async: 0.6, Callback: 0.6}, {}}, Callbacks: &Receiver{}},
		{Tenants: []Tenant{{API: "http://x"}}},
	} {
		if _, err := Run(context.Background(), o); err == nil {
			t.Errorf("%+v: no error", o)
		}
	}
}

func TestEnlarge(t *testing.T) {
	for _, in := range []string{
		`<Invoice><cbc:ID>1</cbc:ID><cac:InvoiceLine><cbc:ID>1</cbc:ID></cac:InvoiceLine><x/></Invoice>`,
		`<rsm:X><ram:IncludedSupplyChainTradeLineItem a="1"><ram:IncludedSupplyChainTradeLineItemX/></ram:IncludedSupplyChainTradeLineItem></rsm:X>`,
	} {
		out, err := Enlarge([]byte(in), 3)
		if err != nil {
			t.Fatal(err)
		}
		line := lineStart.FindStringSubmatch(in)[1]
		if n := strings.Count(string(out), "</"+line+">"); n != 4 || !strings.HasSuffix(string(out), in[len(in)-8:]) {
			t.Errorf("%d lines in %s", n, out)
		}
	}
	if _, err := Enlarge([]byte("<Invoice/>"), 2); err == nil {
		t.Error("no error without a line")
	}
}
