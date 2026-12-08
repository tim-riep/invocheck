//go:build e2e

package e2e

import (
	"bytes"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/smtp"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

const ownerPassword = "e2e-owner-password-0123456789"

// mail runs the e-mail ingestion against the GreenMail service of the
// profile "mail": an owner configures acme's mailbox in the panel, a
// mail with an invoice is sent to it by SMTP, the gateway checks the
// attachment as a job and answers the sender, whose mailbox is read by
// IMAP.
func (e *env) mail(t *testing.T) {
	smtpAddr, imapAddr := os.Getenv("E2E_MAIL_SMTP"), os.Getenv("E2E_MAIL_IMAP")
	e.cli(t, ownerPassword+"\n", "user", "create", "-password-stdin", "-role", "owner", "acme", "owner@acme.test")
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	page := func(method, path string, v url.Values) []byte {
		t.Helper()
		var resp *http.Response
		var err error
		if method == http.MethodGet {
			resp, err = c.Get(e.base + path)
		} else {
			resp, err = c.PostForm(e.base+path, v)
		}
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			t.Fatalf("%s %s: %s %.500s", method, path, resp.Status, b)
		}
		return b
	}
	csrf := func(b []byte) string {
		m := csrfRe.FindSubmatch(b)
		if m == nil {
			t.Fatalf("no CSRF token: %.300s", b)
		}
		return string(m[1])
	}
	login := page(http.MethodGet, "/acme/panel/login", nil)
	page(http.MethodPost, "/acme/panel/login", url.Values{"csrf": {csrf(login)}, "email": {"owner@acme.test"}, "password": {ownerPassword}})
	form := page(http.MethodGet, "/acme/panel/mail", nil)
	saved := page(http.MethodPost, "/acme/panel/mail", url.Values{"csrf": {csrf(form)}, "enabled": {"on"},
		"host": {"mail"}, "port": {"3143"}, "security": {"plain"}, "username": {"invoices@acme.test"},
		"auth": {"password"}, "secret": {"invoices"}, "folder": {"INBOX"}, "done_folder": {"Done"}, "interval": {"1"},
		"reply": {"sender"}, "smtp_host": {"mail"}, "smtp_port": {"3025"}, "smtp_security": {"plain"},
		"from": {"invoices@acme.test"}})
	if !bytes.Contains(saved, []byte("saved")) && !bytes.Contains(saved, []byte("gespeichert")) {
		t.Fatalf("mail settings not saved: %.2000s", saved)
	}

	invoice := scenario(t, "reverse-charge/valid-cii.xml")
	msg := "From: alice@example.com\r\nTo: invoices@acme.test\r\nSubject: Invoice E2E\r\n" +
		"Message-ID: <e2e-" + time.Now().Format("150405.000") + "@example.com>\r\nMIME-Version: 1.0\r\n" +
		"Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nInvoice attached.\r\n" +
		"--b\r\nContent-Type: application/xml\r\nContent-Disposition: attachment; filename=invoice.xml\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString(invoice) + "\r\n--b--\r\n"
	if err := smtp.SendMail(smtpAddr, nil, "alice@example.com", []string{"invoices@acme.test"}, []byte(msg)); err != nil {
		t.Fatal(err)
	}

	// The mail is taken, its invoice checked and the answer sent.
	jobRe := regexp.MustCompile(`/acme/panel/jobs/([a-z0-9]+)"`)
	var jobID string
	waitFor(t, "the mail answered", 2*time.Minute, func() (bool, string) {
		b := page(http.MethodGet, "/acme/panel/mail", nil)
		if m := jobRe.FindSubmatch(b); m != nil {
			jobID = string(m[1])
		}
		return jobID != "" && (bytes.Contains(b, []byte(">sent")) || bytes.Contains(b, []byte(">gesendet"))), "not yet"
	})
	var j jobView
	e.getJSON(t, "acme", "/api/v1/jobs/"+jobID, &j)
	if j.Status != "done" || j.Verdict != "valid" {
		t.Fatalf("the mail's job: %+v", j)
	}

	// Alice has the answer with the report.
	cl, err := imapclient.DialInsecure(imapAddr, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	if err := cl.Login("alice@example.com", "alice").Wait(); err != nil {
		t.Fatal(err)
	}
	if _, err := cl.Select("INBOX", nil).Wait(); err != nil {
		t.Fatal(err)
	}
	section := &imap.FetchItemBodySection{}
	msgs, err := cl.Fetch(imap.SeqSetNum(1), &imap.FetchOptions{BodySection: []*imap.FetchItemBodySection{section}}).Collect()
	if err != nil || len(msgs) != 1 {
		t.Fatalf("alice's mail: %d, %v", len(msgs), err)
	}
	body := string(msgs[0].FindBodySection(section))
	for _, want := range []string{"Subject: invocheck: Invoice E2E", "invoice.xml: valid", "filename=report-invoice.html"} {
		if !strings.Contains(body, want) {
			t.Errorf("the answer lacks %q:\n%.3000s", want, body)
		}
	}
}
