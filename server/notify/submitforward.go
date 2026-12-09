package notify

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"

	"github.com/tim-riep/invocheck/server/store"
)

var forwardTexts = map[string]map[string]string{
	"en": {
		"subject":  "Invoice %s from %s",
		"subject0": "Invoice submitted by %s",
		"intro":    "%s submitted this invoice through its submission link on %s. invocheck checked it against the European standard for e-invoices, EN 16931: valid.",
		"number":   "Invoice",
		"date":     "Date",
		"seller":   "Seller",
		"buyer":    "Buyer",
		"amount":   "Amount due",
		"file":     "File",
		"check":    "Check",
		"attached": "The invoice is attached as it was submitted.",
		"reply":    "Answers to this mail go to the seller's address in the invoice.",
	},
	"de": {
		"subject":  "Rechnung %s von %s",
		"subject0": "Rechnung eingereicht von %s",
		"intro":    "%s hat diese Rechnung am %s über den Einreichungs-Link eingereicht. invocheck hat sie gegen die europäische Norm für E-Rechnungen, EN 16931, geprüft: gültig.",
		"number":   "Rechnung",
		"date":     "Datum",
		"seller":   "Verkäufer",
		"buyer":    "Käufer",
		"amount":   "Zahlbetrag",
		"file":     "Datei",
		"check":    "Prüfung",
		"attached": "Die Rechnung ist so angehängt, wie sie eingereicht wurde.",
		"reply":    "Antworten auf diese E-Mail gehen an die Adresse des Verkäufers in der Rechnung.",
	},
}

func forwardText(lang, key string, args ...any) string {
	m, ok := forwardTexts[lang]
	if !ok {
		m = forwardTexts["en"]
	}
	return fmt.Sprintf(m[key], args...)
}

// SubmitForward is the mail that forwards a valid invoice uploaded
// through a submission link to the link's address (the tenant's accounts
// payable inbox): the invoice's facts in the text and the invoice
// attached as submitted. replyTo is the seller's address in the invoice
// ("" none); sender names the tenant.
func SubmitForward(lang, sender string, f *store.SubmitForward, j *store.Job, invoice []byte, replyTo string) Report {
	inv := j.Summary.Invoice
	subject := forwardText(lang, "subject0", line(f.LinkName))
	if inv.Number != "" {
		seller := inv.Seller
		if seller == "" {
			seller = f.LinkName
		}
		subject = forwardText(lang, "subject", line(inv.Number), line(seller))
	}
	var b strings.Builder
	b.WriteString(forwardText(lang, "intro", line(f.LinkName), j.CreatedAt.UTC().Format("2006-01-02 15:04 MST")))
	b.WriteString("\n\n")
	amount := strings.TrimSpace(inv.Amount + " " + inv.Currency)
	if inv.Amount == "" {
		amount = ""
	}
	name := j.InputName
	for _, kv := range [][2]string{{"number", inv.Number}, {"date", inv.Date}, {"seller", inv.Seller}, {"buyer", inv.Buyer},
		{"amount", amount}, {"file", name}, {"check", j.ID}} {
		if kv[1] != "" {
			fmt.Fprintf(&b, "%s: %s\n", forwardText(lang, kv[0]), line(kv[1]))
		}
	}
	fmt.Fprintf(&b, "\n%s\n", forwardText(lang, "attached"))
	if replyTo != "" {
		fmt.Fprintf(&b, "%s\n", forwardText(lang, "reply"))
	}
	ctype, ext := "application/xml", ".xml"
	if bytes.HasPrefix(invoice, []byte("%PDF")) {
		ctype, ext = "application/pdf", ".pdf"
	}
	file := attachmentName(name)
	if file == "" {
		file = strings.TrimSuffix(ReportFileName(j), ".html") + ext
		file = strings.Replace(file, "report-", "invoice-", 1)
	}
	return Report{To: f.To, ReplyTo: replyTo, Sender: sender, Subject: line(subject), Text: b.String(),
		Files: []File{{Name: file, ContentType: ctype, Data: invoice}}, Automatic: true}
}

// attachmentName is a file name of the uploader made safe for a mail:
// its last path element, printable, at most 100 bytes ("" none).
func attachmentName(s string) string {
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	s = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) || r == '"' {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	for len(s) > 100 {
		r := []rune(s)
		s = string(r[:len(r)-1])
	}
	if s == "." || s == ".." {
		return ""
	}
	return s
}
