package app

import (
	"context"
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
	for _, s := range []string{`href="/admin/stats"`, "By processing mode", "asynchronous (polling)", "Not countable", `name="period"`} {
		if !strings.Contains(body, s) {
			t.Errorf("stats page has no %q", s)
		}
	}
	resp, body = b.get("/admin/stats?period=all&by=tenant&format=csv")
	wantStatus(t, "csv", resp, body, 200)
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("content type %q", ct)
	}
	wantCSV := "tenant_id,tenant,checks,countable,not_countable,documents\n" +
		itoa(acme.ID) + ",acme,4,3,1,1\n" +
		itoa(beta.ID) + ",beta – Beta & Söhne,1,1,0,1\n"
	if body != wantCSV {
		t.Errorf("csv:\n%s\nwant\n%s", body, wantCSV)
	}
	resp, body = b.get("/admin/stats?period=month&by=mode&tenant=acme&format=csv")
	wantStatus(t, "csv by month", resp, body, 200)
	if lines := strings.Split(strings.TrimSpace(body), "\n"); len(lines) != 3 || lines[0] != "month,mode,checks,countable,not_countable,documents" {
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
	resp, body = b.get("/admin/measurement")
	wantStatus(t, "measurement page", resp, body, 200)
	if !strings.Contains(body, "no measurement outbox") {
		t.Errorf("no note: %.800s", body)
	}
}
