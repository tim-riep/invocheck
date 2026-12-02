package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/limits"
	"github.com/tim-riep/invocheck/server/store"
)

// tenantGate is a worker whose checks of one tenant wait for release;
// the other tenants' checks are done at once.
type tenantGate struct {
	w       checker.Worker
	tenant  int64
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (g *tenantGate) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	if req.TenantID == g.tenant {
		g.started <- struct{}{}
		select {
		case <-g.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return g.w.Check(ctx, req)
}

func (g *tenantGate) open() { g.once.Do(func() { close(g.release) }) }

// limitsServer is a server whose tenants' limits are enforced, with the
// worker w, and the limits of acme set to l.
func limitsServer(t *testing.T, c config.Config, w checker.Worker, l store.Limits) (*fixture, *store.Tenant, *store.Tenant) {
	t.Helper()
	d, db, keys := testDeps(t, c, w)
	ctx := context.Background()
	acme, _ := db.TenantBySlug(ctx, "acme")
	beta, _ := db.TenantBySlug(ctx, "beta")
	if err := db.SetTenantLimits(ctx, acme.ID, l); err != nil {
		t.Fatal(err)
	}
	g := limits.New(db, nil, nil)
	d.Limits = g
	// This manager uses the guard; the one of testDeps stops, as it would
	// claim the jobs of the table too.
	stopJobs(d.Jobs)
	jm := jobs.New(jobs.Options{
		DB: db, Worker: d.Worker, Dir: filepath.Join(t.TempDir(), "buffer"), Runners: c.Jobs.Workers, Queue: c.Jobs.Queue, TenantQueue: c.Jobs.TenantQueue,
		CheckTimeout: c.Jobs.CheckTimeout.D(), MaxAttempts: 1, TTL: c.Buffer.TTL.D(), KeepExpired: c.Buffer.KeepExpired.D(),
		Slots: g.Claims(), Refund: g.RefundJob,
	})
	rctx, cancel := context.WithCancel(ctx)
	if err := jm.Start(rctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); jm.Stop(5 * time.Second) })
	g.OnRelease(jm.Wake)
	d.Jobs = jm
	s := httptest.NewServer(New(c, d))
	t.Cleanup(s.Close)
	return &fixture{Server: s, db: db, jobs: jm, keys: keys}, acme, beta
}

func retryAfter(t *testing.T, resp *http.Response) int {
	t.Helper()
	n, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if err != nil || n < 1 {
		t.Fatalf("Retry-After %q", resp.Header.Get("Retry-After"))
	}
	return n
}

func TestTenantRateLimit(t *testing.T) {
	f, _, _ := limitsServer(t, testConfig(nil), nil, store.Limits{PerMinute: 2})
	for range 2 {
		if resp, _ := f.do(t, "GET", "acme", "/api/v1/jobs"); resp.StatusCode != 200 {
			t.Fatalf("within the limit: %s", resp.Status)
		}
	}
	resp, b := f.do(t, "GET", "acme", "/api/v1/jobs")
	if resp.StatusCode != http.StatusTooManyRequests || errorCode(t, b) != "tenant_rate_limited" {
		t.Fatalf("over the limit: %s %s", resp.Status, b)
	}
	if n := retryAfter(t, resp); n > 30 {
		t.Fatalf("Retry-After %d, want the time to the next request (30 s)", n)
	}
	// Another tenant is not affected.
	for range 5 {
		if resp, _ := f.do(t, "GET", "beta", "/api/v1/jobs"); resp.StatusCode != 200 {
			t.Fatalf("beta: %s", resp.Status)
		}
	}
}

func TestTenantMaxUpload(t *testing.T) {
	inv := read(t, validCase)
	f, _, _ := limitsServer(t, testConfig(nil), nil, store.Limits{MaxUpload: int64(len(inv) - 1)})
	for _, path := range []string{"/api/v1/check", "/api/v1/jobs"} {
		resp, b := post(t, f.URL+"/acme"+path, "application/xml", inv, "Authorization", f.bearer("acme"))
		if resp.StatusCode != http.StatusRequestEntityTooLarge || errorCode(t, b) != "too_large" {
			t.Fatalf("%s: %s %s", path, resp.Status, b)
		}
	}
	if resp, b := post(t, f.URL+"/beta/api/v1/check", "application/xml", inv, "Authorization", f.bearer("beta")); resp.StatusCode != 200 {
		t.Fatalf("beta: %s %s", resp.Status, b)
	}
}

func TestTenantDailyQuota(t *testing.T) {
	inv := read(t, validCase)
	f, acme, _ := limitsServer(t, testConfig(nil), nil, store.Limits{DailyQuota: 2})
	if resp, b := post(t, f.URL+"/acme/api/v1/check", "application/xml", inv, "Authorization", f.bearer("acme")); resp.StatusCode != 200 {
		t.Fatalf("first: %s %s", resp.Status, b)
	}
	f.wait(t, "acme", f.submit(t, "acme", inv, ""))
	for _, path := range []string{"/api/v1/check", "/api/v1/jobs"} {
		resp, b := post(t, f.URL+"/acme"+path, "application/xml", inv, "Authorization", f.bearer("acme"))
		if resp.StatusCode != http.StatusTooManyRequests || errorCode(t, b) != "daily_quota" {
			t.Fatalf("%s over the quota: %s %s", path, resp.Status, b)
		}
		if n := retryAfter(t, resp); n > 86400 {
			t.Fatalf("Retry-After %d", n)
		}
	}
	if n, _ := f.db.DailyChecks(context.Background(), acme.ID); n != 2 {
		t.Fatalf("counted %d checks, want 2 (refusals are not counted)", n)
	}
	// A bad request is not counted either.
	if resp, b := post(t, f.URL+"/beta/api/v1/check", "application/xml", inv, "Authorization", f.bearer("beta")); resp.StatusCode != 200 {
		t.Fatalf("beta: %s %s", resp.Status, b)
	}
}

// A job refused for a full queue is not counted against the daily quota,
// not even for a moment: a tenant whose share of the queue is full gets
// tenant_queue_full, also when its quota is used up by the jobs in the
// queue (a count taken first would answer daily_quota), and only a job
// with room in the queue is refused for the quota.
func TestQueueFullCountsNothing(t *testing.T) {
	ctx := context.Background()
	inv := read(t, validCase)
	g := newGate(t)
	c := testConfig(func(c *config.Config) { c.Jobs.Workers = 1; c.Jobs.Queue = 10; c.Jobs.TenantQueue = 1 })
	f, acme, _ := limitsServer(t, c, g, store.Limits{DailyQuota: 2})
	released := false
	defer func() {
		if !released {
			close(g.release)
		}
	}()
	running := f.submit(t, "acme", inv, "")
	<-g.started
	queued := f.submit(t, "acme", inv, "")
	for range 3 {
		resp, b := post(t, f.URL+"/acme/api/v1/jobs", "application/xml", inv, "Authorization", f.bearer("acme"))
		if resp.StatusCode != http.StatusTooManyRequests || errorCode(t, b) != "tenant_queue_full" {
			t.Fatalf("a job beyond the tenant's share: %s %s", resp.Status, b)
		}
	}
	if n, _ := f.db.DailyChecks(ctx, acme.ID); n != 2 {
		t.Fatalf("counted %d checks, want 2 (a full queue counts nothing)", n)
	}
	close(g.release)
	released = true
	f.wait(t, "acme", running)
	f.wait(t, "acme", queued)
	resp, b := post(t, f.URL+"/acme/api/v1/jobs", "application/xml", inv, "Authorization", f.bearer("acme"))
	if resp.StatusCode != http.StatusTooManyRequests || errorCode(t, b) != "daily_quota" {
		t.Fatalf("a job over the quota with room in the queue: %s %s", resp.Status, b)
	}
}

// A tenant at its limit of checks at once gets 429 for another sync
// check, while another tenant's checks go through.
func TestTenantConcurrentSync(t *testing.T) {
	inv := read(t, validCase)
	// acme is the first tenant of the fresh database: id 1.
	g := &tenantGate{w: local(t), tenant: 1, started: make(chan struct{}, 10), release: make(chan struct{})}
	f, acme, _ := limitsServer(t, testConfig(nil), g, store.Limits{Concurrent: 1})
	if acme.ID != 1 {
		t.Fatalf("acme has id %d", acme.ID)
	}
	defer g.open()
	done := make(chan int)
	go func() {
		resp, _ := post(t, f.URL+"/acme/api/v1/check", "application/xml", inv, "Authorization", f.bearer("acme"))
		done <- resp.StatusCode
	}()
	<-g.started
	resp, b := post(t, f.URL+"/acme/api/v1/check", "application/xml", inv, "Authorization", f.bearer("acme"))
	if resp.StatusCode != http.StatusTooManyRequests || errorCode(t, b) != "too_many_checks" {
		t.Fatalf("second check: %s %s", resp.Status, b)
	}
	retryAfter(t, resp)
	if resp, b := post(t, f.URL+"/beta/api/v1/check", "application/xml", inv, "Authorization", f.bearer("beta")); resp.StatusCode != 200 {
		t.Fatalf("beta while acme is busy: %s %s", resp.Status, b)
	}
	g.open()
	if s := <-done; s != 200 {
		t.Fatalf("first check: %d", s)
	}
	if resp, b := post(t, f.URL+"/acme/api/v1/check", "application/xml", inv, "Authorization", f.bearer("acme")); resp.StatusCode != 200 {
		t.Fatalf("after the first: %s %s", resp.Status, b)
	}
}

// A noisy tenant with a backlog of jobs does not starve another tenant:
// the quiet tenant's job is done while the noisy tenant's jobs still
// wait, with every runner free for it but the noisy tenant's one slot.
func TestNoisyTenantDoesNotStarve(t *testing.T) {
	inv := read(t, validCase)
	c := testConfig(func(c *config.Config) { c.Jobs.Workers = 2 })
	g := &tenantGate{w: local(t), tenant: 1, started: make(chan struct{}, 100), release: make(chan struct{})}
	f, acme, _ := limitsServer(t, c, g, store.Limits{Concurrent: 1})
	if acme.ID != 1 {
		t.Fatalf("acme has id %d", acme.ID)
	}
	defer g.open()
	var noisy []string
	for range 20 {
		noisy = append(noisy, f.submit(t, "acme", inv, ""))
	}
	<-g.started
	quiet := f.wait(t, "beta", f.submit(t, "beta", inv, ""))
	if quiet.Status != "done" {
		t.Fatalf("beta's job: %+v", quiet)
	}
	if d := f.jobs.TenantDepth(acme.ID); d != 19 {
		t.Fatalf("acme's backlog %d, want 19 waiting behind its one running job", d)
	}
	g.open()
	for _, id := range noisy {
		if j := f.wait(t, "acme", id); j.Status != "done" {
			t.Fatalf("acme's job: %+v", j)
		}
	}
}

// The administrator sets a tenant's limits in the admin panel; both
// panels show them with the usage, and the tenant panel's upload keeps
// to them.
func TestPanelLimits(t *testing.T) {
	f := newPanelServer(t, nil, true)
	g := limits.New(f.db, nil, nil)
	g.SetDefaults(store.Limits{PerMinute: 1000})
	f.pn.SetLimits(g)
	b := f.english(t)
	b.adminLogin()
	base := url.Values{"name": {"Acme"}, "enabled": {"on"}, "password_login": {"on"}}
	with := func(k, v string) url.Values {
		f := url.Values{}
		for a, b := range base {
			f[a] = b
		}
		f.Set(k, v)
		return f
	}
	for _, tc := range []struct {
		form url.Values
		text string
	}{
		{with("concurrent", "-1"), "0 to 10000"},
		{with("per_minute", "x"), "0 to 1000000"},
		{with("daily_quota", "1e3"), "0 to 1000000000"},
		{with("max_upload", "12"), "at least 1KiB"},
		{with("max_upload", "big"), "at least 1KiB"},
	} {
		resp, body := b.post("/admin/tenants/acme", tc.form)
		wantStatus(t, tc.form.Encode(), resp, body, 400)
		if !strings.Contains(body, tc.text) {
			t.Errorf("%s: no %q in %.300s", tc.form.Encode(), tc.text, body)
		}
	}
	// 0 is no limit, as empty.
	resp, body := b.post("/admin/tenants/acme", with("max_upload", "0"))
	wantStatus(t, "max_upload 0", resp, body, 200)
	form := with("concurrent", "3")
	form.Set("per_minute", "600")
	form.Set("max_upload", "1MiB")
	form.Set("daily_quota", "1")
	resp, body = b.post("/admin/tenants/acme", form)
	wantStatus(t, "save", resp, body, 200)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	want := store.Limits{Concurrent: 3, PerMinute: 600, MaxUpload: 1 << 20, DailyQuota: 1}
	if acme.Settings.Limits != want {
		t.Fatalf("stored %+v", acme.Settings.Limits)
	}
	for _, s := range []string{"the server&#39;s default applies: API requests a minute: 1000", `name="max_upload" value="1MiB"`, `name="daily_quota" min="0" max="1000000000" value="1"`, "Limits and usage", "0 / 1"} {
		if !strings.Contains(body, s) {
			t.Errorf("admin page without %q", s)
		}
	}

	o := f.english(t)
	o.login("acme", "owner@acme.test")
	uploadInvoiceAt(t, o, "/acme")
	_, body = o.get("/acme/panel/")
	for _, s := range []string{"Limits and usage", "Checks today (UTC)", "1 / 1", "1MiB", "0 / 3"} {
		if !strings.Contains(body, s) {
			t.Errorf("dashboard without %q: %.3000s", s, body)
		}
	}
	// The quota is used up: the upload is refused.
	ct, mb := multipartBody(t, map[string]string{"csrf": o.csrf, "lang": "en"}, read(t, validCase))
	req, _ := http.NewRequest("POST", f.URL+"/acme/panel/upload", strings.NewReader(string(mb)))
	req.Header.Set("Content-Type", ct)
	resp, body = o.do(req)
	wantStatus(t, "upload over the quota", resp, body, http.StatusTooManyRequests)
	if !strings.Contains(body, "daily quota") || resp.Header.Get("Retry-After") == "" {
		t.Errorf("refusal: %s %.500s", resp.Header.Get("Retry-After"), body)
	}

	// Without limits again, the dashboard says so.
	resp, _ = b.post("/admin/tenants/acme", base)
	wantStatus(t, "clear", resp, "", 200)
	_, body = o.get("/acme/panel/")
	if !strings.Contains(body, "no limit") || !strings.Contains(body, "1000 · 1000 left now") {
		t.Errorf("dashboard without limits: %.2000s", body)
	}
}

// A job waiting because its tenant's only slot is taken by a sync check
// starts as soon as the sync check ends.
func TestJobWaitsForSyncSlot(t *testing.T) {
	inv := read(t, validCase)
	g := &tenantGate{w: local(t), tenant: 1, started: make(chan struct{}, 10), release: make(chan struct{})}
	f, acme, _ := limitsServer(t, testConfig(nil), g, store.Limits{Concurrent: 1})
	if acme.ID != 1 {
		t.Fatalf("acme has id %d", acme.ID)
	}
	defer g.open()
	done := make(chan int)
	go func() {
		resp, _ := post(t, f.URL+"/acme/api/v1/check", "application/xml", inv, "Authorization", f.bearer("acme"))
		done <- resp.StatusCode
	}()
	<-g.started
	id := f.submit(t, "acme", inv, "")
	time.Sleep(100 * time.Millisecond)
	if _, j := f.job(t, "acme", id); j.Status != "queued" {
		t.Fatalf("job while the slot is taken: %s", j.Status)
	}
	g.open()
	if s := <-done; s != 200 {
		t.Fatalf("sync check: %d", s)
	}
	// The time until the job leaves the queue, not until it is done: its
	// check itself took most of the 900 ms under the race detector and a
	// full suite (a flake).
	start := time.Now()
	var started time.Duration
	for {
		if _, j := f.job(t, "acme", id); j.Status != "queued" {
			started = time.Since(start)
			break
		}
		if time.Since(start) > 5*time.Second {
			t.Fatal("the job did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if j := f.wait(t, "acme", id); j.Status != "done" {
		t.Fatalf("job: %+v", j)
	}
	if started > 900*time.Millisecond {
		t.Errorf("the job started %s after the slot was freed: not woken", started)
	}
}

// takenID is a worker that checks the invoice and then records a job of
// the check's id, so the panel's record of the check fails.
type takenID struct {
	w   checker.Worker
	db  *store.DB
	off atomic.Bool
}

func (k *takenID) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	rep, err := k.w.Check(ctx, req)
	if err == nil && !k.off.Load() {
		err = k.db.CreateJob(ctx, &store.Job{ID: req.ID, TenantID: req.TenantID, Mode: store.ModeSync, State: store.StateDone,
			ExpiresAt: k.db.Now().Add(time.Hour)})
	}
	return rep, err
}

// A panel upload whose check could not be recorded shows an error, not
// the report, and is taken back from the daily quota: the user gets
// nothing for it and may try again.
func TestPanelUploadNotRecordedIsRefunded(t *testing.T) {
	k := &takenID{w: local(t)}
	f := newPanelServerWith(t, nil, true, k)
	k.db = f.db
	g := limits.New(f.db, nil, nil)
	g.SetDefaults(store.Limits{DailyQuota: 5})
	f.pn.SetLimits(g)
	b := f.english(t)
	b.login("acme", "owner@acme.test")
	b.get("/acme/panel/upload")
	ct, mb := multipartBody(t, map[string]string{"csrf": b.csrf, "lang": "en"}, read(t, validCase))
	req, _ := http.NewRequest("POST", f.URL+"/acme/panel/upload", strings.NewReader(string(mb)))
	req.Header.Set("Content-Type", ct)
	resp, body := b.do(req)
	wantStatus(t, "upload not recorded", resp, body, http.StatusInternalServerError)
	acme, _ := f.db.TenantBySlug(context.Background(), "acme")
	if n, err := f.db.DailyChecks(context.Background(), acme.ID); err != nil || n != 0 {
		t.Errorf("checks counted today after an upload not recorded: %d, %v; want 0", n, err)
	}
	// A recorded upload counts.
	k.off.Store(true)
	uploadInvoiceAt(t, b, "/acme")
	if n, err := f.db.DailyChecks(context.Background(), acme.ID); err != nil || n != 1 {
		t.Errorf("checks counted today after a recorded upload: %d, %v; want 1", n, err)
	}
}
