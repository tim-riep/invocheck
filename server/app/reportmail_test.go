package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	gomail "github.com/emersion/go-message/mail"
	"github.com/emersion/go-smtp"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

// mailbox is an SMTP server without AUTH that keeps each mail.
type mailbox struct {
	mu    sync.Mutex
	mails []sentMail
}

type sentMail struct {
	to   []string
	data []byte
}

func (m *mailbox) NewSession(*smtp.Conn) (smtp.Session, error) { return &mailboxSession{m: m}, nil }

func (m *mailbox) all() []sentMail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]sentMail(nil), m.mails...)
}

type mailboxSession struct {
	m  *mailbox
	to []string
}

func (s *mailboxSession) Mail(string, *smtp.MailOptions) error { return nil }
func (s *mailboxSession) Rcpt(to string, _ *smtp.RcptOptions) error {
	s.to = append(s.to, to)
	return nil
}
func (s *mailboxSession) Data(r io.Reader) error {
	b, _ := io.ReadAll(r)
	s.m.mu.Lock()
	s.m.mails = append(s.m.mails, sentMail{to: s.to, data: b})
	s.m.mu.Unlock()
	s.to = nil
	return nil
}
func (s *mailboxSession) Reset()        {}
func (s *mailboxSession) Logout() error { return nil }

// readMail returns the header, the text and the attachments (name to
// content) of a mail.
func readMail(t *testing.T, data []byte) (*gomail.Header, string, map[string]string) {
	t.Helper()
	r, err := gomail.CreateReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	var text string
	att := map[string]string{}
	for {
		p, err := r.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(p.Body)
		switch h := p.Header.(type) {
		case *gomail.InlineHeader:
			text += strings.ReplaceAll(string(b), "\r\n", "\n")
		case *gomail.AttachmentHeader:
			name, _ := h.Filename()
			att[name] = string(b)
		}
	}
	return &r.Header, text, att
}

// checkFile checks an invoice of the tenant synchronously with the HTML
// report and returns the job's id.
func (f *panelFixture) checkFile(t *testing.T, slug, path string) string {
	t.Helper()
	req, _ := http.NewRequest("POST", f.URL+"/"+slug+"/api/v1/check?html=1&lang=en", bytes.NewReader(read(t, path)))
	req.Header.Set("Content-Type", "application/xml")
	req.Header.Set("Authorization", "Bearer "+f.keys[slug])
	resp, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r struct{ ID string }
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || resp.StatusCode != 200 || r.ID == "" {
		t.Fatalf("check: %s %v", resp.Status, err)
	}
	return r.ID
}

// From a check's page a user mails the result with the HTML report to
// the supplier: the seller's address from the invoice is proposed, the
// mail names the errors and carries the user's words and the report,
// answers go to the user; mails are listed on the page, audited, bounded
// per check, and a failure is shown and kept.
func TestReportMail(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	const invoice = "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml"
	id := f.checkFile(t, "acme", invoice)
	page := "/acme/panel/jobs/" + id
	b := f.browser(t)
	b.lang = "en"
	b.login("acme", "member@acme.test")

	// Without notifications on the server: no form, no mails.
	_, body := b.get(page)
	if strings.Contains(body, "/mail\"") {
		t.Fatal("a mail form without an SMTP server")
	}
	resp, body := b.post(page+"/mail", url.Values{"to": {"s@x.test"}, "lang": {"en"}})
	wantStatus(t, "mail without SMTP", resp, body, 404)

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
		Security: "plain", From: "invocheck@platform.test"}}))

	_, body = b.get(page)
	if !strings.Contains(body, `action="/acme/panel/jobs/`+id+`/mail"`) || !strings.Contains(body, `value="buero@hollmann-ilic.example"`) {
		t.Fatalf("no form with the seller's address:\n%s", body)
	}
	for _, bad := range []url.Values{
		{"to": {""}, "lang": {"en"}},
		{"to": {"not an address"}, "lang": {"en"}},
		{"to": {"a@x.test, b@x.test"}, "lang": {"en"}},
		{"to": {"Eve <e@x.test>"}, "lang": {"en"}},
		{"to": {"s@x.test"}, "lang": {"fr"}},
		{"to": {"s@x.test"}, "lang": {"en"}, "note": {strings.Repeat("x", 2001)}},
	} {
		resp, body = b.post(page+"/mail", bad)
		wantStatus(t, "bad form "+bad.Encode()[:min(40, len(bad.Encode()))], resp, body, 400)
	}
	if n := len(mb.all()); n != 0 {
		t.Fatalf("%d mails of bad forms", n)
	}

	resp, body = b.post(page+"/mail", url.Values{"to": {"Buero@Hollmann-Ilic.example"}, "lang": {"en"},
		"note": {"Please correct\r\nthe attachment.\x07"}})
	wantStatus(t, "mail", resp, body, 200)
	if !strings.Contains(body, "The report was mailed to buero@hollmann-ilic.example.") {
		t.Errorf("no flash:\n%.2000s", body)
	}
	ms := mb.all()
	if len(ms) != 1 || strings.Join(ms[0].to, ",") != "buero@hollmann-ilic.example" {
		t.Fatalf("mails %v", ms)
	}
	h, text, att := readMail(t, ms[0].data)
	if from, _ := h.AddressList("From"); len(from) != 1 || from[0].Address != "invocheck@platform.test" || !strings.HasSuffix(from[0].Name, " via invocheck") {
		t.Errorf("from %v", from)
	}
	if rt, _ := h.AddressList("Reply-To"); len(rt) != 1 || rt[0].Address != "member@acme.test" {
		t.Errorf("reply-to %v", rt)
	}
	j, _ := f.db.Job(ctx, acme.ID, id)
	subject, _ := h.Subject()
	if !strings.HasPrefix(subject, "Invoice "+j.Summary.Invoice.Number+": invalid (checked by ") {
		t.Errorf("subject %q", subject)
	}
	for _, want := range []string{"has checked your invoice " + j.Summary.Invoice.Number, "Result: invalid (", "Errors:\n- ",
		"Message from member@acme.test:\nPlease correct\nthe attachment.\n", "Answer this mail to reach "} {
		if !strings.Contains(text, want) {
			t.Errorf("text without %q:\n%s", want, text)
		}
	}
	if len(att) != 1 {
		t.Fatalf("attachments %v", len(att))
	}
	for name, html := range att {
		if !strings.HasPrefix(name, "report-") || !strings.HasSuffix(name, ".html") || !strings.Contains(html, "<html") {
			t.Errorf("attachment %q %.100s", name, html)
		}
	}
	_, body = b.get(page)
	if !strings.Contains(body, "<td>buero@hollmann-ilic.example</td>") || !strings.Contains(body, "<td>member@acme.test</td>") {
		t.Errorf("mail not listed")
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditReportMail, Limit: 5})
	if len(es) != 1 || es[0].Target != id || es[0].Detail != "to=buero@hollmann-ilic.example" || es[0].Actor != "member@acme.test" {
		t.Errorf("audit %+v", es)
	}

	// Another tenant cannot mail the job.
	other := f.browser(t)
	other.login("beta", "owner@beta.test")
	resp, body = other.post("/beta/panel/jobs/"+id+"/mail", url.Values{"to": {"s@x.test"}, "lang": {"en"}})
	wantStatus(t, "other tenant", resp, body, 404)

	// A failure is shown and kept on the page.
	srv.Close()
	resp, body = b.post(page+"/mail", url.Values{"to": {"s@x.test"}, "lang": {"de"}})
	wantStatus(t, "SMTP down", resp, body, 502)
	if !strings.Contains(body, "could not be sent") {
		t.Errorf("no error:\n%.1500s", body)
	}
	rs, _ := f.db.ReportMails(ctx, acme.ID, id)
	if len(rs) != 2 {
		t.Fatalf("mails %+v", rs)
	}
	for _, m := range rs {
		if failed := m.To == "s@x.test"; failed != (m.Error != "") {
			t.Errorf("mail %+v", m)
		}
	}
	if es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditReportMail, Limit: 5}); len(es) != 2 || es[0].Detail != "to=s@x.test failed" {
		t.Errorf("audit %+v", es)
	}
	// A check mails store.MaxReportMailsPerJob reports, failed ones too.
	for i := 2; i < store.MaxReportMailsPerJob; i++ {
		resp, body = b.post(page+"/mail", url.Values{"to": {"s@x.test"}, "lang": {"de"}})
		wantStatus(t, "SMTP down again", resp, body, 502)
	}
	resp, body = b.post(page+"/mail", url.Values{"to": {"s@x.test"}, "lang": {"de"}})
	wantStatus(t, "over the bound", resp, body, 429)
}

// The mail's text in German, for a valid invoice without errors.
func TestReportMailGerman(t *testing.T) {
	f := newPanelServer(t, nil, true)
	id := f.syncJob(t, "acme")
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
		Security: "plain", From: "invocheck@platform.test"}}))
	b := f.browser(t)
	b.login("acme", "owner@acme.test")
	_, body := b.get("/acme/panel/jobs/" + id)
	if !strings.Contains(body, `name="to" value="tim@example.de"`) {
		t.Errorf("the seller's address not proposed:\n%s", body)
	}
	resp, body := b.post("/acme/panel/jobs/"+id+"/mail", url.Values{"to": {"s@x.test"}, "lang": {"de"}})
	wantStatus(t, "mail", resp, body, 200)
	ms := mb.all()
	if len(ms) != 1 {
		t.Fatalf("%d mails", len(ms))
	}
	h, text, _ := readMail(t, ms[0].data)
	subject, _ := h.Subject()
	if !strings.HasPrefix(subject, "Rechnung RE-2026-0001: ") || !strings.Contains(text, "Ergebnis: ") || strings.Contains(text, "Fehler:") {
		t.Errorf("subject %q text\n%s", subject, text)
	}
}

// The API mails a job's report the same way: 201 with the mail, the
// mails listed, Reply-To as asked, the request checked, a job without an
// HTML report refused, an SMTP failure answered 502 with the mail.
func TestReportMailAPI(t *testing.T) {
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
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	id := f.syncJob(t, "acme")
	post := func(slug, job, body string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("POST", f.URL+"/"+slug+"/api/v1/jobs/"+job+"/mail", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+f.keys[slug])
		resp, err := f.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	for _, bad := range []string{``, `[]`, `{"to":"s@x.test s@y.test"}`, `{"to":"x"}`, `{"to":"s@x.test","language":"fr"}`, `{"to":"s@x.test","reply_to":"no"}`,
		`{"to":"s@x.test","extra":1}`, `{"to":"s@x.test","message":"` + strings.Repeat("x", 2001) + `"}`} {
		if status, body := post("acme", id, bad); status != 400 {
			t.Errorf("%.40s: %d %s", bad, status, body)
		}
	}
	if status, _ := post("acme", "aaaaaaaaaaaaaaaaaaaaaaaaaa", `{"to":"s@x.test"}`); status != 404 {
		t.Errorf("unknown job: %d", status)
	}
	if status, _ := post("beta", id, `{"to":"s@x.test"}`); status != 404 {
		t.Errorf("acme's job with beta's key: %d", status)
	}
	status, body := post("acme", id, `{"to":"S@X.test","language":"en","message":"Please fix.","reply_to":"ap@acme.test"}`)
	var m api.ReportMailResponse
	json.Unmarshal([]byte(body), &m)
	if status != 201 || m.ID == "" || m.To != "s@x.test" || !strings.HasPrefix(m.SentBy, "api key ") || m.Error != "" {
		t.Fatalf("mail: %d %s", status, body)
	}
	ms := mb.all()
	if len(ms) != 1 || strings.Join(ms[0].to, ",") != "s@x.test" {
		t.Fatalf("mails %v", ms)
	}
	h, text, att := readMail(t, ms[0].data)
	if rt, _ := h.AddressList("Reply-To"); len(rt) != 1 || rt[0].Address != "ap@acme.test" {
		t.Errorf("reply-to %v", rt)
	}
	if !strings.Contains(text, "Message from ap@acme.test:\nPlease fix.\n") || !strings.Contains(text, "Result: valid\n") || len(att) != 1 {
		t.Errorf("text\n%s", text)
	}
	var list struct {
		Mails []struct{ ID, To string }
	}
	if resp := f.apiDo(t, "GET", "acme", "/jobs/"+id+"/mails", &list); resp.StatusCode != 200 || len(list.Mails) != 1 || list.Mails[0].ID != m.ID {
		t.Errorf("list: %s %+v", resp.Status, list)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditReportMail, Limit: 5})
	if len(es) != 1 || es[0].Detail != "to=s@x.test" || !strings.HasPrefix(es[0].Actor, "api key ") {
		t.Errorf("audit %+v", es)
	}

	// A job without an HTML report.
	req, _ := http.NewRequest("POST", f.URL+"/acme/api/v1/check?html=0", bytes.NewReader(read(t, validCase)))
	req.Header.Set("Content-Type", "application/xml")
	req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
	resp, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var j struct{ ID string }
	json.NewDecoder(resp.Body).Decode(&j)
	resp.Body.Close()
	if status, body := post("acme", j.ID, `{"to":"s@x.test"}`); status != 409 || !strings.Contains(body, "no_html") {
		t.Errorf("no HTML: %d %s", status, body)
	}

	srv.Close()
	status, body = post("acme", id, `{"to":"s@x.test"}`)
	json.Unmarshal([]byte(body), &m)
	if status != 502 || m.Error == "" {
		t.Errorf("SMTP down: %d %s", status, body)
	}
}
