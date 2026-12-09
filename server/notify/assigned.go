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
		"subjectN":  "%d checks assigned to you",
		"introN":    "%s assigned these %d checks of %s to you in invocheck.",
		"openN":     "Your open checks in the panel:",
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
		"subjectN":  "%d Prüfungen Ihnen zugewiesen",
		"introN":    "%s hat Ihnen diese %d Prüfungen von %s in invocheck zugewiesen.",
		"openN":     "Ihre offenen Prüfungen im Panel:",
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

// AssignedMany is the mail that tells a user of the tenant that by
// assigned the checks js to it at once, in the tenant panel's bulk
// action: a line per check with the invoice's number, seller, amount and
// result, and a link to the user's open checks (list "" none). With a
// single check it is Assigned with link the check's page (one "" none).
func AssignedMany(lang, sender, to, by string, js []*store.Job, list, one string) Report {
	if len(js) == 1 {
		return Assigned(lang, sender, to, by, js[0], one)
	}
	var b strings.Builder
	b.WriteString(assignedText(lang, "introN", line(by), len(js), line(sender)))
	b.WriteString("\n\n")
	for _, j := range js {
		fmt.Fprintf(&b, "- %s\n", jobLine(lang, j))
	}
	if list != "" {
		fmt.Fprintf(&b, "\n%s\n%s\n", assignedText(lang, "openN"), list)
	}
	return Report{To: to, Sender: sender, Subject: line(assignedText(lang, "subjectN", len(js))), Text: b.String(), Automatic: true}
}

// MyChecksLink is the address of the tenant panel's list of the user's
// own open checks ("" if the server has no panel address,
// notify.panel_url).
func (n *Notifier) MyChecksLink(slug string) string {
	if n == nil || n.o.PanelURL == "" {
		return ""
	}
	return strings.TrimRight(strings.ReplaceAll(n.o.PanelURL, "{tenant}", slug), "/") + "/jobs?assignee=me&handled=no"
}

// UnassignedLink is the address of the tenant panel's list of the open
// invalid or rejected checks assigned to nobody ("" without notify.panel_url).
func (n *Notifier) UnassignedLink(slug string) string {
	if n == nil || n.o.PanelURL == "" {
		return ""
	}
	return strings.TrimRight(strings.ReplaceAll(n.o.PanelURL, "{tenant}", slug), "/") + "/jobs?assignee=none&handled=no&verdict=problem"
}

// JobLink is the address of the page of the tenant's check in its
// panel ("" if the server has no panel address, notify.panel_url).
func (n *Notifier) JobLink(slug, id string) string {
	if n == nil || n.o.PanelURL == "" {
		return ""
	}
	return strings.TrimRight(strings.ReplaceAll(n.o.PanelURL, "{tenant}", slug), "/") + "/jobs/" + id
}

// jobLine is a check in a line of a mail: the invoice's number, seller,
// amount and result (or the file's name), then the check's id.
func jobLine(lang string, j *store.Job) string {
	inv := j.Summary.Invoice
	var parts []string
	for _, s := range []string{inv.Number, inv.Seller} {
		if s != "" {
			parts = append(parts, line(s))
		}
	}
	if inv.Amount != "" {
		parts = append(parts, line(strings.TrimSpace(inv.Amount+" "+inv.Currency)))
	}
	if v := j.Summary.Verdict; v != "" {
		if t := assignedText(lang, v); t != "" {
			v = t
		}
		parts = append(parts, line(v))
	}
	if len(parts) == 0 && j.InputName != "" {
		parts = append(parts, line(j.InputName))
	}
	parts = append(parts, assignedText(lang, "check")+" "+j.ID)
	return strings.Join(parts, ", ")
}
