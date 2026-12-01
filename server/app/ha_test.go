package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tim-riep/invocheck/server/panel"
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
