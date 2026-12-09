package app

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

// An owner sees the open checks and sellers of each user on the users
// page, disables the member (told it still has work) and hands its open
// checks and sellers over to a new user, who gets one mail; handled
// checks stay; the history of each check shows the change; a hand-over
// to a disabled user or to the user itself is refused; a second one to
// nobody releases the work; members cannot hand over.
func TestPanelHandOver(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	member, _ := f.db.UserByEmail(ctx, acme.ID, "member@acme.test")
	a := f.checkHTML(t, "acme", bulkInvalid, false)
	b := f.checkHTML(t, "acme", bulkInvalid, false)
	c := f.checkHTML(t, "acme", bulkInvalid, false)
	// An expired check: handed over too, but left out of the mail.
	expired := httpx.NewID()
	if err := f.db.CreateJob(ctx, &store.Job{ID: expired, TenantID: acme.ID, Mode: store.ModeSync, State: store.StateDone,
		ExpiresAt: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{expired, a, b, c} {
		if _, err := f.db.AssignJob(ctx, acme.ID, id, "member@acme.test", "owner@acme.test"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.db.SetHandled(ctx, acme.ID, c, "member@acme.test", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.db.PutSellerContact(ctx, acme.ID, "c1", store.SellerContactRow{Name: "Zeta AG", Assignee: "member@acme.test"}, "owner@acme.test"); err != nil {
		t.Fatal(err)
	}
	mb := &mailbox{}
	srv := smtp.NewServer(mb)
	srv.Domain = "localhost"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	f.pn.SetNotify(notify.New(notify.Options{DB: f.db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port,
		Security: "plain", From: "invocheck@platform.test"}, PanelURL: "https://panel.test/{tenant}/panel"}))

	br := f.english(t)
	br.login("acme", "owner@acme.test")
	resp, body := br.post("/acme/panel/users", url.Values{"email": {"new@acme.test"}, "role": {"member"}, "password": {testPassword}})
	wantStatus(t, "add user", resp, body, http.StatusOK)
	_, body = br.get("/acme/panel/users")
	for _, want := range []string{`<th>Work</th>`, `href="/acme/panel/jobs?assignee=member%40acme.test&amp;handled=no">3 open checks</a>`,
		`href="/acme/panel/sellers">1 sellers</a>`, `action="/acme/panel/users/` + strconv.FormatInt(member.ID, 10) + `/handover"`,
		`<option value="new@acme.test">new@acme.test</option>`, `<option value="">nobody</option>`} {
		if !strings.Contains(body, want) {
			t.Fatalf("no %q on the users page:\n%s", want, body)
		}
	}
	if strings.Count(body, `/handover"`) != 1 {
		t.Errorf("hand-over forms for users without work:\n%s", body)
	}
	base := "/acme/panel/users/" + strconv.FormatInt(member.ID, 10)
	resp, body = br.post(base+"/disable", url.Values{})
	wantStatus(t, "disable", resp, body, http.StatusOK)
	if !strings.Contains(body, "member@acme.test is disabled but still has 3 open checks and 1 sellers") {
		t.Errorf("disable:\n%s", body)
	}
	// The disabled member is not offered as the new user, and refused.
	if strings.Contains(body, `<option value="member@acme.test">`) {
		t.Errorf("disabled user offered:\n%s", body)
	}
	resp, body = br.post(base+"/handover", url.Values{"to": {"member@acme.test"}})
	wantStatus(t, "to itself", resp, body, http.StatusBadRequest)
	resp, body = br.post(base+"/handover", url.Values{"to": {"owner@beta.test"}})
	wantStatus(t, "to another tenant's user", resp, body, http.StatusBadRequest)
	if !strings.Contains(body, "only be handed over to another enabled user") {
		t.Errorf("refused:\n%s", body)
	}

	resp, body = br.post(base+"/handover", url.Values{"to": {"new@acme.test"}})
	wantStatus(t, "hand over", resp, body, http.StatusOK)
	if !strings.Contains(body, "Handed over from member@acme.test: 3 open checks, 1 sellers, to new@acme.test.") {
		t.Errorf("hand over:\n%s", body)
	}
	for id, want := range map[string]string{expired: "new@acme.test", a: "new@acme.test", b: "new@acme.test", c: "member@acme.test"} {
		if j, _ := f.db.Job(ctx, acme.ID, id); j.Assignee == nil || j.Assignee.Email != want {
			t.Errorf("%s: %+v, want %s", id, j.Assignee, want)
		}
	}
	if sc, _ := f.db.SellerContact(ctx, acme.ID, "c1"); sc.Assignee != "new@acme.test" {
		t.Errorf("seller contact: %+v", sc)
	}
	ms := mb.all()
	if len(ms) != 1 || strings.Join(ms[0].to, ",") != "new@acme.test" {
		t.Fatalf("mails %v", ms)
	}
	if h, text, _ := readMail(t, ms[0].data); !strings.Contains(text, "Prüfung "+a) || !strings.Contains(text, "Prüfung "+b) || strings.Contains(text, c) ||
		strings.Contains(text, expired) {
		subject, _ := h.Subject()
		t.Errorf("mail %q:\n%s", subject, text)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobAssign, Limit: 10})
	if len(es) != 3 || es[0].Detail != "new@acme.test" || es[0].Actor != "owner@acme.test" {
		t.Errorf("audit assign %+v", es)
	}
	es, _ = f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditUserChange, Limit: 10})
	if len(es) == 0 || es[0].Detail != "handed over to new@acme.test: 3 checks, 1 sellers" {
		t.Errorf("audit user %+v", es)
	}

	// Released: the new user's work to nobody.
	newU, _ := f.db.UserByEmail(ctx, acme.ID, "new@acme.test")
	resp, body = br.post("/acme/panel/users/"+strconv.FormatInt(newU.ID, 10)+"/handover", url.Values{"to": {""}})
	wantStatus(t, "release", resp, body, http.StatusOK)
	if !strings.Contains(body, "new@acme.test&#39;s 3 open checks and 1 sellers are now assigned to nobody.") {
		t.Errorf("release:\n%s", body)
	}
	if j, _ := f.db.Job(ctx, acme.ID, a); j.Assignee != nil {
		t.Errorf("released %s: %+v", a, j.Assignee)
	}
	if len(mb.all()) != 1 {
		t.Errorf("mail for a release")
	}

	// Only owners hand over.
	mbr := f.english(t)
	mbr.login("acme", "new@acme.test")
	resp, _ = mbr.post(base+"/handover", url.Values{"to": {"new@acme.test"}})
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusNotFound {
		t.Errorf("member hand-over: %s", resp.Status)
	}

	// Someone who leaves: hand over and disable in one step; the owner
	// cannot disable itself that way.
	other, _ := f.db.UserByEmail(ctx, acme.ID, "new@acme.test")
	if _, err := f.db.AssignJob(ctx, acme.ID, a, "new@acme.test", "owner@acme.test"); err != nil {
		t.Fatal(err)
	}
	_, body = br.get("/acme/panel/users")
	if strings.Count(body, `name="disable"`) != 1 {
		t.Errorf("disable boxes:\n%s", body)
	}
	owner, _ := f.db.UserByEmail(ctx, acme.ID, "owner@acme.test")
	resp, body = br.post("/acme/panel/users/"+strconv.FormatInt(owner.ID, 10)+"/handover", url.Values{"to": {""}, "disable": {"1"}})
	wantStatus(t, "disable self", resp, body, http.StatusBadRequest)
	resp, body = br.post("/acme/panel/users/"+strconv.FormatInt(other.ID, 10)+"/handover", url.Values{"to": {"owner@acme.test"}, "disable": {"1"}})
	wantStatus(t, "hand over and disable", resp, body, http.StatusOK)
	if !strings.Contains(body, "Handed over from new@acme.test: 1 open checks, 0 sellers, to owner@acme.test. new@acme.test is disabled.") {
		t.Errorf("hand over and disable:\n%s", body)
	}
	if u, _ := f.db.User(ctx, acme.ID, other.ID); u.Enabled {
		t.Errorf("not disabled: %+v", u)
	}
	if j, _ := f.db.Job(ctx, acme.ID, a); j.Assignee == nil || j.Assignee.Email != "owner@acme.test" {
		t.Errorf("%s: %+v", a, j.Assignee)
	}
	es, _ = f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditUserChange, Limit: 10})
	if len(es) < 2 || es[0].Detail != "handed over to owner@acme.test: 1 checks, 0 sellers" || es[1].Detail != "disable" {
		t.Errorf("audit user %+v", es[:min(2, len(es))])
	}
}
