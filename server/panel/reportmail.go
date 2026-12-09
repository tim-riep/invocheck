package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

// Reports mailed to the supplier: from a check's page a user mails the
// result with the HTML report attached to an address, by default the
// seller's e-mail address in the invoice, by the platform's SMTP server
// (notify.*). Answers go to the user (Reply-To).
const (
	// maxMailNote is the most characters of the user's own words.
	maxMailNote = 2000
	// maxMailFindings is the most errors listed in the mail's text.
	maxMailFindings = 20
	// maxMailReport bounds the JSON report read for the mail, and the
	// HTML report attached.
	maxMailReport = 16 << 20
)

// reportMailView is the form and the list of the mails of the job of a
// page.
type reportMailView struct {
	// Can: the report can be mailed (done with an HTML report, in the
	// buffer).
	Can  bool
	List []*store.ReportMail
	// To is the address the form proposes; Lang the mail's language.
	To, Lang, Note string
	Action         string
	Max            int
}

// reportMailable reports whether a job's report can be mailed.
func (p *Panel) reportMailable(j *store.Job) bool {
	return j.State == store.StateDone && j.HTML && j.ExpiresAt.After(p.now())
}

// reportMails returns the mail form and list of the job's page (nil:
// mails are off, or none can be sent and none was).
func (p *Panel) reportMails(rq *request, j *store.Job) (*reportMailView, error) {
	if p.notify == nil {
		return nil, nil
	}
	ms, err := p.o.DB.ReportMails(rq.r.Context(), rq.tenant.ID, j.ID)
	if err != nil {
		return nil, err
	}
	can := p.reportMailable(j)
	if !can && len(ms) == 0 {
		return nil, nil
	}
	v := &reportMailView{Can: can, List: ms, Lang: mailLang(j.Language, rq.tenant.Language),
		Action: rq.base + "/jobs/" + j.ID + "/mail", Max: maxMailNote}
	if can {
		if rep, err := p.mailReport(rq, j); err == nil && rep.Document != nil && validAddress(rep.Document.SellerEmail) {
			v.To = rep.Document.SellerEmail
		}
	}
	return v, nil
}

// mailLang is the language of a report's mail: the report's, else the
// tenant's, else English.
func mailLang(langs ...string) string {
	for _, l := range langs {
		if l == "de" || l == "en" {
			return l
		}
	}
	return "en"
}

// mailReport reads the job's JSON report.
func (p *Panel) mailReport(rq *request, j *store.Job) (*invocheck.Report, error) {
	f, _, err := p.o.Jobs.Open(rq.r.Context(), j, jobs.ReportFile)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rep invocheck.Report
	if err := json.NewDecoder(io.LimitReader(f, maxMailReport)).Decode(&rep); err != nil {
		return nil, err
	}
	return &rep, nil
}

// mailNote cleans the user's own words: valid UTF-8, line breaks kept,
// other control characters dropped, at most maxMailNote characters.
func mailNote(s string) (string, bool) {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\r\n", "\n")
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	return s, utf8.RuneCountInString(s) <= maxMailNote
}

// sendReportMail mails the job's report to the address of the form.
func (p *Panel) sendReportMail(w http.ResponseWriter, r *http.Request, rq *request) {
	if p.notify == nil {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	j, ok := p.job(w, r, rq)
	if !ok {
		return
	}
	to := store.NormalizeEmail(strings.TrimSpace(r.PostFormValue("to")))
	if !validAddress(to) || strings.ContainsAny(to, "<>\"\r\n") {
		p.fail(w, rq, http.StatusBadRequest, "rmail.bad_to")
		return
	}
	note, ok := mailNote(r.PostFormValue("note"))
	if !ok {
		p.fail(w, rq, http.StatusBadRequest, "rmail.bad_note")
		return
	}
	lang := r.PostFormValue("lang")
	if lang != "de" && lang != "en" {
		p.fail(w, rq, http.StatusBadRequest, "rmail.bad_lang")
		return
	}
	if !p.reportMailable(j) {
		p.fail(w, rq, http.StatusConflict, "rmail.not_mailable")
		return
	}
	rep, err := p.mailReport(rq, j)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	f, _, err := p.o.Jobs.Open(r.Context(), j, jobs.ReportHTMLFile)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	html, err := io.ReadAll(io.LimitReader(f, maxMailReport))
	f.Close()
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	user := rq.session.User.Email
	m, err := p.o.DB.AddReportMail(r.Context(), rq.tenant.ID, j.ID, httpx.NewID(), to, user)
	switch {
	case errors.Is(err, store.ErrTooManyReportMails):
		p.fail(w, rq, http.StatusTooManyRequests, "rmail.too_many")
		return
	case err != nil:
		p.notFoundOr(w, rq, err)
		return
	}
	sender := rq.tenant.Name
	if sender == "" {
		sender = rq.tenant.Slug
	}
	mail := notify.Report{To: to, ReplyTo: user, Sender: oneLine(sender),
		Subject: reportMailSubject(lang, sender, j), Text: reportMailText(lang, sender, user, note, j, rep),
		HTML: html, FileName: reportFileName(j)}
	if err := p.notify.SendReport(r.Context(), mail); err != nil {
		p.o.Log.Warn("panel: mailing a report failed", "tenant", rq.tenant.Slug, "job", j.ID, "error", err.Error())
		if ferr := p.o.DB.ReportMailFailed(r.Context(), rq.tenant.ID, m.ID, err.Error()); ferr != nil {
			p.o.Log.Error("panel: recording a failed report mail", "error", ferr.Error())
		}
		p.audit(rq, store.AuditReportMail, j.ID, "to="+to+" failed")
		p.jobViewAt(w, rq, j, http.StatusBadGateway, "", text(rq.lang, "rmail.failed"), "")
		return
	}
	p.audit(rq, store.AuditReportMail, j.ID, "to="+to)
	p.jobViewAt(w, rq, j, http.StatusOK, text(rq.lang, "rmail.sent", to), "", "")
}

// oneLine joins the lines of s with spaces.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// reportFileName is the name of the attached HTML report.
func reportFileName(j *store.Job) string {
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

// verdictWord names a verdict in a mail.
func verdictWord(lang, verdict string) string {
	if s := text(lang, "verdict."+verdict); s != "verdict."+verdict {
		return s
	}
	return verdict
}

// reportMailSubject is the subject of a report's mail.
func reportMailSubject(lang, sender string, j *store.Job) string {
	inv := j.Summary.Invoice.Number
	if inv == "" {
		inv = j.InputName
	}
	return oneLine(text(lang, "rmail.subject", inv, verdictWord(lang, j.Summary.Verdict), sender))
}

// reportMailText is the text of a report's mail: who checked which
// invoice with what result, its errors, the user's words.
func reportMailText(lang, sender, user, note string, j *store.Job, rep *invocheck.Report) string {
	var b strings.Builder
	v := j.Summary.Invoice
	what := v.Number
	if what == "" {
		what = j.InputName
	}
	if v.Date != "" {
		what += " " + text(lang, "rmail.of", v.Date)
	}
	if v.Amount != "" {
		what += " (" + strings.TrimSpace(v.Amount+" "+v.Currency) + ")"
	}
	std := "EN 16931"
	if j.Summary.CIUS != "" {
		std += " / " + j.Summary.CIUS
	}
	fmt.Fprintf(&b, "%s\n\n", text(lang, "rmail.intro", oneLine(sender), oneLine(what), std))
	var fatal []invocheck.Finding
	if rep != nil {
		for _, f := range rep.Findings {
			if f.Severity == invocheck.Fatal {
				fatal = append(fatal, f)
			}
		}
	}
	fmt.Fprintf(&b, "%s: %s", text(lang, "rmail.result"), verdictWord(lang, j.Summary.Verdict))
	if len(fatal) > 0 {
		fmt.Fprintf(&b, " (%s)", text(lang, "rmail.errors_n", len(fatal)))
	}
	b.WriteString("\n")
	if len(fatal) > 0 {
		fmt.Fprintf(&b, "\n%s:\n", text(lang, "rmail.errors"))
		for i, f := range fatal {
			if i == maxMailFindings {
				fmt.Fprintf(&b, "- %s\n", text(lang, "rmail.more", len(fatal)-i))
				break
			}
			id := f.Rule
			if id == "" {
				id = f.Source.String()
			}
			fmt.Fprintf(&b, "- %s: %s\n", oneLine(id), oneLine(f.Message))
		}
	}
	if note != "" {
		fmt.Fprintf(&b, "\n%s:\n%s\n", text(lang, "rmail.note_from", user), note)
	}
	fmt.Fprintf(&b, "\n%s\n", text(lang, "rmail.attached", reportFileName(j)))
	fmt.Fprintf(&b, "%s\n", text(lang, "rmail.reply", oneLine(sender)))
	return b.String()
}

var reportMailTexts = map[string]map[string]string{
	"en": {
		"rmail.title":        "Mail the report",
		"rmail.intro_page":   "Send the result and the HTML report to the supplier, for example to have the invoice corrected. The address is the seller's from the invoice, if it gives one. Answers come to your address.",
		"rmail.to":           "To",
		"rmail.lang":         "Language of the mail",
		"rmail.note":         "Your message (optional)",
		"rmail.send":         "Send",
		"rmail.sent_list":    "Sent",
		"rmail.by":           "By",
		"rmail.when":         "When",
		"rmail.state":        "State",
		"rmail.ok":           "sent",
		"rmail.sent":         "The report was mailed to %s.",
		"rmail.failed":       "The mail could not be sent; try again later.",
		"rmail.bad_to":       "Give one e-mail address.",
		"rmail.bad_note":     "The message is too long.",
		"rmail.bad_lang":     "Choose the language of the mail.",
		"rmail.not_mailable": "Only a finished check with an HTML report in the buffer can be mailed.",
		"rmail.too_many":     "Too many reports were mailed: at most 50 a day per tenant and 10 per check.",
		"rmail.subject":      "Invoice %s: %s (checked by %s)",
		"rmail.of":           "of %s",
		"rmail.intro":        "%s has checked your invoice %s against the European standard for e-invoices, %s.",
		"rmail.result":       "Result",
		"rmail.errors_n":     "%d error(s)",
		"rmail.errors":       "Errors",
		"rmail.more":         "and %d more, see the report",
		"rmail.note_from":    "Message from %s",
		"rmail.attached":     "The full report is attached (%s); open it in a web browser.",
		"rmail.reply":        "Answer this mail to reach %s.",
	},
	"de": {
		"rmail.title":        "Bericht per E-Mail senden",
		"rmail.intro_page":   "Senden Sie das Ergebnis und den HTML-Bericht an den Lieferanten, etwa damit er die Rechnung korrigiert. Vorgeschlagen ist die Adresse des Verkäufers aus der Rechnung, falls sie eine nennt. Antworten gehen an Ihre Adresse.",
		"rmail.to":           "An",
		"rmail.lang":         "Sprache der E-Mail",
		"rmail.note":         "Ihre Nachricht (optional)",
		"rmail.send":         "Senden",
		"rmail.sent_list":    "Gesendet",
		"rmail.by":           "Von",
		"rmail.when":         "Wann",
		"rmail.state":        "Status",
		"rmail.ok":           "gesendet",
		"rmail.sent":         "Der Bericht wurde an %s gesendet.",
		"rmail.failed":       "Die E-Mail konnte nicht gesendet werden; versuchen Sie es später erneut.",
		"rmail.bad_to":       "Geben Sie eine E-Mail-Adresse an.",
		"rmail.bad_note":     "Die Nachricht ist zu lang.",
		"rmail.bad_lang":     "Wählen Sie die Sprache der E-Mail.",
		"rmail.not_mailable": "Nur eine fertige Prüfung mit HTML-Bericht im Puffer kann gesendet werden.",
		"rmail.too_many":     "Zu viele Berichte gesendet: höchstens 50 am Tag je Mandant und 10 je Prüfung.",
		"rmail.subject":      "Rechnung %s: %s (geprüft von %s)",
		"rmail.of":           "vom %s",
		"rmail.intro":        "%s hat Ihre Rechnung %s gegen die europäische Norm für E-Rechnungen geprüft, %s.",
		"rmail.result":       "Ergebnis",
		"rmail.errors_n":     "%d Fehler",
		"rmail.errors":       "Fehler",
		"rmail.more":         "und %d weitere, siehe Bericht",
		"rmail.note_from":    "Nachricht von %s",
		"rmail.attached":     "Der vollständige Bericht ist angehängt (%s); öffnen Sie ihn in einem Webbrowser.",
		"rmail.reply":        "Antworten Sie auf diese E-Mail, um %s zu erreichen.",
	},
}

func init() {
	for lang, m := range reportMailTexts {
		for k, v := range m {
			if _, ok := texts[lang][k]; !ok {
				texts[lang][k] = v
			}
		}
	}
}
