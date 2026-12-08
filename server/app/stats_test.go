package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/measure"
	"github.com/tim-riep/invocheck/server/measure/outbox"
	"github.com/tim-riep/invocheck/server/panel"
	"github.com/tim-riep/invocheck/server/store"
)

// measuredServer is a plain-HTTP server whose local worker records its
// checks through an outbox into a measurement store (in-process delivery
// as in all-in-one), with the admin panel's statistics and measurement
// page on it. The outbox is not started: a test delivers with Step.
func measuredServer(t *testing.T) (*fixture, *panelFixture, *measure.Store, *outbox.Outbox) {
	t.Helper()
	ms, err := measure.Open(context.Background(), filepath.Join(t.TempDir(), "measure.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ms.Close() })
	w, err := checker.NewLocal(invocheck.Options{SkipHTML: true}, 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	ob, err := outbox.Open(context.Background(), filepath.Join(t.TempDir(), "outbox.db"), outbox.SinkFunc(ms.Ingest), outbox.Options{Source: "test-worker"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ob.Close(time.Second) })
	w.Measure(ob, "test-worker", nil)
	c := testConfig(func(c *config.Config) { c.HTTP.InsecureCookies = true })
	d, db, keys := testDeps(t, c, w)
	pn := panel.New(panel.Options{
		DB: db, Worker: w, Jobs: d.Jobs, InsecureCookies: true, SyncTimeout: c.HTTP.SyncTimeout.D(),
		BufferTTL: c.Buffer.TTL.D(), BufferMaxTTL: c.Buffer.MaxTTL.D(), Password: cheap, Log: d.Log,
	})
	adm := NewAdmin(c, pn, w, d.Jobs)
	adm.SetStats(ms)
	adm.SetOutbox(ob)
	d.Panel, d.Admin = pn, adm
	s := httptest.NewServer(New(c, d))
	t.Cleanup(s.Close)
	ctx := context.Background()
	if err := db.UpdateTenantAdmin(ctx, mustTenant(t, db, "beta").ID, store.TenantAdmin{Name: "Beta & Söhne", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	pf := &panelFixture{Server: s, db: db, jobs: d.Jobs, keys: keys, users: map[string]*store.User{}, clock: &clock{}}
	for _, u := range []struct{ slug, email, role string }{
		{"acme", "owner@acme.test", store.RoleOwner},
		{"", "admin@platform.test", store.RoleAdmin},
	} {
		tenantID := store.Platform
		if u.slug != "" {
			tenantID = mustTenant(t, db, u.slug).ID
		}
		if _, err := db.CreateUser(ctx, tenantID, u.email, auth.HashPassword(testPassword, cheap), u.role); err != nil {
			t.Fatal(err)
		}
	}
	return &fixture{Server: s, db: db, jobs: d.Jobs, cb: d.Callbacks, clock: &clock{}, keys: keys}, pf, ms, ob
}

func mustTenant(t *testing.T, db *store.DB, slug string) *store.Tenant {
	t.Helper()
	tn, err := db.TenantBySlug(context.Background(), slug)
	if err != nil {
		t.Fatal(err)
	}
	return tn
}

// TestMeasuredChecks: every mode is measured with its tenant; the same
// document twice is two checks and one document; an input without a key
// is not countable; the admin panel shows it all and exports CSV.
func TestMeasuredChecks(t *testing.T) {
	f, pf, ms, ob := measuredServer(t)
	valid := read(t, validCase)
	sync := func(slug string, body []byte) {
		t.Helper()
		resp, b := post(t, f.URL+"/"+slug+"/api/v1/check", "application/xml", body, "Authorization", f.bearer(slug))
		if resp.StatusCode != 200 {
			t.Fatalf("check: %s %s", resp.Status, b)
		}
	}
	sync("acme", valid)
	sync("acme", valid)
	sync("acme", []byte(`<?xml version="1.0"?><Order xmlns="urn:example:order"><ID>1</ID></Order>`))
	f.wait(t, "acme", f.submit(t, "acme", valid, ""))
	sync("beta", valid)

	ctx := context.Background()
	// The events wait in the outbox until a batch is sent.
	b := pf.english(t)
	b.adminLogin()
	resp, body := b.get("/admin/measurement")
	wantStatus(t, "measurement page", resp, body, 200)
	for _, s := range []string{`href="/admin/measurement"`, "Events waiting", "<td>5</td>", "the measurement database of this process", "never"} {
		if !strings.Contains(body, s) {
			t.Errorf("measurement page has no %q: %.2000s", s, body)
		}
	}
	if rows, _ := ms.Stats(ctx, measure.Query{}); len(rows) != 0 {
		t.Fatalf("measured before the outbox sent: %+v", rows)
	}
	if err := ob.Step(ctx, true); err != nil {
		t.Fatal(err)
	}
	resp, body = b.get("/admin/measurement?format=json")
	wantStatus(t, "measurement json", resp, body, 200)
	if !strings.Contains(body, `"events":0`) || !strings.Contains(body, `"delivered_batches":1`) {
		t.Errorf("measurement json %s", body)
	}
	acme, beta := mustTenant(t, f.db, "acme"), mustTenant(t, f.db, "beta")
	rows, err := ms.Stats(ctx, measure.Query{Group: []string{measure.ByTenant, measure.ByMode}})
	if err != nil {
		t.Fatal(err)
	}
	want := []measure.Row{
		{TenantID: acme.ID, Mode: "poll", Checks: 1, Countable: 1},
		{TenantID: acme.ID, Mode: "sync", Checks: 3, Countable: 2, Uncountable: 1, Documents: 1},
		{TenantID: beta.ID, Mode: "sync", Checks: 1, Countable: 1, Documents: 1},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows %+v, want %+v", rows, want)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d: %+v, want %+v", i, rows[i], want[i])
		}
	}

	// The admin panel.
	resp, body = b.get("/admin/stats")
	wantStatus(t, "stats page", resp, body, 200)
	for _, s := range []string{`href="/admin/stats"`, "By processing mode", "asynchronous (polling)", "Not countable", `name="period"`,
		// The by-mode table with duplicates: sync 4 checks, 3 countable, 2 documents
		// (acme's and beta's), 1 duplicate; the poll job is a duplicate of acme's.
		"<td>synchronous</td><td>4</td><td>3</td><td>1</td><td>2</td><td>1</td>",
		"<td>asynchronous (polling)</td><td>1</td><td>1</td><td>0</td><td>0</td><td>1</td>",
		// The charts: one per mode by day, with a tooltip per bar.
		"Over time", `<figure class="chart">`, "<svg ", "synchronous · checks: 4", "asynchronous (callback) · checks: 0",
		"checks: 4, new documents: 2, duplicates: 1, not countable: 1", "New documents", `class="s2"`} {
		if !strings.Contains(body, s) {
			t.Errorf("stats page has no %q", s)
		}
	}
	// The tenants side by side, busiest first, each linked to its page.
	ia, ib := strings.Index(body, ">acme</a></td><td>4</td><td>3</td><td>1</td><td>1</td><td>2</td>"), strings.Index(body, ">beta – Beta &amp; Söhne</a></td><td>1</td>")
	if !strings.Contains(body, "By tenant") || ia < 0 || ib < ia || !strings.Contains(body, "&amp;period=day&amp;tenant=acme") {
		t.Errorf("by tenant: %d %d", ia, ib)
	}
	if n := strings.Count(body, `<figure class="chart">`); n != 4 || !strings.Contains(body, "e-mail · checks: 0") {
		t.Errorf("%d charts, want 4 (a chart per mode, e-mail too)", n)
	}
	if _, body = b.get("/admin/stats?tenant=beta"); strings.Contains(body, "By tenant") {
		t.Error("the tenants side by side on the page of one tenant")
	}
	resp, body = b.get("/admin/stats?period=week&by=mode")
	if !strings.Contains(body, `href="/admin/stats?by=mode&amp;format=csv&amp;period=week"`) {
		t.Error("the CSV link does not keep the filter")
	}
	resp, body = b.get("/admin/stats?period=all&by=mode")
	wantStatus(t, "stats page, whole range", resp, body, 200)
	if n := strings.Count(body, `<figure class="chart">`); n != 1 || !strings.Contains(body, "asynchronous (polling): checks: 1, new documents: 0, duplicates: 1, not countable: 0") {
		t.Errorf("%d charts for the whole range, want 1 with a bar per mode: %.3000s", n, body)
	}
	resp, body = b.get("/admin/stats?period=day&from=2020-01-01&to=2026-01-01")
	wantStatus(t, "stats page, long range", resp, body, 200)
	if strings.Contains(body, `<figure class="chart">`) || !strings.Contains(body, "too many periods for a chart") {
		t.Error("a chart of 2000 days")
	}
	resp, body = b.get("/admin/stats?period=all&by=tenant&format=csv")
	wantStatus(t, "csv", resp, body, 200)
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("content type %q", ct)
	}
	wantCSV := "tenant_id,tenant,checks,countable,not_countable,documents,duplicates\n" +
		itoa(acme.ID) + ",acme,4,3,1,1,2\n" +
		itoa(beta.ID) + ",beta – Beta & Söhne,1,1,0,1,0\n"
	if body != wantCSV {
		t.Errorf("csv:\n%s\nwant\n%s", body, wantCSV)
	}
	resp, body = b.get("/admin/stats?period=month&by=mode&tenant=acme&format=csv")
	wantStatus(t, "csv by month", resp, body, 200)
	if lines := strings.Split(strings.TrimSpace(body), "\n"); len(lines) != 3 || lines[0] != "month,mode,checks,countable,not_countable,documents,duplicates" {
		t.Errorf("csv by month and mode for acme:\n%s", body)
	}
	resp, body = b.get("/admin/stats?tenant=nobody")
	wantStatus(t, "unknown tenant", resp, body, 404)
	resp, body = b.get("/admin/stats?from=yesterday&period=year")
	wantStatus(t, "bad filter", resp, body, 200)
	if !strings.Contains(body, "The filter is not valid") {
		t.Error("no note on the bad filter")
	}

	// A tenant's owner is no administrator.
	o := pf.english(t)
	o.login("acme", "owner@acme.test")
	for _, p := range []string{"/admin/stats", "/admin/measurement"} {
		resp, _ = o.get(p)
		if resp.StatusCode != http.StatusSeeOther {
			t.Errorf("an owner at %s: %s", p, resp.Status)
		}
	}

	// The tenant's own statistics: acme's checks only, whatever the
	// query asks for.
	for _, q := range []string{"", "?tenant=beta&by=tenant&by=mode"} {
		resp, body = o.get("/acme/panel/stats" + q)
		wantStatus(t, "tenant stats "+q, resp, body, 200)
		for _, s := range []string{`href="/acme/panel/stats" aria-current="page"`, "Over time", `<figure class="chart">`,
			"<td>synchronous</td><td>3</td><td>2</td><td>1</td><td>1</td><td>1</td>",
			"<td>asynchronous (polling)</td><td>1</td><td>1</td><td>0</td><td>0</td><td>1</td>",
			"<th>Total</th><th>4</th><th>3</th><th>1</th><th>1</th><th>2</th>"} {
			if !strings.Contains(body, s) {
				t.Errorf("tenant stats%s has no %q", q, s)
			}
		}
		if strings.Contains(body, "Beta") || strings.Contains(body, `name="tenant"`) || strings.Contains(body, `value="tenant"`) {
			t.Errorf("tenant stats%s show other tenants or a tenant filter", q)
		}
	}
	// The overview: the last 14 days of acme, all modes together.
	resp, body = o.get("/acme/panel/")
	wantStatus(t, "tenant overview", resp, body, 200)
	if n := strings.Count(body, `<figure class="chart">`); n != 1 || !strings.Contains(body, "Checks of the last 14 days · checks: 4") ||
		!strings.Contains(body, "checks: 4, new documents: 1, duplicates: 2, not countable: 1") || !strings.Contains(body, `href="/acme/panel/stats">More statistics`) {
		t.Errorf("overview chart (%d charts)", n)
	}
	resp, body = o.get("/acme/panel/stats?period=all&by=tenant&by=mode&tenant=beta&format=csv")
	wantStatus(t, "tenant csv", resp, body, 200)
	if want := "mode,checks,countable,not_countable,documents,duplicates\npoll,1,1,0,0,1\nsync,3,2,1,1,1\n"; body != want {
		t.Errorf("tenant csv:\n%s\nwant\n%s", body, want)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestAdminStatsNotConfigured(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.english(t)
	b.adminLogin()
	resp, body := b.get("/admin/stats")
	wantStatus(t, "stats page", resp, body, 200)
	if !strings.Contains(body, "measurement is not configured") {
		t.Errorf("no note: %.800s", body)
	}
	o := f.english(t)
	o.login("acme", "member@acme.test")
	resp, body = o.get("/acme/panel/stats")
	wantStatus(t, "tenant stats page", resp, body, 200)
	if !strings.Contains(body, "measurement is not configured") {
		t.Errorf("no note for the tenant: %.800s", body)
	}
	if _, body = o.get("/acme/panel/"); strings.Contains(body, `<figure class="chart">`) {
		t.Error("a chart on the overview without a measurement")
	}
	resp, body = b.get("/admin/measurement")
	wantStatus(t, "measurement page", resp, body, 200)
	if !strings.Contains(body, "no measurement outbox") {
		t.Errorf("no note: %.800s", body)
	}
}

// failingStats is a measurement that cannot be read.
type failingStats struct{}

func (failingStats) Stats(context.Context, measure.Query) ([]measure.Row, error) {
	return nil, errors.New("measurement server down")
}

// TestStatsUnavailable: when the measurement cannot be read the
// statistics pages say so with 502, and the tenant's overview is shown
// without its chart.
func TestStatsUnavailable(t *testing.T) {
	f := newPanelServer(t, nil, true)
	f.admin.SetStats(failingStats{})
	o := f.english(t)
	o.login("acme", "member@acme.test")
	resp, body := o.get("/acme/panel/")
	wantStatus(t, "overview", resp, body, 200)
	if strings.Contains(body, `<figure class="chart">`) || !strings.Contains(body, "Recent checks") {
		t.Errorf("overview with a failing measurement: %.1500s", body)
	}
	resp, body = o.get("/acme/panel/stats")
	wantStatus(t, "tenant stats", resp, body, http.StatusBadGateway)
	a := f.english(t)
	a.adminLogin()
	resp, body = a.get("/admin/stats")
	wantStatus(t, "admin stats", resp, body, http.StatusBadGateway)
	if !strings.Contains(body, "could not be read") {
		t.Errorf("admin stats: %.1500s", body)
	}
}
