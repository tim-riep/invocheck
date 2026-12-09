package mail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

// worker answers every check valid and records the modes it was asked
// in.
type worker struct {
	mu    sync.Mutex
	modes []string
	// invalidPDF answers PDFs invalid.
	invalidPDF bool
	// keyed gives a valid report a BillingDocument whose counting key
	// is the input's hash, so the same file is the same invoice.
	keyed bool
	// oneKey gives every keyed report the same counting key: the same
	// seller and number, whatever the content.
	oneKey bool
}

func (w *worker) Check(_ context.Context, req checker.Request) (*invocheck.Report, error) {
	w.mu.Lock()
	w.modes = append(w.modes, req.Mode)
	invalid := w.invalidPDF && bytes.HasPrefix(req.Data, []byte("%PDF"))
	keyed, oneKey := w.keyed, w.oneKey
	w.mu.Unlock()
	if invalid {
		return &invocheck.Report{Verdict: invocheck.VerdictInvalid, Duration: time.Millisecond,
			HTML: []byte("<html><body>bad report</body></html>")}, nil
	}
	rep := &invocheck.Report{Verdict: invocheck.VerdictValid, Valid: true, Duration: time.Millisecond,
		HTML: []byte("<html><body>report</body></html>")}
	if keyed {
		number := fmt.Sprintf("%x", sha256.Sum256(req.Data))
		if oneKey {
			number = "R-1"
		}
		rep.Format = invocheck.UBLInvoice
		rep.BillingDocument = fmt.Appendf(nil, `<BillingDocument><DocumentNumber>%s</DocumentNumber><Seller><VATIdentifier>DE123</VATIdentifier></Seller></BillingDocument>`,
			number)
	}
	return rep, nil
}

// fakeIMAP is an in-memory IMAP server on a local port, without TLS.
func fakeIMAP(t *testing.T, user, pass string) (*imapmemserver.User, int) {
	t.Helper()
	mem := imapmemserver.New()
	u := imapmemserver.NewUser(user, pass)
	if err := u.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	mem.AddUser(u)
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIMAP4rev2: {}},
		InsecureAuth: true,
		Logger:       log.New(io.Discard, "", 0),
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return u, ln.Addr().(*net.TCPAddr).Port
}

// sent is a mail the fake SMTP server received.
type sent struct {
	from string
	to   []string
	data []byte
}

type smtpBackend struct {
	user, pass string
	// noAuth: the server offers no AUTH and takes every mail.
	noAuth bool
	mu     sync.Mutex
	mails  []sent
}

func (b *smtpBackend) NewSession(*smtp.Conn) (smtp.Session, error) {
	if b.noAuth {
		return relaySession{&smtpSession{b: b, authed: true}}, nil
	}
	return &smtpSession{b: b}, nil
}

// relaySession is a session without AUTH.
type relaySession struct{ s *smtpSession }

func (r relaySession) Mail(from string, o *smtp.MailOptions) error { return r.s.Mail(from, o) }
func (r relaySession) Rcpt(to string, o *smtp.RcptOptions) error   { return r.s.Rcpt(to, o) }
func (r relaySession) Data(rd io.Reader) error                     { return r.s.Data(rd) }
func (r relaySession) Reset()                                      {}
func (r relaySession) Logout() error                               { return nil }

func (b *smtpBackend) received() []sent {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]sent(nil), b.mails...)
}

type smtpSession struct {
	b      *smtpBackend
	authed bool
	cur    sent
}

func (s *smtpSession) AuthMechanisms() []string { return []string{sasl.Plain} }
func (s *smtpSession) Auth(string) (sasl.Server, error) {
	return sasl.NewPlainServer(func(_, user, pass string) error {
		if user != s.b.user || pass != s.b.pass {
			return errors.New("bad credentials")
		}
		s.authed = true
		return nil
	}), nil
}
func (s *smtpSession) Mail(from string, _ *smtp.MailOptions) error {
	if !s.authed {
		return errors.New("not logged in")
	}
	s.cur.from = from
	return nil
}
func (s *smtpSession) Rcpt(to string, _ *smtp.RcptOptions) error {
	s.cur.to = append(s.cur.to, to)
	return nil
}
func (s *smtpSession) Data(r io.Reader) error {
	b, err := io.ReadAll(r)
	s.cur.data = b
	s.b.mu.Lock()
	s.b.mails = append(s.b.mails, s.cur)
	s.b.mu.Unlock()
	s.cur = sent{}
	return err
}
func (s *smtpSession) Reset()        {}
func (s *smtpSession) Logout() error { return nil }

func fakeSMTP(t *testing.T, user, pass string) (*smtpBackend, int) {
	t.Helper()
	be := &smtpBackend{user: user, pass: pass}
	srv := smtp.NewServer(be)
	srv.AllowInsecureAuth = true
	srv.Domain = "localhost"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return be, ln.Addr().(*net.TCPAddr).Port
}

type literal struct {
	*bytes.Reader
}

func (l literal) Size() int64 { return int64(l.Len()) }

func appendMail(t *testing.T, u *imapmemserver.User, raw string) {
	t.Helper()
	raw = strings.ReplaceAll(raw, "\n", "\r\n")
	if _, err := u.Append("INBOX", literal{bytes.NewReader([]byte(raw))}, &imap.AppendOptions{}); err != nil {
		t.Fatal(err)
	}
}

const invoiceMail = `From: Alice <alice@example.com>
To: invoices@acme.test
Subject: Invoice 42
Message-ID: <42@example.com>
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary="b"

--b
Content-Type: text/plain

Please find the invoice attached.
--b
Content-Type: application/xml
Content-Disposition: attachment; filename="invoice-42.xml"

<Invoice/>
--b
Content-Type: application/pdf
Content-Disposition: attachment; filename="invoice-43.pdf"
Content-Transfer-Encoding: base64

JVBERi0xLjQK
--b
Content-Type: text/plain
Content-Disposition: attachment; filename="notes.txt"

notes
--b--
`

const autoMail = `From: robot@example.com
To: invoices@acme.test
Subject: Out of office
Message-ID: <ooo@example.com>
Auto-Submitted: auto-replied
Content-Type: text/plain

I am away.
`

// setup opens a database with the tenant acme and starts a jobs
// manager on it; now, if given, is the database's clock, set before the
// manager runs.
func setup(t *testing.T, now ...func() time.Time) (*store.DB, *store.Tenant, *jobs.Manager, *worker) {
	t.Helper()
	dir := t.TempDir()
	db, err := storetest.Open(t, filepath.Join(dir, "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	if len(now) > 0 {
		db.Now = now[0]
	}
	t.Cleanup(func() { db.Close() })
	tn, err := db.CreateTenant(context.Background(), "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	w := &worker{}
	m := jobs.New(jobs.Options{DB: db, Worker: w, Dir: filepath.Join(dir, "buffer"), Runners: 2, Queue: 10,
		CheckTimeout: time.Minute, MaxAttempts: 2, TTL: time.Hour, KeepExpired: time.Hour})
	ctx, cancel := context.WithCancel(context.Background())
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); m.Stop(time.Second) })
	return db, tn, m, w
}

func poller(db *store.DB, m *jobs.Manager, keys *seal.Keys) *Poller {
	return New(Options{DB: db, Jobs: m, Keys: keys, Log: slog.New(slog.DiscardHandler),
		Policy: callback.Policy{AllowPrivate: true}, AllowInsecure: true, Timeout: 5 * time.Second})
}

// A mail's invoices are checked as jobs of the mode mail, the mail is
// moved to the done folder, and the sender gets the results with the
// HTML reports once both jobs are done; an automatic mail is taken but
// not answered, and nothing is checked twice.
func TestPollAndReply(t *testing.T) {
	ctx := context.Background()
	db, tn, m, w := setup(t)
	u, imapPort := fakeIMAP(t, "invoices@acme.test", "pw")
	be, smtpPort := fakeSMTP(t, "invoices@acme.test", "pw")
	appendMail(t, u, invoiceMail)
	appendMail(t, u, autoMail)

	p := poller(db, m, nil)
	secret, _ := seal.SealSecret(ctx, nil, tn.ID, SecretName, "pw")
	a := &store.MailAccount{TenantID: tn.ID, Enabled: true, Host: "127.0.0.1", Port: imapPort, Security: store.MailPlain,
		Username: "invoices@acme.test", Auth: store.MailAuthPassword, Secret: secret, Folder: "INBOX",
		Interval: time.Minute, Reply: store.MailReplySender, SMTPHost: "127.0.0.1", SMTPPort: smtpPort,
		SMTPSecurity: store.MailPlain}
	if err := db.SetMailAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	p.RunOnce(ctx)
	acc, err := db.MailAccount(ctx, tn.ID)
	if err != nil || acc.LastError != "" || acc.LastPollAt == nil || !acc.NextPollAt.After(time.Now()) {
		t.Fatalf("account after the poll: %+v, %v", acc, err)
	}
	msgs, err := db.MailMessages(ctx, tn.ID, 10)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("mails: %d, %v", len(msgs), err)
	}
	var inv, auto *store.MailMessage
	for _, mm := range msgs {
		if mm.Subject == "Invoice 42" {
			inv = mm
		} else {
			auto = mm
		}
	}
	if inv == nil || len(inv.Jobs) != 2 || inv.ReplyTo != "alice@example.com" || (inv.ReplyState != store.ReplyPending && inv.ReplyState != store.ReplySent) ||
		len(inv.Skipped) != 1 || !strings.Contains(inv.Skipped[0], "notes.txt") {
		t.Fatalf("invoice mail: %+v", inv)
	}
	if auto == nil || len(auto.Jobs) != 0 || auto.ReplyState != store.ReplyNone {
		t.Fatalf("automatic mail: %+v", auto)
	}
	for _, id := range inv.Jobs {
		j := waitDone(t, db, tn.ID, id)
		if j.Origin != store.OriginMail || j.Mode != store.ModePoll {
			t.Errorf("job %s: origin %q, mode %q", id, j.Origin, j.Mode)
		}
	}
	w.mu.Lock()
	if len(w.modes) != 2 || w.modes[0] != "mail" || w.modes[1] != "mail" {
		t.Errorf("checked in the modes %v", w.modes)
	}
	w.mu.Unlock()
	st, err := u.Status("INBOX", &imap.StatusOptions{NumMessages: true})
	if err != nil || *st.NumMessages != 0 {
		t.Fatalf("INBOX after the poll: %+v, %v", st, err)
	}
	st, err = u.Status(DefaultDoneFolder, &imap.StatusOptions{NumMessages: true})
	if err != nil || *st.NumMessages != 2 {
		t.Fatalf("done folder after the poll: %+v, %v", st, err)
	}

	// The jobs are done: the reply goes out (on this round, if they were
	// done before its replies, else on the next).
	p.RunOnce(ctx)
	got := be.received()
	if len(got) != 1 || got[0].to[0] != "alice@example.com" || got[0].from != "invoices@acme.test" {
		t.Fatalf("replies: %+v", got)
	}
	body := string(got[0].data)
	for _, want := range []string{"Subject: invocheck: Invoice 42", "Auto-Submitted: auto-replied", "invoice-42.xml: valid",
		"invoice-43.pdf: valid", "notes.txt: not an XML or PDF file", "filename=report-invoice-42.html", "filename=report-invoice-43.html"} {
		if !strings.Contains(body, want) {
			t.Errorf("reply lacks %q:\n%s", want, body)
		}
	}
	msgs, _ = db.MailMessages(ctx, tn.ID, 10)
	for _, mm := range msgs {
		if mm.ID == inv.ID && (mm.ReplyState != store.ReplySent || mm.RepliedAt == nil) {
			t.Errorf("reply state: %+v", mm)
		}
	}

	// The same mail again (it was not moved, say): taken, not checked.
	appendMail(t, u, invoiceMail)
	if err := db.SetMailAccount(ctx, a); err != nil { // due at once
		t.Fatal(err)
	}
	p.RunOnce(ctx)
	if msgs, _ := db.MailMessages(ctx, tn.ID, 10); len(msgs) != 2 {
		t.Errorf("mails after the same mail again: %d", len(msgs))
	}
	if st, _ := u.Status("INBOX", &imap.StatusOptions{NumMessages: true}); *st.NumMessages != 0 {
		t.Errorf("the mail seen before stays in the INBOX")
	}
	if len(be.received()) != 1 {
		t.Errorf("replies: %d", len(be.received()))
	}
}

// A wrong password is the account's last error; nothing is taken.
func TestPollError(t *testing.T) {
	ctx := context.Background()
	db, tn, m, _ := setup(t)
	u, port := fakeIMAP(t, "invoices@acme.test", "pw")
	appendMail(t, u, invoiceMail)
	a := &store.MailAccount{TenantID: tn.ID, Enabled: true, Host: "127.0.0.1", Port: port, Security: store.MailPlain,
		Username: "invoices@acme.test", Auth: store.MailAuthPassword, Secret: "p:wrong", Folder: "INBOX", Interval: time.Minute}
	if err := db.SetMailAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	poller(db, m, nil).RunOnce(ctx)
	acc, _ := db.MailAccount(ctx, tn.ID)
	if !strings.Contains(acc.LastError, "IMAP login") {
		t.Errorf("last error: %q", acc.LastError)
	}
	if msgs, _ := db.MailMessages(ctx, tn.ID, 10); len(msgs) != 0 {
		t.Errorf("mails: %d", len(msgs))
	}
	// Without mail.allow_insecure a connection in the clear is refused.
	p := New(Options{DB: db, Jobs: m, Log: slog.New(slog.DiscardHandler), Policy: callback.Policy{AllowPrivate: true}})
	if _, err := p.Poll(ctx, acc); err == nil || !strings.Contains(err.Error(), "allow_insecure") {
		t.Errorf("plain without allow_insecure: %v", err)
	}
	// Nor is a private address without mail.allow_private.
	p = New(Options{DB: db, Jobs: m, Log: slog.New(slog.DiscardHandler), AllowInsecure: true})
	if _, err := p.Poll(ctx, acc); err == nil || !strings.Contains(err.Error(), "not a public address") {
		t.Errorf("private address: %v", err)
	}
}

func waitDone(t *testing.T, db *store.DB, tenantID int64, id string) *store.Job {
	t.Helper()
	for range 500 {
		j, err := db.Job(context.Background(), tenantID, id)
		if err == nil && j.State == store.StateDone {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job %s not done", id)
	return nil
}

func TestParse(t *testing.T) {
	m := parse([]byte(strings.ReplaceAll(invoiceMail, "\n", "\r\n")), 1)
	if m.messageID != "42@example.com" || m.from != "alice@example.com" || m.automatic || len(m.files) != 1 ||
		m.files[0].name != "invoice-42.xml" || string(m.files[0].data) != "<Invoice/>" {
		t.Fatalf("parsed: %+v", m)
	}
	if len(m.skipped) != 2 || !strings.Contains(m.skipped[0], "more than 1 invoices") {
		t.Errorf("skipped: %q", m.skipped)
	}
	if a := parse([]byte(strings.ReplaceAll(autoMail, "\n", "\r\n")), 5); !a.automatic || len(a.files) != 0 {
		t.Errorf("automatic mail: %+v", a)
	}
	// Bounces without Auto-Submitted are automatic too (review BV1).
	for name, mail := range map[string]string{
		"report":      "From: someone@example.com\nContent-Type: multipart/report; report-type=delivery-status; boundary=b\n\n--b\nContent-Type: text/plain\n\nfailed\n--b--\n",
		"null path":   "Return-Path: <>\nFrom: someone@example.com\nContent-Type: text/plain\n\nfailed\n",
		"daemon":      "From: Mail Delivery System <MAILER-DAEMON@mx.example.com>\nContent-Type: text/plain\n\nfailed\n",
		"postmaster":  "From: postmaster@example.com\nContent-Type: text/plain\n\nfailed\n",
		"x-autoreply": "From: someone@example.com\nX-Autoreply: yes\nContent-Type: text/plain\n\naway\n",
	} {
		if a := parse([]byte(strings.ReplaceAll(mail, "\n", "\r\n")), 5); !a.automatic {
			t.Errorf("%s: not automatic: %+v", name, a)
		}
	}
	if a := parse([]byte(strings.ReplaceAll("Return-Path: <alice@example.com>\nFrom: alice@example.com\nContent-Type: text/plain\n\nhi\n", "\n", "\r\n")), 5); a.automatic {
		t.Errorf("a plain mail is automatic: %+v", a)
	}
}

// A relay that offers no AUTH gets the answer without credentials; an
// answer to a fixed address goes there.
func TestReplyWithoutAuth(t *testing.T) {
	ctx := context.Background()
	db, tn, m, _ := setup(t)
	u, imapPort := fakeIMAP(t, "invoices@acme.test", "pw")
	be, smtpPort := fakeSMTP(t, "", "")
	be.noAuth = true
	appendMail(t, u, invoiceMail)
	a := &store.MailAccount{TenantID: tn.ID, Enabled: true, Host: "127.0.0.1", Port: imapPort, Security: store.MailPlain,
		Username: "invoices@acme.test", Auth: store.MailAuthPassword, Secret: "p:pw", Folder: "INBOX", DoneFolder: "Done",
		Interval: time.Minute, Reply: store.MailReplyAddress, ReplyAddress: "ap@acme.test", SMTPHost: "127.0.0.1",
		SMTPPort: smtpPort, SMTPSecurity: store.MailPlain, SMTPFrom: "robot@acme.test"}
	if err := db.SetMailAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	p := poller(db, m, nil)
	p.RunOnce(ctx)
	msgs, _ := db.MailMessages(ctx, tn.ID, 10)
	if len(msgs) != 1 {
		t.Fatalf("mails: %d", len(msgs))
	}
	for _, id := range msgs[0].Jobs {
		waitDone(t, db, tn.ID, id)
	}
	p.RunOnce(ctx)
	got := be.received()
	if len(got) != 1 || got[0].to[0] != "ap@acme.test" || got[0].from != "robot@acme.test" {
		t.Fatalf("replies: %+v", got)
	}
	if st, err := u.Status("Done", &imap.StatusOptions{NumMessages: true}); err != nil || *st.NumMessages != 1 {
		t.Errorf("done folder: %v", err)
	}
}

// Where the answer of a mail goes: an automatic mail is answered to the
// fixed address but not to its sender; an answer, a bounce and a mail
// from the replies' own address are answered nowhere (reviews BV1, BV2).
func TestReplyTo(t *testing.T) {
	mk := func(head string) *parsed {
		return parse([]byte(strings.ReplaceAll(head+"Content-Type: text/plain\n\nhi\n", "\n", "\r\n")), 5)
	}
	sender := &store.MailAccount{Reply: store.MailReplySender, Username: "invoices@acme.test"}
	fixed := &store.MailAccount{Reply: store.MailReplyAddress, ReplyAddress: "ap@acme.test", Username: "invoices@acme.test",
		SMTPFrom: "robot@acme.test"}
	for _, c := range []struct {
		name, head        string
		toSender, toFixed string
	}{
		{"plain", "From: alice@example.com\n", "alice@example.com", "ap@acme.test"},
		{"reply-to", "From: alice@example.com\nReply-To: ap@example.com\n", "ap@example.com", "ap@acme.test"},
		{"generated", "From: erp@example.com\nAuto-Submitted: auto-generated\n", "", "ap@acme.test"},
		{"list", "From: alice@example.com\nList-Id: <l.example.com>\n", "", "ap@acme.test"},
		{"no auto-response", "From: erp@example.com\nX-Auto-Response-Suppress: All\n", "", "ap@acme.test"},
		{"x-autoreply", "From: bob@example.com\nX-Autoreply: yes\n", "", ""},
		{"own answer", "From: invocheck <robot@acme.test>\nAuto-Submitted: auto-replied\n", "", ""},
		{"from the replies' address", "From: robot@acme.test\n", "robot@acme.test", ""},
		{"bounce", "From: MAILER-DAEMON@mx.acme.test\n", "", ""},
		{"out of office", "From: bob@example.com\nAuto-Submitted: auto-replied\n", "", ""},
	} {
		m := mk(c.head)
		if got := replyTo(sender, m); got != c.toSender {
			t.Errorf("%s, to the sender: %q, want %q", c.name, got, c.toSender)
		}
		if got := replyTo(fixed, m); got != c.toFixed {
			t.Errorf("%s, to the fixed address: %q, want %q", c.name, got, c.toFixed)
		}
	}
}
