package notify

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/store"
)

// maxReportFindings is the most errors listed in a report mail's text.
const maxReportFindings = 20

var reportTexts = map[string]map[string]string{
	"en": {
		"subject":   "Invoice %s: %s (checked by %s)",
		"of":        "of %s",
		"intro":     "%s has checked your invoice %s against the European standard for e-invoices, %s.",
		"result":    "Result",
		"errors_n":  "%d error(s)",
		"errors":    "Errors",
		"more":      "and %d more, see the report",
		"note_from": "Message from %s",
		"attached":  "The full report is attached (%s); open it in a web browser.",
		"reply":     "Answer this mail to reach %s.",
		"submit":    "Please check the corrected invoice and submit it here (valid until %s):",
		"valid":     "valid",
		"invalid":   "invalid",
		"reject":    "rejected",
		"unchecked": "not checked",
	},
	"de": {
		"subject":   "Rechnung %s: %s (geprüft von %s)",
		"of":        "vom %s",
		"intro":     "%s hat Ihre Rechnung %s gegen die europäische Norm für E-Rechnungen geprüft, %s.",
		"result":    "Ergebnis",
		"errors_n":  "%d Fehler",
		"errors":    "Fehler",
		"more":      "und %d weitere, siehe Bericht",
		"note_from": "Nachricht von %s",
		"attached":  "Der vollständige Bericht ist angehängt (%s); öffnen Sie ihn in einem Webbrowser.",
		"reply":     "Antworten Sie auf diese E-Mail, um %s zu erreichen.",
		"submit":    "Bitte prüfen und reichen Sie die korrigierte Rechnung hier ein (gültig bis %s):",
		"valid":     "gültig",
		"invalid":   "ungültig",
		"reject":    "abgewiesen",
		"unchecked": "nicht geprüft",
	},
}

func reportText(lang, key string, args ...any) string {
	m, ok := reportTexts[lang]
	if !ok {
		m = reportTexts["en"]
	}
	s, ok := m[key]
	if !ok {
		s = key
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// line joins the lines of s with spaces.
func line(s string) string { return strings.Join(strings.Fields(s), " ") }

// ReportFileName is the name of a job's attached HTML report.
func ReportFileName(j *store.Job) string {
	base := j.Summary.Invoice.Number
	if base == "" {
		base = j.ID
	}
	base = strings.Map(func(r rune) rune {
		if r < 0x80 && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.') {
			return r
		}
		return '_'
	}, base)
	if len(base) > 60 {
		base = base[:60]
	}
	return "report-" + base + ".html"
}

// ReportOf is the mail of a job's report in lang (de or en) from the
// tenant named sender to the address to, answers to replyTo, with the
// sender's note, the errors of rep and the HTML report.
func ReportOf(lang, sender, to, replyTo, note string, j *store.Job, rep *invocheck.Report, html []byte) Report {
	sender = line(sender)
	v := j.Summary.Invoice
	inv := v.Number
	if inv == "" {
		inv = j.InputName
	}
	verdict := reportText(lang, j.Summary.Verdict)
	var b strings.Builder
	what := inv
	if v.Date != "" {
		what += " " + reportText(lang, "of", v.Date)
	}
	if v.Amount != "" {
		what += " (" + strings.TrimSpace(v.Amount+" "+v.Currency) + ")"
	}
	std := "EN 16931"
	if j.Summary.CIUS != "" {
		std += " / " + j.Summary.CIUS
	}
	fmt.Fprintf(&b, "%s\n\n", reportText(lang, "intro", sender, line(what), std))
	var fatal []invocheck.Finding
	if rep != nil {
		for _, f := range rep.Findings {
			if f.Severity == invocheck.Fatal {
				fatal = append(fatal, f)
			}
		}
	}
	fmt.Fprintf(&b, "%s: %s", reportText(lang, "result"), verdict)
	if len(fatal) > 0 {
		fmt.Fprintf(&b, " (%s)", reportText(lang, "errors_n", len(fatal)))
	}
	b.WriteString("\n")
	if len(fatal) > 0 {
		fmt.Fprintf(&b, "\n%s:\n", reportText(lang, "errors"))
		for i, f := range fatal {
			if i == maxReportFindings {
				fmt.Fprintf(&b, "- %s\n", reportText(lang, "more", len(fatal)-i))
				break
			}
			id := f.Rule
			if id == "" {
				id = f.Source.String()
			}
			fmt.Fprintf(&b, "- %s: %s\n", line(id), line(f.Message))
		}
	}
	if note != "" {
		who := replyTo
		if who == "" {
			who = sender
		}
		fmt.Fprintf(&b, "\n%s:\n%s\n", reportText(lang, "note_from", who), note)
	}
	name := ReportFileName(j)
	// A check without the HTML report (an automatic mail) has nothing
	// attached.
	if len(html) > 0 {
		fmt.Fprintf(&b, "\n%s\n", reportText(lang, "attached", name))
	} else if replyTo != "" {
		b.WriteString("\n")
	}
	if replyTo != "" {
		fmt.Fprintf(&b, "%s\n", reportText(lang, "reply", sender))
	}
	return Report{To: to, ReplyTo: replyTo, Sender: sender, Subject: line(reportText(lang, "subject", line(inv), verdict, sender)),
		Text: b.String(), HTML: html, FileName: name}
}

// WithSubmitLink adds a submission link to the text of r: where the
// supplier checks and submits the corrected invoice, valid until until.
func WithSubmitLink(r Report, lang, url string, until time.Time) Report {
	r.Text += fmt.Sprintf("\n%s\n%s\n", reportText(lang, "submit", until.UTC().Format("2006-01-02")), url)
	return r
}
