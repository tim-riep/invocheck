package notify

import (
	"fmt"
	"strings"

	"github.com/tim-riep/invocheck/server/store"
)

var commentedTexts = map[string]map[string]string{
	"en": {
		"subject":  "Comment on the check of invoice %s",
		"subject0": "Comment on check %s",
		"intro":    "%s commented on this check of %s assigned to you in invocheck:",
	},
	"de": {
		"subject":  "Kommentar zur Prüfung der Rechnung %s",
		"subject0": "Kommentar zur Prüfung %s",
		"intro":    "%s hat diese Ihnen zugewiesene Prüfung von %s in invocheck kommentiert:",
	},
}

func commentedText(lang, key string, args ...any) string {
	m, ok := commentedTexts[lang]
	if !ok {
		m = commentedTexts["en"]
	}
	return fmt.Sprintf(m[key], args...)
}

// Commented is the mail that tells the user a check is assigned to (to)
// that by commented on it: the comment, quoted, the invoice's facts and
// a link to the check's page ("" none).
func Commented(lang, sender, to, by string, j *store.Job, body, link string) Report {
	inv := j.Summary.Invoice
	subject := commentedText(lang, "subject0", j.ID)
	if inv.Number != "" {
		subject = commentedText(lang, "subject", line(inv.Number))
	}
	var b strings.Builder
	b.WriteString(commentedText(lang, "intro", line(by), line(sender)))
	b.WriteString("\n\n")
	for _, l := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		fmt.Fprintf(&b, "> %s\n", line(l))
	}
	b.WriteString("\n")
	amount := ""
	if inv.Amount != "" {
		amount = strings.TrimSpace(inv.Amount + " " + inv.Currency)
	}
	verdict := j.Summary.Verdict
	if verdict != "" {
		if v := assignedText(lang, verdict); v != "" {
			verdict = v
		}
	}
	for _, kv := range [][2]string{{"number", inv.Number}, {"seller", inv.Seller}, {"amount", amount},
		{"verdict", verdict}, {"check", j.ID}} {
		if kv[1] != "" {
			fmt.Fprintf(&b, "%s: %s\n", assignedText(lang, kv[0]), line(kv[1]))
		}
	}
	if link != "" {
		fmt.Fprintf(&b, "\n%s\n%s\n", assignedText(lang, "open"), link)
	}
	return Report{To: to, Sender: sender, Subject: line(subject), Text: b.String(), Automatic: true}
}
