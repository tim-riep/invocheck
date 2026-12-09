package app

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

var mailSubmitLink = regexp.MustCompile(`https?://\S+/acme/submit/icu_\S+`)

// A report mail can carry a new submission link for the corrected
// invoice: an owner ticks it on the check's page (ticked for an invalid
// check), a member has no such box and gets no link, the API asks for it
// with submit_link; the link in the mail takes uploads, is named by the
// invoice's seller and audited, and a mail that is not sent leaves no
// link behind.
func TestReportMailSubmitLink(t *testing.T) {
	mb := &mailbox{}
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
	const invoice = "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml"
	id := f.checkFile(t, "acme", invoice)
	page := "/acme/panel/jobs/" + id

	// The member: no box, and no link even if asked.
	m := f.browser(t)
	m.lang = "en"
	m.login("acme", "member@acme.test")
	if _, body := m.get(page); strings.Contains(body, `name="submit_link"`) {
		t.Fatal("a member's page offers a submission link")
	}
	resp, body := m.post(page+"/mail", url.Values{"to": {"s@x.test"}, "lang": {"en"}, "submit_link": {"1"}})
	wantStatus(t, "member's mail", resp, body, 200)
	if ms := mb.all(); len(ms) != 1 || mailSubmitLink.Match(ms[0].data) {
		t.Fatalf("member's mail: %d", len(ms))
	}

	// The owner: ticked for this invalid check.
	o := f.browser(t)
	o.lang = "en"
	o.login("acme", "owner@acme.test")
	if _, body := o.get(page); !strings.Contains(body, `name="submit_link" value="1" checked`) {
		t.Fatalf("owner's page: %.6000s", body)
	}
	resp, body = o.post(page+"/mail", url.Values{"to": {"s@x.test"}, "lang": {"de"}, "submit_link": {"1"}})
	wantStatus(t, "owner's mail", resp, body, 200)
	ms := mb.all()
	if len(ms) != 2 {
		t.Fatalf("mails: %d", len(ms))
	}
	_, text, att := readMail(t, ms[1].data)
	link := mailSubmitLink.FindString(text)
	if link == "" || !strings.Contains(text, "Bitte prüfen und reichen Sie die korrigierte Rechnung hier ein") || len(att) != 1 {
		t.Fatalf("text:\n%s", text)
	}
	if resp, body := f.submit(t, link, read(t, validCase)); resp.StatusCode != 200 || !strings.Contains(body, "verdict valid") {
		t.Errorf("upload by the mail's link: %s %.1000s", resp.Status, body)
	}
	ls, _ := f.db.SubmitLinks(ctx, acme.ID)
	if len(ls) != 1 || ls[0].Uploads != 1 || ls[0].CreatedBy != "owner@acme.test" || ls[0].Name == "" || ls[0].Name == "s@x.test" {
		t.Fatalf("links: %+v", ls)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditReportMail, Limit: 5})
	if len(es) != 2 || es[0].Detail != "to=s@x.test link="+ls[0].ID {
		t.Errorf("mail audit: %+v", es)
	}
	es, _ = f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSubmitLinkCreate, Limit: 5})
	if len(es) != 1 || es[0].Target != ls[0].Name {
		t.Errorf("link audit: %+v", es)
	}

	// The API.
	post := func(body string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("POST", f.URL+"/acme/api/v1/jobs/"+id+"/mail", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
		resp, err := f.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if status, body := post(`{"to":"s@x.test","submit_link":true}`); status != 201 {
		t.Fatalf("API mail: %d %s", status, body)
	}
	ms = mb.all()
	if _, text, _ := readMail(t, ms[len(ms)-1].data); !mailSubmitLink.MatchString(text) {
		t.Errorf("API mail without a link:\n%s", text)
	}
	// Both links may be of the same second, in any order.
	if ls, _ := f.db.SubmitLinks(ctx, acme.ID); len(ls) != 2 || !strings.HasPrefix(ls[0].CreatedBy+ls[1].CreatedBy, "api key ") &&
		!strings.HasPrefix(ls[1].CreatedBy+ls[0].CreatedBy, "api key ") {
		t.Errorf("links after the API: %d", len(ls))
	}

	// A job not done yet: 409 not_done, and no link (review BZ2).
	queued := "queuedjobqueuedjobqueuedjo"
	if err := f.db.CreateJob(ctx, &store.Job{ID: queued, TenantID: acme.ID, Mode: store.ModePoll, State: store.StateQueued,
		HTML: true, ExpiresAt: f.db.CurrentTime().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", f.URL+"/acme/api/v1/jobs/"+queued+"/mail", strings.NewReader(`{"to":"s@x.test","submit_link":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
	qresp, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	qbody, _ := io.ReadAll(qresp.Body)
	qresp.Body.Close()
	if qresp.StatusCode != http.StatusConflict || !strings.Contains(string(qbody), "not_done") || qresp.Header.Get("Retry-After") == "" {
		t.Errorf("queued job: %s %s", qresp.Status, qbody)
	}
	if ls, _ := f.db.SubmitLinks(ctx, acme.ID); len(ls) != 2 {
		t.Errorf("links after a queued job: %d", len(ls))
	}

	// The SMTP server is gone: no link is left, by the API or the panel.
	srv.Close()
	if status, body := post(`{"to":"s@x.test","submit_link":true}`); status != http.StatusBadGateway {
		t.Errorf("SMTP down: %d %s", status, body)
	}
	resp, body = o.post(page+"/mail", url.Values{"to": {"s@x.test"}, "lang": {"en"}, "submit_link": {"1"}})
	wantStatus(t, "panel, SMTP down", resp, body, http.StatusBadGateway)
	if ls, _ := f.db.SubmitLinks(ctx, acme.ID); len(ls) != 2 {
		t.Errorf("links after failed mails: %d", len(ls))
	}
}
