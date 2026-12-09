package notify

import (
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

func TestSubmitForwardMail(t *testing.T) {
	f := &store.SubmitForward{LinkName: "Bolt  GmbH", To: "ap@acme.test"}
	j := &store.Job{ID: "j1", CreatedAt: time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC), InputName: `C:\tmp\inv "1".pdf`}
	j.Summary.Invoice = store.Invoice{Number: "R-1", Amount: "10.00", Currency: "EUR"}
	m := SubmitForward("en", "Acme", f, j, []byte("%PDF-1.7"), "")
	if m.To != "ap@acme.test" || m.Sender != "Acme" || m.Subject != "Invoice R-1 from Bolt GmbH" || m.ReplyTo != "" {
		t.Fatalf("%+v", m)
	}
	if len(m.Files) != 1 || m.Files[0].Name != "inv 1.pdf" || m.Files[0].ContentType != "application/pdf" {
		t.Fatalf("files %+v", m.Files)
	}
	if !strings.Contains(m.Text, "Bolt GmbH submitted this invoice through its submission link on 2026-12-09 08:00 UTC") ||
		!strings.Contains(m.Text, "Amount due: 10.00 EUR\n") || strings.Contains(m.Text, "Seller:") || strings.Contains(m.Text, "Answers") {
		t.Fatalf("text:\n%s", m.Text)
	}
	// No number, no file name: an XML named by the check.
	j = &store.Job{ID: "j2"}
	m = SubmitForward("de", "Acme", f, j, []byte("<Invoice/>"), "s@x.test")
	if m.Subject != "Rechnung eingereicht von Bolt GmbH" || m.Files[0].Name != "invoice-j2.xml" || m.Files[0].ContentType != "application/xml" ||
		m.ReplyTo != "s@x.test" || !strings.Contains(m.Text, "Antworten auf diese E-Mail") {
		t.Fatalf("%+v", m)
	}
	if got := attachmentName(".."); got != "" {
		t.Errorf("..: %q", got)
	}
	if got := attachmentName(strings.Repeat("ä", 120)); len([]rune(got)) > 100 || len(got) > 100 {
		t.Errorf("long name: %d bytes", len(got))
	}
}
