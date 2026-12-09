package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/store"
)

var (
	workerOnce sync.Once
	worker     *checker.LocalWorker
	workerErr  error
)

// local is one compiled worker for all tests.
func local(t *testing.T) *checker.LocalWorker {
	t.Helper()
	workerOnce.Do(func() {
		worker, workerErr = checker.NewLocal(invocheck.Options{SkipHTML: true}, 4)
	})
	if workerErr != nil {
		t.Fatal(workerErr)
	}
	return worker
}

func TestMain(m *testing.M) {
	slog.SetDefault(testLogger(nil))
	code := m.Run()
	if worker != nil {
		worker.Close()
	}
	// No key, password, secret or e-mail address in any info line of the
	// run.
	if leaks := logLeaks(infoLogs.String()); len(leaks) > 0 && code == 0 {
		fmt.Fprintf(os.Stderr, "the server logged what it must not (%d lines):\n", len(leaks))
		for i, l := range leaks {
			if i == 20 {
				break
			}
			fmt.Fprintln(os.Stderr, "  ", l)
		}
		code = 1
	} else if code == 0 && !strings.Contains(infoLogs.String(), "msg=request") {
		fmt.Fprintln(os.Stderr, "no request was logged: the log redaction check saw nothing")
		code = 1
	}
	os.Exit(code)
}

const (
	validCase   = "../../tests/ubl/BASE/valid-header-invoice.xml"
	invalidCase = "../../tests/ubl/BR-2/invalid-number-missing.xml"
)

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func testConfig(mod func(*config.Config)) config.Config {
	c := config.Default()
	if mod != nil {
		mod(&c)
	}
	return c
}

// fixture is a server with the tenants acme and beta in a fresh database,
// each with one API key.
type fixture struct {
	*httptest.Server
	db    *store.DB
	jobs  *jobs.Manager
	cb    *callback.Deliverer
	clock *clock
	keys  map[string]string // slug: key
}

// clock is the time of the database in the tests: now plus an offset
// that a test can move forward.
type clock struct{ offset atomic.Int64 }

func (c *clock) Now() time.Time          { return time.Now().Add(time.Duration(c.offset.Load())) }
func (c *clock) Advance(d time.Duration) { c.offset.Add(int64(d)) }

// clocks are the clocks of the databases of testDeps.
var clocks sync.Map

// clockOf is the clock testDeps gave db.
func clockOf(db *store.DB) *clock {
	c, _ := clocks.Load(db)
	return c.(*clock)
}

// bearer is the Authorization header with the key of the tenant.
func (f *fixture) bearer(slug string) string { return "Bearer " + f.keys[slug] }

// testDeps returns the dependencies of New over a fresh database with the
// tenants acme and beta and a key for each.
func testDeps(t *testing.T, c config.Config, w checker.Worker) (Deps, *store.DB, map[string]string) {
	t.Helper()
	if w == nil {
		w = local(t)
	}
	ctx := context.Background()
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	// The clock is set before the jobs manager starts: its runners read
	// it while they poll the queue.
	clk := &clock{}
	db.Now = clk.Now
	clocks.Store(db, clk)
	t.Cleanup(func() { clocks.Delete(db) })
	keys := map[string]string{}
	for _, slug := range []string{"acme", "beta"} {
		tn, err := db.CreateTenant(ctx, slug, "")
		if err != nil {
			t.Fatal(err)
		}
		key, hash, hint := auth.NewAPIKey(tn.KeyPrefix)
		if _, err := db.CreateAPIKey(ctx, tn.ID, "test", hash, hint, nil); err != nil {
			t.Fatal(err)
		}
		keys[slug] = key
	}
	log := testLogger(nil)
	// The profiles are read for every check (no cache).
	w = WithProfiles(w, db, 0)
	jm := newJobs(t, c, db, w, filepath.Join(t.TempDir(), "buffer"))
	// The deliverer's loop is not started: tests call RunDue.
	cb := NewDeliverer(c, db, jm, log)
	return Deps{Worker: w, Profiles: db, Shares: db, Handled: db, Jobs: jm, Callbacks: cb, Directory: DBDirectory{DB: db, Log: log}, Keys: db, Log: log}, db, keys
}

// newJobs starts a jobs manager for the test, with the sweeper off (tests
// call SweepNow).
func newJobs(t *testing.T, c config.Config, db *store.DB, w checker.Worker, dir string) *jobs.Manager {
	t.Helper()
	jm := jobs.New(jobs.Options{
		DB: db, Worker: w, Dir: dir, Runners: c.Jobs.Workers, Queue: c.Jobs.Queue, TenantQueue: c.Jobs.TenantQueue,
		CheckTimeout: c.Jobs.CheckTimeout.D(), MaxAttempts: c.Jobs.MaxAttempts, TTL: c.Buffer.TTL.D(),
		KeepExpired: c.Buffer.KeepExpired.D(),
	})
	ctx, cancel := context.WithCancel(context.Background())
	if err := jm.Start(ctx); err != nil {
		t.Fatal(err)
	}
	stop := func() { cancel(); jm.Stop(5 * time.Second) }
	stops.Store(jm, stop)
	t.Cleanup(func() { stops.Delete(jm); stop() })
	return jm
}

// stops are the stop functions of the managers of newJobs.
var stops sync.Map

// stopJobs stops a manager of newJobs before the test ends: one that a
// test replaces must not claim the jobs of the table meanwhile.
func stopJobs(jm *jobs.Manager) {
	if f, ok := stops.Load(jm); ok {
		f.(func())()
	}
}

func newServer(t *testing.T, c config.Config, w checker.Worker) *fixture {
	t.Helper()
	d, db, keys := testDeps(t, c, w)
	clk := clockOf(db)
	s := httptest.NewServer(New(c, d))
	t.Cleanup(s.Close)
	return &fixture{Server: s, db: db, jobs: d.Jobs, cb: d.Callbacks, clock: clk, keys: keys}
}

func post(t *testing.T, url, ctype string, body []byte, hdr ...string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", ctype)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func errorCode(t *testing.T, b []byte) string {
	t.Helper()
	var e httpx.ErrorBody
	if err := json.Unmarshal(b, &e); err != nil {
		t.Fatalf("no JSON error: %s", b)
	}
	return e.Error.Code
}

type result struct {
	ID          string `json:"id"`
	Verdict     string `json:"verdict"`
	Valid       bool   `json:"valid"`
	Language    string `json:"language"`
	Format      string `json:"format"`
	Explanation string `json:"explanation"`
	HTML        string `json:"html"`
	Findings    []struct {
		Rule    string `json:"rule"`
		Message string `json:"message"`
	} `json:"findings"`
}

func decode(t *testing.T, b []byte) result {
	t.Helper()
	var r result
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return r
}

func TestSyncValid(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	resp, b := post(t, s.URL+"/acme/api/v1/check", "application/xml", read(t, validCase), "Authorization", s.bearer("acme"))
	if resp.StatusCode != 200 {
		t.Fatalf("%s: %s", resp.Status, b)
	}
	r := decode(t, b)
	if r.Verdict != "valid" || !r.Valid || r.Format != "ubl-invoice" || r.Language != "de" || len(r.ID) != 26 || r.Explanation == "" || r.HTML != "" {
		t.Errorf("%s", b)
	}
	if !strings.Contains(string(b), `"findings":[]`) {
		t.Errorf("findings of a valid invoice are not an empty list: %s", b)
	}
	if resp.Header.Get("X-Invocheck-Verdict") != "valid" || resp.Header.Get("X-Request-Id") == "" {
		t.Errorf("headers %v", resp.Header)
	}
}

func multipartBody(t *testing.T, fields map[string]string, invoice []byte) (string, []byte) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("invoice", "invoice.xml")
	fw.Write(invoice)
	mw.Close()
	return mw.FormDataContentType(), buf.Bytes()
}

func TestSyncInvalidMultipart(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	ct, body := multipartBody(t, map[string]string{"lang": "en", "html": "1", "other": "x"}, read(t, invalidCase))
	resp, b := post(t, s.URL+"/beta/api/v1/check", ct, body, "X-API-Key", s.keys["beta"])
	if resp.StatusCode != 200 {
		t.Fatalf("%s: %s", resp.Status, b)
	}
	r := decode(t, b)
	if r.Verdict != "invalid" || r.Valid || r.Language != "en" || len(r.Findings) != 1 || r.Findings[0].Rule != "BR-02" {
		t.Errorf("%s", b)
	}
	if !strings.Contains(r.HTML, "<html") {
		t.Errorf("html=1 gives no HTML")
	}
}

func TestSyncHTML(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	resp, b := post(t, s.URL+"/acme/api/v1/check?lang=en", "text/xml", read(t, invalidCase), "Accept", "text/html,application/xhtml+xml,*/*;q=0.8", "Authorization", s.bearer("acme"))
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("%s %s", resp.Status, resp.Header.Get("Content-Type"))
	}
	if !strings.Contains(string(b), "BR-02") || resp.Header.Get("Content-Security-Policy") == "" {
		t.Errorf("HTML report without the finding or CSP")
	}
}

func TestErrors(t *testing.T) {
	s := newServer(t, testConfig(func(c *config.Config) { c.HTTP.MaxBody = 1000 }), nil)
	big := bytes.Repeat([]byte("<a/>"), 1000)
	for _, tc := range []struct {
		name, path, ctype string
		body              []byte
		status            int
		code              string
	}{
		{"over the limit", "/acme/api/v1/check", "application/xml", big, 413, "too_large"},
		{"multipart over the limit", "/acme/api/v1/check", "", big, 413, "too_large"},
		{"wrong type", "/acme/api/v1/check", "application/json", []byte(`{}`), 415, "unsupported_media_type"},
		{"no type", "/acme/api/v1/check", "", []byte(`<a/>`), 415, "unsupported_media_type"},
		{"empty", "/acme/api/v1/check", "application/xml", nil, 400, "bad_request"},
		{"bad lang", "/acme/api/v1/check?lang=fr", "application/xml", []byte("<a/>"), 400, "bad_request"},
		{"unknown tenant", "/gamma/api/v1/check", "application/xml", []byte("<a/>"), 404, "not_found"},
		{"reserved", "/admin/api/v1/check", "application/xml", []byte("<a/>"), 404, "not_found"},
		{"unknown endpoint", "/acme/api/v1/nothing", "application/xml", []byte("<a/>"), 404, "not_found"},
	} {
		ctype, body := tc.ctype, tc.body
		if tc.name == "multipart over the limit" {
			ctype, body = multipartBody(t, nil, big)
		}
		req, _ := http.NewRequest("POST", s.URL+tc.path, bytes.NewReader(body))
		req.Header.Set("Authorization", s.bearer("acme"))
		if ctype != "" {
			req.Header.Set("Content-Type", ctype)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tc.status || errorCode(t, b) != tc.code {
			t.Errorf("%s: %s %s", tc.name, resp.Status, b)
		}
	}
	resp, err := http.Get(s.URL + "/healthz")
	if err != nil || resp.StatusCode != 200 {
		t.Errorf("healthz: %v %v", resp, err)
	}
}

func TestSubdomainAddressing(t *testing.T) {
	c := testConfig(func(c *config.Config) { c.Tenancy = config.Tenancy{Addressing: "subdomain", BaseDomain: "example.com"} })
	s := newServer(t, c, nil)
	for host, want := range map[string]int{"acme.example.com": 200, "gamma.example.com": 404, "admin.example.com": 404, "shared.example.com": 404, "example.com": 200} {
		req, _ := http.NewRequest("POST", s.URL+"/api/v1/check", bytes.NewReader(read(t, validCase)))
		req.Header.Set("Authorization", s.bearer("acme"))
		req.Host = host
		req.Header.Set("Content-Type", "application/xml")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("%s: %s, want %d", host, resp.Status, want)
		}
	}
	// The bare base domain is the shared entry point, where the key names
	// the tenant (D10); shared.{base} is reserved and nothing.
	// The path prefix of a tenant means nothing in subdomain mode.
	req, _ := http.NewRequest("POST", s.URL+"/acme/api/v1/check", bytes.NewReader(read(t, validCase)))
	req.Host = "beta.example.com"
	req.Header.Set("Authorization", s.bearer("beta"))
	req.Header.Set("Content-Type", "application/xml")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("path prefix in subdomain mode: %s", resp.Status)
	}
}

func TestSyncTimeout(t *testing.T) {
	s := newServer(t, testConfig(func(c *config.Config) { c.HTTP.SyncTimeout = config.Duration(time.Microsecond) }), nil)
	resp, b := post(t, s.URL+"/acme/api/v1/check", "application/xml", read(t, validCase), "Authorization", s.bearer("acme"))
	if resp.StatusCode != 503 || errorCode(t, b) != "sync_timeout" || resp.Header.Get("Retry-After") == "" {
		t.Errorf("%s %s", resp.Status, b)
	}
}

// gated holds every check until release is closed.
type gated struct {
	w       checker.Worker
	started chan struct{}
	release chan struct{}
}

func (g *gated) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	close(g.started)
	<-g.release
	return g.w.Check(ctx, req)
}

func TestGracefulShutdown(t *testing.T) {
	g := &gated{w: local(t), started: make(chan struct{}), release: make(chan struct{})}
	c := testConfig(nil)
	d, _, keys := testDeps(t, c, g)
	srv := httpx.NewServer(c.HTTP, New(c, d), d.Log)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- httpx.Serve(ctx, srv, ln, 30*time.Second) }()

	type answer struct {
		status int
		body   []byte
		err    error
	}
	got := make(chan answer, 1)
	go func() {
		req, _ := http.NewRequest("POST", "http://"+ln.Addr().String()+"/acme/api/v1/check", bytes.NewReader(read(t, validCase)))
		req.Header.Set("Content-Type", "application/xml")
		req.Header.Set("Authorization", "Bearer "+keys["acme"])
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			got <- answer{err: err}
			return
		}
		b, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		got <- answer{resp.StatusCode, b, err}
	}()
	<-g.started
	stop() // SIGTERM
	time.Sleep(50 * time.Millisecond)
	// New connections are refused while the check is in flight.
	if conn, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second); err == nil {
		conn.Close()
		t.Error("the server accepts connections after shutdown began")
	}
	close(g.release)
	a := <-got
	if a.err != nil || a.status != 200 || decode(t, a.body).Verdict != "valid" {
		t.Errorf("in-flight check: %d %s %v", a.status, a.body, a.err)
	}
	if err := <-served; err != nil {
		t.Errorf("Serve: %v", err)
	}
}
