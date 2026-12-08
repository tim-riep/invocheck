package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tim-riep/invocheck/server/proxy"
	"github.com/tim-riep/invocheck/server/workerapi"
)

// TestGateway runs the API in front of two worker processes: sync and
// poll checks are answered by the workers, /readyz follows their health.
func TestGateway(t *testing.T) {
	const secret = "0123456789abcdef"
	var servers []*httptest.Server
	var members []proxy.Member
	var calls [2]atomic.Int64
	for i := range 2 {
		api := workerapi.Handler(workerapi.Options{Worker: local(t), Secret: secret, Slots: 4, MaxBody: 64 << 20})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == workerapi.CheckPath {
				calls[i].Add(1)
			}
			api.ServeHTTP(w, r)
		}))
		t.Cleanup(srv.Close)
		servers = append(servers, srv)
		members = append(members, &proxy.RemoteWorker{URL: srv.URL, Secret: secret})
	}
	pool := proxy.New(proxy.Options{Members: members})
	pool.Poll(context.Background())
	c := testConfig(nil)
	d, _, keys := testDeps(t, c, pool)
	d.Ready = pool.Ready
	s := httptest.NewServer(New(c, d))
	t.Cleanup(s.Close)
	f := &fixture{Server: s, jobs: d.Jobs, keys: keys}

	for range 4 {
		resp, b := post(t, s.URL+"/acme/api/v1/check", "application/xml", read(t, validCase), "Authorization", f.bearer("acme"))
		if resp.StatusCode != 200 || decode(t, b).Verdict != "valid" {
			t.Fatalf("%s: %s", resp.Status, b)
		}
	}
	id := f.submit(t, "acme", read(t, validCase), "")
	if j := f.wait(t, "acme", id); j.Status != "done" {
		t.Fatalf("poll job %+v", j)
	}
	// The facts of the invoice come from the worker with the report (it
	// sends no BillingDocument), and the search finds the job.
	if _, b := f.do(t, "GET", "acme", "/api/v1/jobs?q=re-2026-0001&mode=poll"); !strings.Contains(string(b), `"invoice":{"number":"RE-2026-0001","issue_date":"2026-10-17"`) {
		t.Errorf("search of a job checked by a worker: %.600s", b)
	}
	if calls[0].Load() < 2 || calls[1].Load() < 2 {
		t.Errorf("checks per worker: %d, %d", calls[0].Load(), calls[1].Load())
	}
	resp, err := http.Get(s.URL + "/readyz")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("readyz with workers: %v %v", resp, err)
	}
	resp.Body.Close()
	for _, srv := range servers {
		srv.Close()
	}
	for range proxy.DownAfter {
		pool.Poll(context.Background())
	}
	resp, err = http.Get(s.URL + "/readyz")
	if err != nil || resp.StatusCode != 503 {
		t.Errorf("readyz without workers: %v %v", resp, err)
	}
	resp.Body.Close()
	if resp, err := http.Get(s.URL + "/healthz"); err != nil || resp.StatusCode != 200 {
		t.Errorf("healthz without workers: %v %v", resp, err)
	}
	resp, b := post(t, s.URL+"/acme/api/v1/check", "application/xml", read(t, validCase), "Authorization", f.bearer("acme"))
	if resp.StatusCode != 503 || errorCode(t, b) != "no_worker" {
		t.Errorf("check without workers: %s %s", resp.Status, b)
	}
}

func TestAdminWorkersPage(t *testing.T) {
	const secret = "0123456789abcdef"
	api := workerapi.Handler(workerapi.Options{Worker: local(t), Secret: secret, Slots: 4, MaxBody: 64 << 20})
	up := httptest.NewServer(api)
	t.Cleanup(up.Close)
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	pool := proxy.New(proxy.Options{Members: []proxy.Member{
		&proxy.RemoteWorker{URL: up.URL, Secret: secret}, &proxy.RemoteWorker{URL: down.URL, Secret: secret},
	}})
	pool.Poll(context.Background())
	f := newPanelServerWith(t, nil, true, pool)
	b := f.english(t)
	b.adminLogin()
	resp, body := b.get("/admin/workers")
	wantStatus(t, "workers page", resp, body, 200)
	for _, s := range []string{`href="/admin/workers"`, up.URL, down.URL, "<td>up</td>", "<strong>down</strong>"} {
		if !strings.Contains(body, s) {
			t.Errorf("workers page has no %q: %.3000s", s, body)
		}
	}
	if strings.Contains(body, secret) {
		t.Error("the secret is on the page")
	}
	resp, body = b.get("/admin/workers?format=json")
	wantStatus(t, "workers json", resp, body, 200)
	if !strings.Contains(body, `"up":true`) || !strings.Contains(body, `"up":false`) {
		t.Errorf("workers json %s", body)
	}
	o := f.english(t)
	o.login("acme", "owner@acme.test")
	if resp, _ := o.get("/admin/workers"); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("an owner: %s", resp.Status)
	}
	// Without a pool, the page says so.
	g := newPanelServer(t, nil, true)
	a := g.english(t)
	a.adminLogin()
	resp, body = a.get("/admin/workers")
	wantStatus(t, "workers page", resp, body, 200)
	if !strings.Contains(body, "no worker pool") {
		t.Errorf("no note: %.800s", body)
	}
}
