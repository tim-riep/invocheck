package mail

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

// The valid invoices of a mail are forwarded to the account's address
// with Reply-To the sender; in the mode all every checked invoice goes,
// with its report. A mail with no valid invoice is skipped.
func TestForward(t *testing.T) {
	ctx := context.Background()
	db, tn, m, w := setup(t)
	w.invalidPDF = true
	u, imapPort := fakeIMAP(t, "invoices@acme.test", "pw")
	be, smtpPort := fakeSMTP(t, "invoices@acme.test", "pw")
	appendMail(t, u, invoiceMail)
	appendMail(t, u, pdfMail)
	a := &store.MailAccount{TenantID: tn.ID, Enabled: true, Host: "127.0.0.1", Port: imapPort, Security: store.MailPlain,
		Username: "invoices@acme.test", Auth: store.MailAuthPassword, Secret: "p:pw", Folder: "INBOX",
		Interval: time.Minute, Reply: store.MailReplyNone, SMTPHost: "127.0.0.1", SMTPPort: smtpPort,
		SMTPSecurity: store.MailPlain, Forward: store.MailForwardValid, ForwardAddress: "ap@acme.test"}
	if err := db.SetMailAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	p := poller(db, m, nil)
	run := func() []*store.MailMessage {
		t.Helper()
		p.RunOnce(ctx)
		msgs, _ := db.MailMessages(ctx, tn.ID, 10)
		for _, mm := range msgs {
			for _, id := range mm.Jobs {
				waitDone(t, db, tn.ID, id)
			}
		}
		p.RunOnce(ctx)
		msgs, _ = db.MailMessages(ctx, tn.ID, 10)
		return msgs
	}
	msgs := run()
	if len(msgs) != 2 {
		t.Fatalf("mails: %d", len(msgs))
	}
	got := be.received()
	if len(got) != 1 || got[0].to[0] != "ap@acme.test" || got[0].from != "invoices@acme.test" {
		t.Fatalf("forwards: %+v", got)
	}
	body := string(got[0].data)
	for _, want := range []string{"Subject: Fwd: Invoice 42", "Reply-To: <alice@example.com>", "Auto-Submitted: auto-generated",
		"filename=invoice-42.xml", "PEludm9pY2UvPg==", "invoice-42.xml: valid", "invoice-43.pdf: invalid", "not forwarded"} {
		if !strings.Contains(body, want) {
			t.Errorf("forward lacks %q:\n%s", want, body)
		}
	}
	for _, bad := range []string{"filename=invoice-43.pdf", "filename=report-"} {
		if strings.Contains(body, bad) {
			t.Errorf("forward has %q:\n%s", bad, body)
		}
	}
	states := map[string]int{}
	for _, mm := range msgs {
		states[mm.ForwardState]++
		if mm.ForwardState == store.ReplySent && (mm.Forwarded != 1 || mm.ForwardTo != "ap@acme.test") {
			t.Errorf("forwarded mail: %+v", mm)
		}
	}
	if states[store.ReplySent] != 1 || states[store.ForwardSkipped] != 1 {
		t.Errorf("forward states: %v", states)
	}

	// The mode all forwards every checked invoice with its report.
	a.Forward = store.MailForwardAll
	if err := db.SetMailAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	appendMail(t, u, strings.Replace(invoiceMail, "<42@example.com>", "<45@example.com>", 1))
	run()
	got = be.received()
	if len(got) != 2 {
		t.Fatalf("forwards: %d", len(got))
	}
	body = string(got[1].data)
	for _, want := range []string{"filename=invoice-42.xml", "filename=invoice-43.pdf", "filename=report-invoice-42.html",
		"filename=report-invoice-43.html", "invoice-43.pdf: invalid", "attached"} {
		if !strings.Contains(body, want) {
			t.Errorf("forward of all lacks %q:\n%s", want, body)
		}
	}
}

// A forward that cannot be sent is tried again, MaxReplyAttempts times.
func TestForwardRetries(t *testing.T) {
	ctx := context.Background()
	db, tn, m, _ := setup(t)
	u, imapPort := fakeIMAP(t, "invoices@acme.test", "pw")
	appendMail(t, u, invoiceMail)
	a := &store.MailAccount{TenantID: tn.ID, Enabled: true, Host: "127.0.0.1", Port: imapPort, Security: store.MailPlain,
		Username: "invoices@acme.test", Auth: store.MailAuthPassword, Secret: "p:pw", Folder: "INBOX",
		Interval: time.Minute, Reply: store.MailReplyNone, SMTPHost: "127.0.0.1", SMTPPort: 1, SMTPSecurity: store.MailPlain,
		Forward: store.MailForwardValid, ForwardAddress: "ap@acme.test"}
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
	for range MaxReplyAttempts {
		p.Forwards(ctx)
	}
	msgs, _ = db.MailMessages(ctx, tn.ID, 10)
	if mm := msgs[0]; mm.ForwardState != store.ReplyFailed || mm.ForwardAttempts != MaxReplyAttempts || mm.ForwardError == "" || mm.Forwarded != 0 {
		t.Errorf("after the attempts: %+v", mm)
	}
}

// Which mails are forwarded: automatic ones (an ERP's) are, answers,
// bounces and mails from the replies' own address are not.
func TestForwardTo(t *testing.T) {
	mk := func(head string) *parsed {
		return parse([]byte(strings.ReplaceAll(head+"Content-Type: text/plain\n\nhi\n", "\n", "\r\n")), 5)
	}
	a := &store.MailAccount{Username: "invoices@acme.test", SMTPFrom: "robot@acme.test", Forward: store.MailForwardValid,
		ForwardAddress: "ap@acme.test"}
	for _, c := range []struct {
		name, head, want string
	}{
		{"plain", "From: alice@example.com\n", "ap@acme.test"},
		{"generated", "From: erp@example.com\nAuto-Submitted: auto-generated\n", "ap@acme.test"},
		{"own forward", "From: invocheck <robot@acme.test>\nAuto-Submitted: auto-generated\n", ""},
		{"own answer", "From: invocheck <robot@acme.test>\nAuto-Submitted: auto-replied\n", ""},
		{"bounce", "From: MAILER-DAEMON@mx.acme.test\n", ""},
		{"out of office", "From: bob@example.com\nAuto-Submitted: auto-replied\n", ""},
	} {
		if got := forwardTo(a, mk(c.head)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	off := &store.MailAccount{Username: "invoices@acme.test", Forward: store.MailForwardNone, ForwardAddress: "ap@acme.test"}
	if got := forwardTo(off, mk("From: alice@example.com\n")); got != "" {
		t.Errorf("forward off: %q", got)
	}
}

// pdfMail has one PDF invoice only, which the worker of TestForward
// answers invalid.
const pdfMail = `From: Bob <bob@example.com>
To: invoices@acme.test
Subject: Invoice 44
Message-ID: <44@example.com>
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary="b"

--b
Content-Type: application/pdf
Content-Disposition: attachment; filename="invoice-44.pdf"
Content-Transfer-Encoding: base64

JVBERi0xLjQK
--b--
`
