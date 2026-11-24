package metrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func scrape(t *testing.T, r *Registry) string {
	t.Helper()
	var b strings.Builder
	if err := r.Write(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// line is a sample line of the text format: name, optional labels, value.
var line = regexp.MustCompile(`^[a-zA-Z_:][a-zA-Z0-9_:]*(\{([a-zA-Z_][a-zA-Z0-9_]*="([^"\\\n]|\\["\\n])*",?)*\})? (\+Inf|-Inf|NaN|-?[0-9.eE+-]+)$`)

// valid checks every line of out against the text format: HELP and TYPE
// before the samples of a family, samples well formed.
func valid(t *testing.T, out string) {
	t.Helper()
	if !strings.HasSuffix(out, "\n") {
		t.Errorf("exposition does not end in a newline")
	}
	typed := map[string]string{}
	for _, l := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		switch {
		case strings.HasPrefix(l, "# HELP "):
		case strings.HasPrefix(l, "# TYPE "):
			f := strings.Fields(l)
			if len(f) != 4 {
				t.Errorf("bad TYPE line %q", l)
				continue
			}
			if _, dup := typed[f[2]]; dup {
				t.Errorf("family %s typed twice", f[2])
			}
			typed[f[2]] = f[3]
		default:
			if !line.MatchString(l) {
				t.Errorf("bad sample line %q", l)
				continue
			}
			name := l[:strings.IndexAny(l, "{ ")]
			base := name
			for _, suf := range []string{"_bucket", "_sum", "_count"} {
				if b, ok := strings.CutSuffix(name, suf); ok && typed[b] == "histogram" {
					base = b
				}
			}
			if typed[base] == "" {
				t.Errorf("sample %q before its TYPE", l)
			}
		}
	}
}

func TestExposition(t *testing.T) {
	r := &Registry{names: map[string]bool{}}
	c := r.Counter("x_events_total", "Events.\nSecond line with a \\.", "kind")
	c.Inc("a")
	c.Add(2.5, "a")
	c.Inc(`q"uo\te` + "\n")
	c.Touch("z")
	c.Add(-1, "a") // ignored
	h := r.Histogram("x_seconds", "Durations.", []float64{0.1, 1})
	h.Observe(0.05)
	h.Observe(0.1) // le is inclusive
	h.Observe(0.5)
	h.Observe(7)
	r.GaugeFunc("x_bytes", "Bytes per provider.", []string{"provider"}, func(context.Context) []Sample {
		return []Sample{{Labels: []string{"s3"}, Value: 2}, {Labels: []string{"fs"}, Value: 1}, {Labels: nil, Value: 9}}
	})
	r.CounterFunc("w_checks_total", "Checks per worker.", []string{"worker"}, func(context.Context) []Sample {
		return []Sample{{Labels: []string{"local"}, Value: 4}}
	})
	got := scrape(t, r)
	want := `# HELP w_checks_total Checks per worker.
# TYPE w_checks_total counter
w_checks_total{worker="local"} 4
# HELP x_bytes Bytes per provider.
# TYPE x_bytes gauge
x_bytes{provider="fs"} 1
x_bytes{provider="s3"} 2
# HELP x_events_total Events.\nSecond line with a \\.
# TYPE x_events_total counter
x_events_total{kind="a"} 3.5
x_events_total{kind="q\"uo\\te\n"} 1
x_events_total{kind="z"} 0
# HELP x_seconds Durations.
# TYPE x_seconds histogram
x_seconds_bucket{le="0.1"} 2
x_seconds_bucket{le="1"} 3
x_seconds_bucket{le="+Inf"} 4
x_seconds_sum 7.65
x_seconds_count 4
`
	if got != want {
		t.Errorf("exposition:\n%s\nwant:\n%s", got, want)
	}
	valid(t, got)
}

func TestNilHandles(t *testing.T) {
	var c *Counter
	var h *Histogram
	var m *HTTP
	c.Inc("a")
	c.Touch("a")
	h.Observe(1)
	h.ObserveDuration(time.Second)
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	if got := m.Middleware(nil, next); got == nil {
		t.Fatal("nil HTTP: no handler")
	}
}

func TestDuplicateAndLabelCount(t *testing.T) {
	r := NewRegistry()
	r.Counter("a_total", "A.", "x")
	func() {
		defer func() {
			if recover() == nil {
				t.Error("duplicate name: no panic")
			}
		}()
		r.Counter("a_total", "A.")
	}()
	c := r.Counter("b_total", "B.", "x")
	defer func() {
		if recover() == nil {
			t.Error("wrong label count: no panic")
		}
	}()
	c.Inc("1", "2")
}

func TestHandler(t *testing.T) {
	r := NewRegistry()
	r.Counter("a_total", "A.").Inc()
	h := r.Handler("s3cret-token", time.Second)
	for _, tc := range []struct {
		method, auth string
		status       int
	}{
		{"GET", "", 401},
		{"GET", "Bearer wrong", 401},
		{"GET", "s3cret-token", 401},
		{"POST", "Bearer s3cret-token", 405},
		{"GET", "Bearer s3cret-token", 200},
	} {
		req := httptest.NewRequest(tc.method, "/metrics", nil)
		if tc.auth != "" {
			req.Header.Set("Authorization", tc.auth)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Errorf("%s %q: %d, want %d", tc.method, tc.auth, rec.Code, tc.status)
		}
		if rec.Code == 200 {
			if ct := rec.Header().Get("Content-Type"); ct != ContentType {
				t.Errorf("content type %q", ct)
			}
			body := rec.Body.String()
			valid(t, body)
			for _, s := range []string{"a_total 1\n", "go_goroutines ", "process_start_time_seconds "} {
				if !strings.Contains(body, s) {
					t.Errorf("no %q in\n%s", s, body)
				}
			}
		}
	}
	// Without a token, anyone on the listener may scrape.
	rec := httptest.NewRecorder()
	r.Handler("", time.Second).ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != 200 {
		t.Errorf("no token: %d", rec.Code)
	}
}

func TestHTTPMiddleware(t *testing.T) {
	r := NewRegistry()
	m := NewHTTP(r, 2)
	h := m.Middleware(func(r *http.Request) string {
		if r.URL.Path == "/healthz" {
			return "healthz"
		}
		return "tenant"
	}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if slug, ok := strings.CutPrefix(r.URL.Path, "/t/"); ok {
			SetTenant(r.Context(), slug)
			SetRoute(r.Context(), "api_check")
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		if r.URL.Path == "/panic" {
			panic("boom")
		}
		w.Write([]byte("ok"))
	}))
	for _, p := range []string{"/healthz", "/t/a", "/t/b", "/t/c", "/t/d", "/t/a"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", p, nil))
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic was swallowed")
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/panic", nil))
	}()
	out := scrape(t, r)
	valid(t, out)
	for _, s := range []string{
		`invocheck_http_requests_total{route="healthz",tenant="",code="2xx"} 1`,
		`invocheck_http_requests_total{route="api_check",tenant="a",code="4xx"} 2`,
		`invocheck_http_requests_total{route="api_check",tenant="b",code="4xx"} 1`,
		`invocheck_http_requests_total{route="api_check",tenant="_other",code="4xx"} 2`,
		`invocheck_http_requests_total{route="tenant",tenant="",code="5xx"} 1`,
		`invocheck_http_request_duration_seconds_count{route="api_check",tenant="a"} 2`,
		`invocheck_http_requests_in_flight 0`,
	} {
		if !strings.Contains(out, s+"\n") {
			t.Errorf("no %q in\n%s", s, out)
		}
	}
	if strings.Contains(out, `tenant="c"`) || strings.Contains(out, `tenant="d"`) {
		t.Errorf("tenants beyond the limit have labels of their own:\n%s", out)
	}
}

func TestConcurrent(t *testing.T) {
	r := NewRegistry()
	c := r.Counter("c_total", "C.", "k")
	h := r.Histogram("h_seconds", "H.", DurationBuckets, "k")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k := string(rune('a' + i%3))
			for range 1000 {
				c.Inc(k)
				h.Observe(0.01, k)
			}
			scrape(t, r)
		}()
	}
	wg.Wait()
	out := scrape(t, r)
	if !strings.Contains(out, `c_total{k="a"} 3000`) || !strings.Contains(out, `h_seconds_count{k="c"} 2000`) {
		t.Errorf("lost updates:\n%s", out)
	}
}
