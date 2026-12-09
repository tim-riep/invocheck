package notify

import (
	"fmt"
	"strings"

	"github.com/tim-riep/invocheck/server/store"
)

var assignedTexts = map[string]map[string]string{
	"en": {
		"subject":   "Check of invoice %s assigned to you",
		"subject0":  "Check %s assigned to you",
		"intro":     "%s assigned this check of %s to you in invocheck.",
		"number":    "Invoice",
		"seller":    "Seller",
		"amount":    "Amount due",
		"verdict":   "Result",
		"file":      "File",
		"check":     "Check",
		"open":      "Open it in the panel:",
		"valid":     "valid",
		"invalid":   "invalid",
		"reject":    "rejected",
		"unchecked": "not checked",
	},
	"de": {
		"subject":   "Prüfung der Rechnung %s Ihnen zugewiesen",
		"subject0":  "Prüfung %s Ihnen zugewiesen",
		"intro":     "%s hat Ihnen diese Prüfung von %s in invocheck zugewiesen.",
		"number":    "Rechnung",
		"seller":    "Verkäufer",
		"amount":    "Zahlbetrag",
		"verdict":   "Ergebnis",
		"file":      "Datei",
		"check":     "Prüfung",
		"open":      "Im Panel öffnen:",
		"valid":     "gültig",
		"invalid":   "ungültig",
		"reject":    "abgewiesen",
		"unchecked": "nicht geprüft",
	},
}

func assignedText(lang, key string, args ...any) string {
	m, ok := assignedTexts[lang]
	if !ok {
		m = assignedTexts["en"]
	}
	return fmt.Sprintf(m[key], args...)
}

// Assigned is the mail that tells a user of the tenant that by assigned
// the check j to it: the invoice's facts and a link to the check's page
// in the panel (link "" none). sender names the tenant.
func Assigned(lang, sender, to, by string, j *store.Job, link string) Report {
	inv := j.Summary.Invoice
	subject := assignedText(lang, "subject0", j.ID)
	if inv.Number != "" {
		subject = assignedText(lang, "subject", line(inv.Number))
	}
	var b strings.Builder
	b.WriteString(assignedText(lang, "intro", line(by), line(sender)))
	b.WriteString("\n\n")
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
		{"verdict", verdict}, {"file", j.InputName}, {"check", j.ID}} {
		if kv[1] != "" {
			fmt.Fprintf(&b, "%s: %s\n", assignedText(lang, kv[0]), line(kv[1]))
		}
	}
	if link != "" {
		fmt.Fprintf(&b, "\n%s\n%s\n", assignedText(lang, "open"), link)
	}
	return Report{To: to, Sender: sender, Subject: line(subject), Text: b.String(), Automatic: true}
}

// JobLink is the address of the page of the tenant's check in its
// panel ("" if the server has no panel address, notify.panel_url).
func (n *Notifier) JobLink(slug, id string) string {
	if n == nil || n.o.PanelURL == "" {
		return ""
	}
	return strings.TrimRight(strings.ReplaceAll(n.o.PanelURL, "{tenant}", slug), "/") + "/jobs/" + id
}
