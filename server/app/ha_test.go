package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/buffer"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/panel"
	"github.com/tim-riep/invocheck/server/seal"
)

// A second gateway on the same database (HA milestone H5): a session
// made on one gateway works on the other, a form posted there with the
// token of a page of the other gateway is accepted, and a logout on one
// ends the session on both. The panels keep no session state of their
// own.
func TestPanelSessionAcrossGateways(t *testing.T) {
	a := newPanelServer(t, nil, true)
	c := testConfig(nil)
	pn := panel.New(panel.Options{
		DB: a.db, Worker: local(t), Jobs: a.jobs, SyncTimeout: c.HTTP.SyncTimeout.D(),
		BufferTTL: c.Buffer.TTL.D(), BufferMaxTTL: c.Buffer.MaxTTL.D(), Password: cheap,
		OIDC: NewOIDC(c, a.db, nil), Origin: Origin(c),
	})
	d := Deps{Worker: local(t), Jobs: a.jobs, Directory: DBDirectory{DB: a.db}, Keys: a.db, Panel: pn,
		Admin: NewAdmin(c, pn, nil, a.jobs), Shared: NewShared(c, pn, testSharedDelay), Log: testLogger(&syncBuffer{})}
	bs := httptest.NewTLSServer(New(c, d))
	t.Cleanup(bs.Close)
	b := &panelFixture{Server: bs, db: a.db, jobs: a.jobs, keys: a.keys, users: a.users, clock: a.clock}

	onA := a.browser(t)
	onA.login("acme", "owner@acme.test")
	// The same browser (its cookie jar) against gateway B; both servers
	// are on 127.0.0.1, so the cookies go to both.
	onB := &browser{t: t, f: b, c: onA.c}
	resp, body := onB.get("/acme/panel/")
	wantStatus(t, "panel on gateway B", resp, body, http.StatusOK)
	resp, body = onA.get("/acme/panel/") // a token of a page of gateway A
	wantStatus(t, "panel on gateway A", resp, body, http.StatusOK)
	onB.csrf = onA.csrf
	resp, body = onB.post("/acme/panel/logout", nil)
	wantStatus(t, "logout on gateway B with A's token", resp, body, http.StatusSeeOther)
	resp, _ = onA.get("/acme/panel/")
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("the session ended on B still works on A: %s", resp.Status)
	}
}

// remoteStore hides that a store is an fs provider, so the buffer takes
// the path of a provider without a directory (s3, sftp).
type remoteStore struct{ blob.Store }

// Two gateways on one database and one buffer in a provider (HA
// milestone H3): a job submitted on gateway A is checked by either and
// its report and input are served by both; the files are sealed in the
// provider.
func TestJobAcrossGateways(t *testing.T) {
	c := testConfig(func(c *config.Config) { c.Jobs.Workers = 1 })
	a := newServer(t, c, nil)
	stopJobs(a.jobs)
	dir := t.TempDir()
	fs, err := blob.NewFS(dir)
	if err != nil {
		t.Fatal(err)
	}
	k := make([]byte, seal.KeyLen)
	rand.Read(k)
	master, err := seal.NewMaster(map[string][]byte{"k1": k}, "k1")
	if err != nil {
		t.Fatal(err)
	}
	buf := buffer.New(remoteStore{fs}, seal.NewKeys(a.db, master))
	t.Cleanup(func() { buf.Close() })
	gateway := func() *fixture {
		jm := jobs.New(jobs.Options{DB: a.db, Worker: local(t), Buffer: buf, Runners: 1, Queue: c.Jobs.Queue, TenantQueue: c.Jobs.TenantQueue, TTL: c.Buffer.TTL.D(), CheckTimeout: c.Jobs.CheckTimeout.D(), MaxAttempts: c.Jobs.MaxAttempts})
		ctx, cancel := context.WithCancel(context.Background())
		if err := jm.Start(ctx); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cancel(); jm.Stop(5 * time.Second) })
		log := testLogger(nil)
		s := httptest.NewServer(New(c, Deps{Worker: local(t), Jobs: jm, Directory: DBDirectory{DB: a.db, Log: log}, Keys: a.db, Log: log}))
		t.Cleanup(s.Close)
		return &fixture{Server: s, db: a.db, jobs: jm, clock: a.clock, keys: a.keys}
	}
	ga, gb := gateway(), gateway()
	invoice := read(t, validCase)
	for i := range 4 {
		id := ga.submit(t, "acme", invoice, "")
		if j := gb.wait(t, "acme", id); j.Status != "done" || j.Report == nil {
			t.Fatalf("job %d on gateway B: %+v", i, j)
		}
		for _, g := range []*fixture{ga, gb} {
			resp, b := g.do(t, "GET", "acme", "/api/v1/jobs/"+id+"/report.html")
			if resp.StatusCode != 200 || !bytes.Contains(b, []byte("<html")) {
				t.Errorf("report.html: %s %.100s", resp.Status, b)
			}
			resp, b = g.do(t, "GET", "acme", "/api/v1/jobs/"+id+"/invoice.xml")
			if resp.StatusCode != 200 || !bytes.Equal(b, invoice) || resp.Header.Get("Content-Length") != strconv.Itoa(len(invoice)) {
				t.Errorf("invoice.xml: %s, %d bytes", resp.Status, len(b))
			}
		}
		raw, err := os.ReadFile(filepath.Join(dir, "acme", id, "invoice.xml"))
		if err != nil || !seal.IsSealed(raw) {
			t.Errorf("the input in the provider: sealed %v, %v", seal.IsSealed(raw), err)
		}
		// A deletion on B removes the files A wrote.
		if resp, b := gb.do(t, "DELETE", "acme", "/api/v1/jobs/"+id); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("DELETE on B: %s %s", resp.Status, b)
		}
		if _, err := os.Stat(filepath.Join(dir, "acme", id, "invoice.xml")); !os.IsNotExist(err) {
			t.Errorf("the input after DELETE: %v", err)
		}
	}
}

// An OIDC login that starts on one gateway and comes back from the
// provider to another (HA milestone H5): the flow's state, nonce and
// verifier are in the browser's cookie, not in a gateway's memory, so the
// second gateway finishes it and the session works on both.
func TestOIDCLoginAcrossGateways(t *testing.T) {
	a, _ := newOIDCServer(t, nil)
	c := testConfig(func(c *config.Config) { c.OIDC.AllowPrivate, c.OIDC.AllowInsecure = true, true })
	pn := panel.New(panel.Options{
		DB: a.db, Worker: local(t), Jobs: a.jobs, SyncTimeout: c.HTTP.SyncTimeout.D(),
		BufferTTL: c.Buffer.TTL.D(), BufferMaxTTL: c.Buffer.MaxTTL.D(), Password: cheap,
		OIDC: NewOIDC(c, a.db, nil), Origin: Origin(c),
	})
	d := Deps{Worker: local(t), Jobs: a.jobs, Directory: DBDirectory{DB: a.db}, Keys: a.db, Panel: pn,
		Admin: NewAdmin(c, pn, nil, a.jobs), Shared: NewShared(c, pn, testSharedDelay), Log: testLogger(&syncBuffer{})}
	bs := httptest.NewTLSServer(New(c, d))
	t.Cleanup(bs.Close)
	b := &panelFixture{Server: bs, db: a.db, jobs: a.jobs, keys: a.keys, users: a.users, clock: a.clock}

	onA := a.browser(t)
	onB := &browser{t: t, f: b, c: onA.c}
	// The callback goes to gateway B under the address of A, as behind
	// a balancer (the redirect URI is made from the address).
	var cb *url.URL
	// (oidcLogin's own request of the callback goes to a path of A that
	// does nothing.)
	onA.oidcLogin("acme", func(u *url.URL) { cb = u; u.Path = "/not-sent" })
	bURL, _ := url.Parse(b.URL)
	host := cb.Host
	cb.Host = bURL.Host
	cb.Path = "/acme/panel/oidc/callback"
	req, _ := http.NewRequest("GET", cb.String(), nil)
	req.Host = host
	resp, body := onB.do(req)
	wantStatus(t, "callback on gateway B", resp, body, http.StatusSeeOther)
	for name, br := range map[string]*browser{"A": onA, "B": onB} {
		resp, body = br.get("/acme/panel/")
		wantStatus(t, "panel on gateway "+name, resp, body, http.StatusOK)
		if !strings.Contains(body, "new.user@acme.test") {
			t.Errorf("gateway %s does not show the user", name)
		}
	}
}

// The login limit per user across two gateways on one database (H4,
// review AU1 and AU5): failed attempts on either count against the one
// limit, and successful logins forget the count, so a user who logs in
// often is not refused. On PostgreSQL the key with its NUL failed to
// count, and every attempt passed.
func TestLoginLimitAcrossGateways(t *testing.T) {
	a := newPanelServer(t, nil, true)
	c := testConfig(nil)
	gateway := func() *panelFixture {
		user, ip := auth.NewLimiter(5, time.Minute), auth.NewLimiter(1000, time.Millisecond)
		user.Shared, user.Name = a.db, "login.user"
		pn := panel.New(panel.Options{
			DB: a.db, Worker: local(t), Jobs: a.jobs, SyncTimeout: c.HTTP.SyncTimeout.D(),
			BufferTTL: c.Buffer.TTL.D(), BufferMaxTTL: c.Buffer.MaxTTL.D(), Password: cheap,
			OIDC: NewOIDC(c, a.db, nil), Origin: Origin(c), UserLimit: user, IPLimit: ip,
		})
		d := Deps{Worker: local(t), Jobs: a.jobs, Directory: DBDirectory{DB: a.db}, Keys: a.db, Panel: pn,
			Admin: NewAdmin(c, pn, nil, a.jobs), Shared: NewShared(c, pn, testSharedDelay), Log: testLogger(&syncBuffer{})}
		s := httptest.NewTLSServer(New(c, d))
		t.Cleanup(s.Close)
		return &panelFixture{Server: s, db: a.db, jobs: a.jobs, keys: a.keys, users: a.users, clock: a.clock}
	}
	// A browser of its own for each attempt, without a session.
	gws := []*panelFixture{gateway(), gateway()}
	for i := range 6 {
		br := gws[i%2].browser(t)
		br.get("/acme/panel/login")
		resp, body := br.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {testPassword}})
		wantStatus(t, "login "+strconv.Itoa(i), resp, body, http.StatusSeeOther)
	}
	for i := range 6 {
		br := gws[i%2].browser(t)
		br.get("/acme/panel/login")
		resp, body := br.post("/acme/panel/login", url.Values{"email": {"owner@acme.test"}, "password": {"wrong password!"}})
		want := http.StatusUnauthorized
		if i == 5 {
			want = http.StatusTooManyRequests
		}
		wantStatus(t, "failed login "+strconv.Itoa(i), resp, body, want)
	}
}
