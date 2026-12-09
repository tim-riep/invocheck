package app

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

// flakyMailbox is a mailbox that refuses mails while down is set.
type flakyMailbox struct {
	mailbox
	down atomic.Bool
	// stop, if set, is called by a session that is refused.
	stop atomic.Pointer[func()]
}

func (m *flakyMailbox) NewSession(c *smtp.Conn) (smtp.Session, error) {
	if m.down.Load() {
		if f := m.stop.Load(); f != nil {
			(*f)()
		}
		return nil, errors.New("the server is down")
	}
	return m.mailbox.NewSession(c)
}

// A submission link with a forward address mails each valid invoice
// uploaded through it to that address, as submitted: not an invalid one,
// not the same file again; the uploader is told which, and the check's
// page shows the forward. A forward that fails is tried again by the
// sweep. The address is set in the panel and by the API (and cleared),
// audited, and refused where it is not an address.
func TestSubmitForward(t *testing.T) {
	mb := &flakyMailbox{}
	srv := smtp.NewServer(mb)
	srv.Domain = "localhost"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	var nt *notify.Notifier
	f := newPanelServerDeps(t, nil, true, nil, func(d *Deps) {
		db := d.Shares.(*store.DB)
		nt = notify.New(notify.Options{DB: db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port,
			Security: "plain", From: "invocheck@platform.test"}})
		d.Notify, d.ReportMails = nt, db
	})
	f.pn.SetNotify(nt)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")

	b := f.english(t)
	b.login("acme", "owner@acme.test")
	resp, body := b.get("/acme/panel/links")
	wantStatus(t, "links page", resp, body, 200)
	if !strings.Contains(body, `name="forward_to"`) {
		t.Fatalf("links page without the forward: %.3000s", body)
	}
	resp, body = b.post("/acme/panel/links", url.Values{"name": {"Bolt GmbH"}, "forward_to": {"not an address"}})
	wantStatus(t, "bad forward", resp, body, http.StatusBadRequest)
	resp, body = b.post("/acme/panel/links", url.Values{"name": {"Bolt GmbH"}, "forward_to": {" AP@Acme.test "}})
	wantStatus(t, "create", resp, body, 200)
	m := secretBox.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("created: %.4000s", body)
	}
	link := m[1]
	ls, _ := f.db.SubmitLinks(ctx, acme.ID)
	if len(ls) != 1 || ls[0].ForwardTo != "ap@acme.test" {
		t.Fatalf("links: %+v", ls)
	}
	if _, body := f.open(t, link); !strings.Contains(body, "Gültige Rechnungen werden an") {
		t.Errorf("page without the forward's note: %.3000s", body)
	}

	// A valid invoice goes to the address, as submitted.
	valid := read(t, validCase)
	resp, body = f.submit(t, link, valid)
	if resp.StatusCode != 200 || !strings.Contains(body, "The invoice is valid and was passed on to") {
		t.Fatalf("valid: %s %.3000s", resp.Status, body)
	}
	ms := mb.all()
	if len(ms) != 1 || len(ms[0].to) != 1 || ms[0].to[0] != "ap@acme.test" {
		t.Fatalf("mails: %+v", ms)
	}
	h, text, att := readMail(t, ms[0].data)
	// In the tenant's language.
	if subj, _ := h.Subject(); subj != "Rechnung RE-2026-0001 von Seller GmbH" {
		t.Errorf("subject %q", subj)
	}
	if !strings.Contains(text, "Bolt GmbH hat diese Rechnung am") || !strings.Contains(text, "Zahlbetrag: 113.05 EUR") || len(att) != 1 {
		t.Errorf("text:\n%s\nattachments %d", text, len(att))
	}
	for _, a := range att {
		if a != string(valid) {
			t.Error("the attachment is not the invoice as submitted")
		}
	}
	js, _ := f.db.Jobs(ctx, acme.ID, store.JobFilter{Origin: store.OriginLink, Limit: 10})
	if len(js) != 1 {
		t.Fatalf("jobs: %d", len(js))
	}
	first := js[0].ID
	if _, body := b.get("/acme/panel/jobs/" + first); !strings.Contains(body, "sent to ap@acme.test") {
		t.Errorf("job page: %.5000s", body)
	}

	var jr api.JobResponse
	if resp := f.apiJSON(t, "GET", "acme", "/jobs/"+first, "", &jr); resp.StatusCode != 200 || jr.Forward == nil ||
		jr.Forward.State != store.SubmitForwardSent || jr.Forward.To != "ap@acme.test" || jr.Forward.SentAt == nil || jr.Forward.Link != ls[0].ID {
		t.Errorf("API job: %s %+v", resp.Status, jr.Forward)
	}
	// The same file again: not sent twice. An invalid one: not sent.
	resp, body = f.submit(t, link, valid)
	if resp.StatusCode != 200 || !strings.Contains(body, "it was passed on before") {
		t.Errorf("again: %s %.3000s", resp.Status, body)
	}
	resp, body = f.submit(t, link, read(t, invalidCase))
	if resp.StatusCode != 200 || !strings.Contains(body, "The invoice was not passed on") {
		t.Errorf("invalid: %s %.3000s", resp.Status, body)
	}
	if n := len(mb.all()); n != 1 {
		t.Errorf("mails after a repeat and an invalid invoice: %d", n)
	}

	// The SMTP server fails: the forward waits, the sweep sends it.
	mb.down.Store(true)
	other := append(bytes.Clone(valid), "\n<!-- corrected -->\n"...)
	resp, body = f.submit(t, link, other)
	if resp.StatusCode != 200 || !strings.Contains(body, "will be passed on to") {
		t.Fatalf("SMTP down: %s %.3000s", resp.Status, body)
	}
	// Its check is the one with a pending forward (several checks may
	// share the second).
	js, _ = f.db.Jobs(ctx, acme.ID, store.JobFilter{Origin: store.OriginLink, Limit: 10})
	var fw *store.SubmitForward
	states := map[string]int{}
	for _, j := range js {
		if g, err := f.db.SubmitForwardOf(ctx, acme.ID, j.ID); err == nil {
			states[g.State]++
			if g.State == store.SubmitForwardPending {
				fw = g
			}
		}
	}
	if len(js) != 4 || len(states) != 3 || fw == nil || fw.Attempts != 1 || fw.Error == "" {
		t.Fatalf("forwards after a failure: %d checks, %v, %+v", len(js), states, fw)
	}
	f.pn.Forwards(ctx) // not due yet
	if fw, _ := f.db.SubmitForwardOf(ctx, acme.ID, fw.JobID); fw.Attempts != 1 {
		t.Fatalf("tried before due: %+v", fw)
	}
	mb.down.Store(false)
	f.db.Now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	f.pn.Forwards(ctx)
	f.db.Now = time.Now
	if fw, _ := f.db.SubmitForwardOf(ctx, acme.ID, fw.JobID); fw.State != store.SubmitForwardSent || fw.Attempts != 2 {
		t.Fatalf("after the sweep: %+v", fw)
	}
	if ms := mb.all(); len(ms) != 2 {
		t.Fatalf("mails after the sweep: %d", len(ms))
	} else if _, _, att := readMail(t, ms[1].data); len(att) != 1 {
		t.Errorf("attachments: %d", len(att))
	}

	// A forward whose check left the buffer fails for good.
	mb.down.Store(true)
	resp, body = f.submit(t, link, append(bytes.Clone(valid), "\n<!-- again -->\n"...))
	if resp.StatusCode != 200 || !strings.Contains(body, "will be passed on to") {
		t.Fatalf("SMTP down again: %s", resp.Status)
	}
	mb.down.Store(false)
	f.db.Now = func() time.Time { return time.Now().Add(30 * 24 * time.Hour) }
	f.pn.Forwards(ctx)
	f.db.Now = time.Now
	failed, _ := f.db.FailedSubmitForwards(ctx, acme.ID, time.Now(), 10)
	if len(failed) != 1 || failed[0].Error != "the check is no longer in the buffer" {
		t.Fatalf("failed forwards: %+v", failed)
	}
	if n := len(mb.all()); n != 2 {
		t.Errorf("mails after an expired forward: %d", n)
	}

	// The panel changes and clears the address.
	resp, body = b.post("/acme/panel/links/"+ls[0].ID+"/forward", url.Values{"forward_to": {"x@"}})
	wantStatus(t, "bad address", resp, body, http.StatusBadRequest)
	resp, body = b.post("/acme/panel/links/"+ls[0].ID+"/forward", url.Values{"forward_to": {""}})
	wantStatus(t, "clear", resp, body, http.StatusSeeOther)
	if l, _ := f.db.SubmitLink(ctx, acme.ID, ls[0].ID); l.ForwardTo != "" {
		t.Fatalf("cleared: %+v", l)
	}
	if _, body := f.open(t, link); strings.Contains(body, "weitergegeben") {
		t.Error("the page still names a forward")
	}

	// The API.
	var l api.SubmitLinkResponse
	if resp := f.apiJSON(t, "POST", "acme", "/submit-links", `{"name":"Nut AG","forward_to":"x"}`, nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("API bad address: %s", resp.Status)
	}
	if resp := f.apiJSON(t, "POST", "acme", "/submit-links", `{"name":"Nut AG","forward_to":"ap@acme.test"}`, &l); resp.StatusCode != http.StatusCreated || l.ForwardTo != "ap@acme.test" {
		t.Fatalf("API create: %s %+v", resp.Status, l)
	}
	var p api.SubmitLinkResponse
	if resp := f.apiJSON(t, "PATCH", "acme", "/submit-links/"+l.ID, `{"forward_to":"books@acme.test"}`, &p); resp.StatusCode != 200 || p.ForwardTo != "books@acme.test" || p.URL != "" {
		t.Fatalf("API patch: %s %+v", resp.Status, p)
	}
	for _, bad := range []string{`{}`, `{"forward_to":"no"}`, `{"forward_to":"a@b.test","name":"x"}`} {
		if resp := f.apiJSON(t, "PATCH", "acme", "/submit-links/"+l.ID, bad, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("API patch %s: %s", bad, resp.Status)
		}
	}
	if resp := f.apiJSON(t, "PATCH", "beta", "/submit-links/"+l.ID, `{"forward_to":""}`, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("another tenant's patch: %s", resp.Status)
	}
	var c api.SubmitLinkResponse
	if resp := f.apiJSON(t, "PATCH", "acme", "/submit-links/"+l.ID, `{"forward_to":""}`, &c); resp.StatusCode != 200 || c.ForwardTo != "" || c.ID != l.ID {
		t.Errorf("API clear: %s %+v", resp.Status, c)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSubmitLinkForward, Limit: 10})
	if len(es) != 3 || es[0].Target != "Nut AG" || es[0].Detail != "link="+l.ID+" forward_to=-" ||
		es[1].Detail != "link="+l.ID+" forward_to=books@acme.test" || es[2].Target != "Bolt GmbH" {
		t.Errorf("audit: %+v", es)
	}
	es, _ = f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSubmitLinkCreate, Limit: 10})
	if len(es) != 2 || !strings.HasSuffix(es[0].Detail, " forward_to=ap@acme.test") || !strings.HasSuffix(es[1].Detail, " forward_to=ap@acme.test") {
		t.Errorf("create audit: %+v", es)
	}
}

// Without the platform's SMTP server a link has no forward: the form
// has no field and the API refuses an address.
func TestSubmitForwardOff(t *testing.T) {
	f := newPanelServer(t, nil, true)
	b := f.english(t)
	b.login("acme", "owner@acme.test")
	if _, body := b.get("/acme/panel/links"); strings.Contains(body, `name="forward_to"`) {
		t.Error("a forward field without SMTP")
	}
	resp, body := b.post("/acme/panel/links", url.Values{"name": {"Bolt"}, "forward_to": {"ap@acme.test"}})
	wantStatus(t, "panel forward without SMTP", resp, body, http.StatusBadRequest)
	if resp := f.apiJSON(t, "POST", "acme", "/submit-links", `{"name":"Bolt","forward_to":"ap@acme.test"}`, nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("API forward without SMTP: %s", resp.Status)
	}
}

// The sweep sends no forward of a disabled tenant: it fails for good
// without a mail (review CA2).
func TestSubmitForwardDisabledTenant(t *testing.T) {
	mb := &flakyMailbox{}
	srv := smtp.NewServer(mb)
	srv.Domain = "localhost"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	var nt *notify.Notifier
	f := newPanelServerDeps(t, nil, true, nil, func(d *Deps) {
		db := d.Shares.(*store.DB)
		nt = notify.New(notify.Options{DB: db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port,
			Security: "plain", From: "invocheck@platform.test"}})
		d.Notify, d.ReportMails = nt, db
	})
	f.pn.SetNotify(nt)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	var l api.SubmitLinkResponse
	if resp := f.apiJSON(t, "POST", "acme", "/submit-links", `{"name":"Bolt GmbH","forward_to":"ap@acme.test"}`, &l); resp.StatusCode != http.StatusCreated {
		t.Fatalf("API create: %s", resp.Status)
	}
	link := l.URL
	mb.down.Store(true)
	resp, body := f.submit(t, link, read(t, validCase))
	if resp.StatusCode != 200 || !strings.Contains(body, "will be passed on to") {
		t.Fatalf("SMTP down: %s %.3000s", resp.Status, body)
	}
	mb.down.Store(false)
	if err := f.db.SetTenantEnabled(ctx, acme.ID, false); err != nil {
		t.Fatal(err)
	}
	f.db.Now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	f.pn.Forwards(ctx)
	f.db.Now = time.Now
	if n := len(mb.all()); n != 0 {
		t.Errorf("mails of a disabled tenant: %d", n)
	}
	failed, _ := f.db.FailedSubmitForwards(ctx, acme.ID, time.Now().Add(-time.Hour), 10)
	if len(failed) != 1 || failed[0].Error != "the tenant is disabled" {
		t.Fatalf("failed forwards: %+v", failed)
	}
}

// Clearing a link's forward address skips its pending forwards: the
// sweep sends nothing to the old address (review CA3).
func TestSubmitForwardCleared(t *testing.T) {
	mb := &flakyMailbox{}
	srv := smtp.NewServer(mb)
	srv.Domain = "localhost"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	var nt *notify.Notifier
	f := newPanelServerDeps(t, nil, true, nil, func(d *Deps) {
		db := d.Shares.(*store.DB)
		nt = notify.New(notify.Options{DB: db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port,
			Security: "plain", From: "invocheck@platform.test"}})
		d.Notify, d.ReportMails = nt, db
	})
	f.pn.SetNotify(nt)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	var l api.SubmitLinkResponse
	if resp := f.apiJSON(t, "POST", "acme", "/submit-links", `{"name":"Bolt GmbH","forward_to":"wrong@acme.test"}`, &l); resp.StatusCode != http.StatusCreated {
		t.Fatalf("API create: %s", resp.Status)
	}
	link := l.URL
	mb.down.Store(true)
	if resp, body := f.submit(t, link, read(t, validCase)); resp.StatusCode != 200 || !strings.Contains(body, "will be passed on to") {
		t.Fatalf("SMTP down: %s %.3000s", resp.Status, body)
	}
	mb.down.Store(false)
	if resp := f.apiJSON(t, "PATCH", "acme", "/submit-links/"+l.ID, `{"forward_to":""}`, nil); resp.StatusCode != 200 {
		t.Fatalf("API clear: %s", resp.Status)
	}
	f.db.Now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	f.pn.Forwards(ctx)
	f.db.Now = time.Now
	if n := len(mb.all()); n != 0 {
		t.Errorf("mails after the forward was cleared: %d", n)
	}
	js, _ := f.db.Jobs(ctx, acme.ID, store.JobFilter{Origin: store.OriginLink, Limit: 10})
	if len(js) != 1 {
		t.Fatalf("jobs: %d", len(js))
	}
	if fw, _ := f.db.SubmitForwardOf(ctx, acme.ID, js[0].ID); fw == nil || fw.State != store.SubmitForwardSkipped || fw.Error != store.ForwardTurnedOff {
		t.Fatalf("forward: %+v", fw)
	}
}
