package notify

import (
	"context"
	"errors"
	"io"
	"mime/quotedprintable"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/tim-riep/invocheck/server/store"
)

type sent struct {
	from string
	to   []string
	data string
}

type backend struct {
	mu    sync.Mutex
	mails []sent
	fail  bool
}

func (b *backend) NewSession(*smtp.Conn) (smtp.Session, error) { return &session{b: b}, nil }

func (b *backend) received() []sent {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]sent(nil), b.mails...)
}

type session struct {
	b      *backend
	authed bool
	cur    sent
}

func (s *session) AuthMechanisms() []string { return []string{sasl.Plain} }
func (s *session) Auth(string) (sasl.Server, error) {
	return sasl.NewPlainServer(func(_, user, pass string) error {
		if user != "bot" || pass != "pw" {
			return errors.New("bad credentials")
		}
		s.authed = true
		return nil
	}), nil
}
func (s *session) Mail(from string, _ *smtp.MailOptions) error {
	if !s.authed {
		return errors.New("not logged in")
	}
	s.cur.from = from
	return nil
}
func (s *session) Rcpt(to string, _ *smtp.RcptOptions) error {
	s.cur.to = append(s.cur.to, to)
	return nil
}
func (s *session) Data(r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.b.mu.Lock()
	defer s.b.mu.Unlock()
	if s.b.fail {
		return errors.New("mailbox full")
	}
	head, body, _ := strings.Cut(string(b), "\r\n\r\n")
	text, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(body)))
	if err != nil {
		return err
	}
	s.cur.data = strings.ReplaceAll(head+"\n\n"+string(text), "\r\n", "\n")
	s.b.mails = append(s.b.mails, s.cur)
	s.cur = sent{}
	return nil
}
func (s *session) Reset()        {}
func (s *session) Logout() error { return nil }

func fakeSMTP(t *testing.T) (*backend, int) {
	t.Helper()
	be := &backend{}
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

func openDB(t *testing.T) *store.DB {
	t.Helper()
	d, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

// Each event of a tenant is mailed once to its owners; an event that is
// over and comes back is mailed again; nothing is recorded when the
// mail could not be sent; the owners may choose addresses or none.
func TestNotify(t *testing.T) {
	ctx := context.Background()
	d := openDB(t)
	be, port := fakeSMTP(t)
	n := New(Options{DB: d, SMTP: SMTP{Host: "127.0.0.1", Port: port, Security: "plain", Username: "bot", Password: "pw", From: "invocheck@platform.example"},
		PanelURL: "https://invocheck.example/{tenant}/panel/"})

	tn, _ := d.CreateTenant(ctx, "acme", "Acme GmbH")
	d.SetTenantLanguage(ctx, tn.ID, "en")
	quiet, _ := d.CreateTenant(ctx, "quiet", "Quiet")
	d.CreateUser(ctx, tn.ID, "ann@acme.example", "h", store.RoleOwner)
	d.CreateUser(ctx, tn.ID, "bob@acme.example", "h", store.RoleMember)
	off, _ := d.CreateUser(ctx, tn.ID, "old@acme.example", "h", store.RoleOwner)
	d.SetUserEnabled(ctx, tn.ID, off.ID, false)
	d.CreateUser(ctx, quiet.ID, "q@quiet.example", "h", store.RoleOwner)
	d.CreateAPIKey(ctx, quiet.ID, "far", "h1", "aaaa", ptr(d.Now().Add(60*24*time.Hour)))

	// A callback job that failed for good.
	const job = "cccccccccccccccccccccccccc"
	exp := d.Now().Add(time.Hour)
	if err := d.CreateJob(ctx, &store.Job{ID: job, TenantID: tn.ID, Mode: store.ModeCallback, State: store.StateQueued, ExpiresAt: exp,
		InputName: "inv-1.xml", CallbackURL: "https://erp.acme.example/cb"}); err != nil {
		t.Fatal(err)
	}
	d.StartJob(ctx, tn.ID, job)
	if err := d.FinishJob(ctx, tn.ID, job, "", store.Summary{Verdict: "valid", Key: "k"}, "", exp); err != nil {
		t.Fatal(err)
	}
	x, _ := d.Delivery(ctx, tn.ID, job)
	if err := d.RecordAttempt(ctx, x.ID, 0, store.Attempt{Status: 503, Error: "answered 503", State: store.DeliveryFailed}); err != nil {
		t.Fatal(err)
	}
	// An API key that expires in two days, one revoked, one far off.
	d.CreateAPIKey(ctx, tn.ID, "ci", "h2", "wxyz", ptr(d.Now().Add(48*time.Hour)))
	k, _ := d.CreateAPIKey(ctx, tn.ID, "gone", "h3", "gggg", ptr(d.Now().Add(time.Hour)))
	d.RevokeAPIKey(ctx, tn.ID, k.ID)
	// The daily quota used up.
	d.SetTenantLimits(ctx, tn.ID, store.Limits{DailyQuota: 1})
	d.TakeDailyCheck(ctx, tn.ID, 1)

	n.Sweep(ctx)
	ms := be.received()
	if len(ms) != 1 {
		t.Fatalf("mails: %d", len(ms))
	}
	m := ms[0]
	if m.from != "invocheck@platform.example" || strings.Join(m.to, ",") != "ann@acme.example" {
		t.Fatalf("envelope %q %v", m.from, m.to)
	}
	for _, want := range []string{"Subject: invocheck: 3 new event(s) of acme", "Auto-Submitted: auto-generated",
		"The callback of check " + job + " (inv-1.xml) failed for good after 1 attempts (last: HTTP 503).",
		`The API key "ci" (…wxyz) expires on`, "The daily quota of 1 checks is used up",
		"\nhttps://invocheck.example/acme/panel/\n"} {
		if !strings.Contains(m.data, want) {
			t.Errorf("mail lacks %q:\n%s", want, m.data)
		}
	}
	if strings.Contains(m.data, "gone") {
		t.Error("a revoked key was notified")
	}

	// Again: nothing new.
	n.Sweep(ctx)
	if got := len(be.received()); got != 1 {
		t.Fatalf("mails after a second sweep: %d", got)
	}

	// The mailbox fails: sent to the chosen addresses, in German.
	d.SetTenantLanguage(ctx, tn.ID, "de")
	if err := d.SetTenantNotify(ctx, tn.ID, store.NotifyAddresses, []string{"ops@acme.example", "it@acme.example"}); err != nil {
		t.Fatal(err)
	}
	if err := d.SetMailAccount(ctx, &store.MailAccount{TenantID: tn.ID, Enabled: true, Host: "imap.acme.example", Port: 993, Security: store.MailTLS,
		Username: "invoices@acme.example", Auth: store.MailAuthPassword, Folder: "INBOX", Interval: 5 * time.Minute, Reply: store.MailReplyNone}); err != nil {
		t.Fatal(err)
	}
	if err := d.MailPolled(ctx, tn.ID, "IMAP login: bad\ncredentials", d.Now()); err != nil {
		t.Fatal(err)
	}
	be.mu.Lock()
	be.fail = true
	be.mu.Unlock()
	n.Sweep(ctx)
	if got := len(be.received()); got != 1 {
		t.Fatalf("mails while the server refuses: %d", got)
	}
	be.mu.Lock()
	be.fail = false
	be.mu.Unlock()
	n.Sweep(ctx)
	ms = be.received()
	if len(ms) != 2 {
		t.Fatalf("mails: %d", len(ms))
	}
	m = ms[1]
	if strings.Join(m.to, ",") != "ops@acme.example,it@acme.example" || !strings.Contains(m.data, "invoices@acme.example nicht abholen: IMAP login: bad credentials") ||
		strings.Contains(m.data, "Callback") || !strings.Contains(m.data, "https://invocheck.example/acme/panel/mail") {
		t.Fatalf("second mail %v:\n%s", m.to, m.data)
	}

	// The mailbox works again, then fails the same way: mailed again.
	d.MailPolled(ctx, tn.ID, "", d.Now())
	n.Sweep(ctx)
	d.MailPolled(ctx, tn.ID, "IMAP login: bad credentials", d.Now())
	n.Sweep(ctx)
	if got := len(be.received()); got != 3 {
		t.Fatalf("mails after the mailbox failed again: %d", got)
	}
	// It goes on failing with other words: not mailed again (review BW2).
	d.MailPolled(ctx, tn.ID, "IMAP: read tcp 10.0.0.1:41234->192.0.2.1:993: i/o timeout", d.Now())
	n.Sweep(ctx)
	d.MailPolled(ctx, tn.ID, "IMAP: read tcp 10.0.0.1:41299->192.0.2.1:993: i/o timeout", d.Now())
	n.Sweep(ctx)
	if got := len(be.received()); got != 3 {
		t.Fatalf("mails while the mailbox fails with changing errors: %d", got)
	}

	// Off: nothing is sent.
	d.SetTenantNotify(ctx, tn.ID, store.NotifyOff, nil)
	d.MailPolled(ctx, tn.ID, "another error", d.Now())
	n.Sweep(ctx)
	if got := len(be.received()); got != 3 {
		t.Fatalf("mails with notifications off: %d", got)
	}

	// A test mail.
	if err := n.Test(ctx, []string{"admin@platform.example"}); err != nil {
		t.Fatal(err)
	}
	if ms := be.received(); len(ms) != 4 || ms[3].to[0] != "admin@platform.example" || !strings.Contains(ms[3].data, "invocheck: test") {
		t.Fatalf("test mail %+v", ms[len(ms)-1])
	}
}

func ptr[T any](v T) *T { return &v }

// A submission that could not be forwarded for good is notified once,
// with a link to the checks of the submission links.
func TestNotifyForward(t *testing.T) {
	ctx := context.Background()
	d := openDB(t)
	be, port := fakeSMTP(t)
	n := New(Options{DB: d, SMTP: SMTP{Host: "127.0.0.1", Port: port, Security: "plain", Username: "bot", Password: "pw", From: "invocheck@platform.example"},
		PanelURL: "https://invocheck.example/{tenant}/panel/"})
	tn, _ := d.CreateTenant(ctx, "acme", "Acme GmbH")
	d.SetTenantLanguage(ctx, tn.ID, "en")
	d.CreateUser(ctx, tn.ID, "ann@acme.example", "h", store.RoleOwner)
	const job = "ffffffffffffffffffffffffff"
	if err := d.CreateJob(ctx, &store.Job{ID: job, TenantID: tn.ID, Mode: store.ModeSync, State: store.StateDone, ExpiresAt: d.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	l, _ := d.CreateSubmitLink(ctx, tn.ID, "l1", "Bolt GmbH", "h", "icu_x", d.Now().Add(time.Hour), "ann@acme.example")
	d.AddSubmitForward(ctx, tn.ID, job, l, "ap@acme.example", "")
	n.Sweep(ctx)
	if got := len(be.received()); got != 0 {
		t.Fatalf("mails for a pending forward: %d", got)
	}
	d.SubmitForwardFailed(ctx, tn.ID, job, "550 mailbox unavailable", time.Time{})
	n.Sweep(ctx)
	n.Sweep(ctx)
	ms := be.received()
	if len(ms) != 1 || !strings.Contains(ms[0].data, `The invoice of check `+job+`, submitted through the link "Bolt GmbH", could not be forwarded to ap@acme.example (last: 550 mailbox unavailable).`) ||
		!strings.Contains(ms[0].data, "https://invocheck.example/acme/panel/jobs?origin=link") {
		t.Fatalf("mails %d: %+v", len(ms), ms)
	}
}
