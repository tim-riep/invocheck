package panel

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/store"
)

// Reports mailed to the supplier: from a check's page a user mails the
// result with the HTML report attached to an address, by default the
// address of the tenant's seller contact, else the seller's e-mail
// address in the invoice, by the platform's SMTP server
// (notify.*; api.MailReport). Answers go to the user (Reply-To).

// reportMailView is the form and the list of the mails of the job of a
// page.
type reportMailView struct {
	// Can: the report can be mailed (done with an HTML report, in the
	// buffer).
	Can  bool
	List []*store.ReportMail
	// To is the address the form proposes; Lang the mail's language.
	To, Lang string
	Action   string
	Max      int
	// Link: the user may add a submission link (an owner, where the
	// links are on); LinkOn: it is ticked (the check is not valid).
	Link, LinkOn bool
	// Auto is the outcome of the automatic mail (store.AutoMailSent and
	// so on; "" none).
	Auto string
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
	auto, err := p.o.DB.AutoMailOf(rq.r.Context(), rq.tenant.ID, j.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	can := api.Mailable(j, p.now())
	if !can && len(ms) == 0 && auto == "" {
		return nil, nil
	}
	v := &reportMailView{Can: can, List: ms, Lang: api.MailLanguage(j.Language, rq.tenant.Language),
		Action: rq.base + "/jobs/" + j.ID + "/mail", Max: api.MaxMailNote,
		Link: p.submitLinksOn() && rq.session.User.Role == store.RoleOwner, LinkOn: j.Summary.Verdict != "valid", Auto: auto}
	if can {
		var invoice string
		if rep, err := api.ReadReport(rq.r.Context(), p.o.Jobs, j); err == nil && rep.Document != nil && api.ValidMailAddress(rep.Document.SellerEmail) {
			invoice = rep.Document.SellerEmail
		}
		v.To = p.contactAddress(rq, j, invoice)
	}
	return v, nil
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
	req := api.MailRequest{To: store.NormalizeEmail(strings.TrimSpace(r.PostFormValue("to"))), Language: r.PostFormValue("lang"),
		ReplyTo: rq.session.User.Email}
	if !api.ValidMailAddress(req.To) {
		p.fail(w, rq, http.StatusBadRequest, "rmail.bad_to")
		return
	}
	if req.Note, ok = api.CleanMailNote(r.PostFormValue("note")); !ok {
		p.fail(w, rq, http.StatusBadRequest, "rmail.bad_note")
		return
	}
	if req.Language != "de" && req.Language != "en" {
		p.fail(w, rq, http.StatusBadRequest, "rmail.bad_lang")
		return
	}
	sender := rq.tenant.Name
	if sender == "" {
		sender = rq.tenant.Slug
	}
	// An owner may add a submission link for the corrected invoice; it
	// is deleted again when the mail is not sent.
	var link *store.SubmitLink
	if r.PostFormValue("submit_link") != "" && p.submitLinksOn() && rq.session.User.Role == store.RoleOwner && api.Mailable(j, p.now()) {
		var err error
		link, err = api.MailSubmitLink(r, p.o.DB, api.SubmitURL(p.o.ShareURL), rq.tenant.Slug, j, &req, rq.session.User.Email, p.now())
		switch {
		case errors.Is(err, store.ErrTooManySubmitLinks):
			p.fail(w, rq, http.StatusConflict, "links.too_many")
			return
		case err != nil:
			p.actionFailed(w, rq, err)
			return
		}
	}
	m, err := api.MailReport(r.Context(), p.notify, p.o.Jobs, p.o.DB, sender, j, req, rq.session.User.Email)
	if link != nil {
		if err != nil {
			p.o.DB.DeleteSubmitLink(context.WithoutCancel(r.Context()), rq.tenant.ID, link.ID)
		} else {
			p.audit(rq, store.AuditSubmitLinkCreate, link.Name, "link="+link.ID+" expires="+link.ExpiresAt.Format(time.RFC3339)+" mail="+m.ID)
		}
	}
	switch {
	case errors.Is(err, api.ErrNotMailable):
		p.fail(w, rq, http.StatusConflict, "rmail.not_mailable")
	case errors.Is(err, store.ErrTooManyReportMails):
		p.fail(w, rq, http.StatusTooManyRequests, "rmail.too_many")
	case errors.Is(err, api.ErrMailFailed):
		p.o.Log.Warn("panel: mailing a report failed", "tenant", rq.tenant.Slug, "job", j.ID, "error", err.Error())
		p.audit(rq, store.AuditReportMail, j.ID, "to="+req.To+" failed")
		p.jobViewAt(w, rq, j, http.StatusBadGateway, "", text(rq.lang, "rmail.failed"), "")
	case err != nil:
		p.notFoundOr(w, rq, err)
	default:
		detail := "to=" + req.To
		if link != nil {
			detail += " link=" + link.ID
		}
		p.audit(rq, store.AuditReportMail, j.ID, detail)
		p.jobViewAt(w, rq, j, http.StatusOK, text(rq.lang, "rmail.sent", req.To), "", "")
	}
}

var reportMailTexts = map[string]map[string]string{
	"en": {
		"rmail.title":        "Mail the report",
		"rmail.intro_page":   "Send the result and the HTML report to the supplier, for example to have the invoice corrected. The address is the seller's from the invoice, if it gives one. Answers come to your address.",
		"rmail.to":           "To",
		"rmail.lang":         "Language of the mail",
		"rmail.note":         "Your message (optional)",
		"rmail.send":         "Send",
		"rmail.submit_link":  "Add a submission link for the corrected invoice (valid 90 days)",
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
	},
	"de": {
		"rmail.title":        "Bericht per E-Mail senden",
		"rmail.intro_page":   "Senden Sie das Ergebnis und den HTML-Bericht an den Lieferanten, etwa damit er die Rechnung korrigiert. Vorgeschlagen ist die Adresse des Verkäufers aus der Rechnung, falls sie eine nennt. Antworten gehen an Ihre Adresse.",
		"rmail.to":           "An",
		"rmail.lang":         "Sprache der E-Mail",
		"rmail.note":         "Ihre Nachricht (optional)",
		"rmail.send":         "Senden",
		"rmail.submit_link":  "Einreichungs-Link für die korrigierte Rechnung anfügen (90 Tage gültig)",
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
