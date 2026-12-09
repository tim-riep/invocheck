package mail

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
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

// An invoice the mailbox had received valid before is not forwarded
// again in the mode valid (the mail is skipped, its text says why); in
// the mode all it is, marked as a repeat.
func TestForwardRepeats(t *testing.T) {
	ctx := context.Background()
	// Each mail a minute after the last, so the checks have an order.
	var off atomic.Int64
	db, tn, m, w := setup(t, func() time.Time { return time.Now().Add(time.Duration(off.Load())) })
	w.keyed = true
	u, imapPort := fakeIMAP(t, "invoices@acme.test", "pw")
	be, smtpPort := fakeSMTP(t, "invoices@acme.test", "pw")
	a := &store.MailAccount{TenantID: tn.ID, Enabled: true, Host: "127.0.0.1", Port: imapPort, Security: store.MailPlain,
		Username: "invoices@acme.test", Auth: store.MailAuthPassword, Secret: "p:pw", Folder: "INBOX",
		Interval: time.Minute, Reply: store.MailReplyNone, SMTPHost: "127.0.0.1", SMTPPort: smtpPort,
		SMTPSecurity: store.MailPlain, Forward: store.MailForwardValid, ForwardAddress: "ap@acme.test"}
	if err := db.SetMailAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	p := poller(db, m, nil)
	n := 0
	send := func() *store.MailMessage {
		t.Helper()
		n++
		off.Add(int64(time.Minute))
		if err := db.SetMailAccount(ctx, a); err != nil { // due again
			t.Fatal(err)
		}
		appendMail(t, u, strings.Replace(invoiceMail, "<42@example.com>", fmt.Sprintf("<r%d@example.com>", n), 1))
		newest := func() *store.MailMessage {
			msgs, _ := db.MailMessages(ctx, tn.ID, 10)
			var last *store.MailMessage
			for _, mm := range msgs {
				if last == nil || mm.ID > last.ID {
					last = mm
				}
			}
			return last
		}
		p.RunOnce(ctx)
		for _, id := range newest().Jobs {
			waitDone(t, db, tn.ID, id)
		}
		p.RunOnce(ctx)
		return newest()
	}
	first := send()
	if first.ForwardState != store.ReplySent || len(be.received()) != 1 {
		t.Fatalf("first mail: %+v, forwards %d", first, len(be.received()))
	}
	again := send()
	if again.ForwardState != store.ForwardSkipped || again.Forwarded != 0 || len(be.received()) != 1 {
		t.Fatalf("the same invoice again: %+v, forwards %d", again, len(be.received()))
	}
	j, err := db.Job(ctx, tn.ID, again.Jobs[0])
	if err != nil || j.RepeatOf != first.Jobs[0] {
		t.Fatalf("repeat of %q %v, want %s", j.RepeatOf, err, first.Jobs[0])
	}
	if text := ForwardText(again, []*store.Job{j}, nil, map[string]string{j.ID: first.Jobs[0]}); !strings.Contains(text,
		"not forwarded, forwarded before with check "+first.Jobs[0]) {
		t.Errorf("text: %s", text)
	}

	a.Forward = store.MailForwardAll
	if all := send(); all.ForwardState != store.ReplySent || len(be.received()) != 2 {
		t.Fatalf("mode all: %+v, forwards %d", all, len(be.received()))
	}
	body := strings.NewReplacer("=\r\n", "", "=\n", "").Replace(string(be.received()[1].data)) // soft line breaks
	if !strings.Contains(body, "attached, a repeat of check "+first.Jobs[0]) {
		t.Errorf("forward of a repeat:\n%s", body)
	}
}

// Only an invoice that really went out is left out of a later forward,
// and only the same file (review BX1): one received while forwarding was
// off is forwarded when it comes again, and so is one with the same
// seller and number but other content (a correction, or a forgery that
// came first).
func TestForwardOnlyWhatWentOut(t *testing.T) {
	ctx := context.Background()
	var off atomic.Int64
	db, tn, m, w := setup(t, func() time.Time { return time.Now().Add(time.Duration(off.Load())) })
	w.keyed, w.oneKey = true, true
	u, imapPort := fakeIMAP(t, "invoices@acme.test", "pw")
	be, smtpPort := fakeSMTP(t, "invoices@acme.test", "pw")
	a := &store.MailAccount{TenantID: tn.ID, Enabled: true, Host: "127.0.0.1", Port: imapPort, Security: store.MailPlain,
		Username: "invoices@acme.test", Auth: store.MailAuthPassword, Secret: "p:pw", Folder: "INBOX",
		Interval: time.Minute, Reply: store.MailReplyNone, SMTPHost: "127.0.0.1", SMTPPort: smtpPort,
		SMTPSecurity: store.MailPlain, Forward: store.MailForwardNone}
	p := poller(db, m, nil)
	n := 0
	send := func(raw string) *store.MailMessage {
		t.Helper()
		n++
		off.Add(int64(time.Minute))
		if err := db.SetMailAccount(ctx, a); err != nil { // due again
			t.Fatal(err)
		}
		appendMail(t, u, strings.Replace(raw, "<42@example.com>", fmt.Sprintf("<w%d@example.com>", n), 1))
		newest := func() *store.MailMessage {
			msgs, _ := db.MailMessages(ctx, tn.ID, 10)
			var last *store.MailMessage
			for _, mm := range msgs {
				if last == nil || mm.ID > last.ID {
					last = mm
				}
			}
			return last
		}
		p.RunOnce(ctx)
		for _, id := range newest().Jobs {
			waitDone(t, db, tn.ID, id)
		}
		p.RunOnce(ctx)
		return newest()
	}
	if off := send(invoiceMail); off.ForwardState != "none" || len(be.received()) != 0 {
		t.Fatalf("forwarding off: %+v, forwards %d", off, len(be.received()))
	}
	a.Forward, a.ForwardAddress = store.MailForwardValid, "ap@acme.test"
	if on := send(invoiceMail); on.ForwardState != store.ReplySent || on.Forwarded != 2 || len(be.received()) != 1 {
		t.Fatalf("received before, never forwarded: %+v, forwards %d", on, len(be.received()))
	}
	if again := send(invoiceMail); again.ForwardState != store.ForwardSkipped || len(be.received()) != 1 {
		t.Fatalf("forwarded before: %+v, forwards %d", again, len(be.received()))
	}
	// The same seller and number (oneKey), the XML changed, the PDF not.
	changed := strings.Replace(invoiceMail, "<Invoice/>", "<Invoice><Note>IBAN changed</Note></Invoice>", 1)
	c := send(changed)
	if c.ForwardState != store.ReplySent || c.Forwarded != 1 || len(be.received()) != 2 {
		t.Fatalf("other content: %+v, forwards %d", c, len(be.received()))
	}
	body := strings.NewReplacer("=\r\n", "", "=\n", "").Replace(string(be.received()[1].data))
	if !strings.Contains(body, "invoice-42.xml: valid, check "+c.Jobs[0]+", attached, a repeat of check ") ||
		!strings.Contains(body, "invoice-43.pdf: valid, check "+c.Jobs[1]+", not forwarded, forwarded before with check ") {
		t.Errorf("forward:\n%s", body)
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
