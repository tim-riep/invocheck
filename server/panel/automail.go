package panel

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/store"
)

// Automatic report mails: when a tenant's owners turn them on
// (Settings), a sweep mails the report of each invalid check sent by the
// API or uploaded in the panel since then to the seller's address (the
// tenant's seller contact's, else the invoice's), as a user would from
// the check's page (api.MailReport, with the same bounds), optionally
// with a new submission link for the corrected invoice. A repeat of an
// invoice checked before is not mailed again, a check without the
// seller's address not at all, nor one of a seller whose contact leaves
// it out. A mail the SMTP server refused is tried again by the next
// sweeps, autoMailTries times in all.

// AutoMailLease is the leader lease of the sweep of the automatic report
// mails.
const AutoMailLease = "panel.automail"

// autoMailTries is the most attempts of an automatic report mail.
const autoMailTries = 3

// autoMailBatch is the most checks of a tenant one sweep mails.
const autoMailBatch = 20

// autoMailWindow is how far back the sweep looks: a check older than
// that (the sweep was down) is not mailed any more.
const autoMailWindow = 24 * time.Hour

// autoMailOn reports whether automatic report mails can be sent (the
// platform's SMTP server is configured).
func (p *Panel) autoMailOn() bool { return p.notify != nil }

// autoMailLinks reports whether an automatic mail can carry a submission
// link: the links are on and their address is known without a request
// (http.public_url, or subdomain addressing).
func (p *Panel) autoMailLinks() bool {
	if !p.submitLinksOn() {
		return false
	}
	u, err := url.Parse(api.SubmitURL(p.o.ShareURL)(&http.Request{}, "x", "t"))
	return err == nil && u.Host != ""
}

// AutoMails sends the due automatic report mails of all tenants.
func (p *Panel) AutoMails(ctx context.Context) {
	if !p.autoMailOn() {
		return
	}
	ts, err := p.o.DB.Tenants(ctx)
	if err != nil {
		p.o.Log.Error("automail: listing the tenants", "error", err.Error())
		return
	}
	for _, t := range ts {
		if ctx.Err() != nil {
			return
		}
		if !t.Enabled || t.Settings.AutoMail == nil {
			continue
		}
		p.autoMailTenant(ctx, t)
	}
}

// autoMailTenant sends the due automatic report mails of one tenant.
func (p *Panel) autoMailTenant(ctx context.Context, t *store.Tenant) {
	a := t.Settings.AutoMail
	since := time.Unix(a.Since, 0).UTC()
	if w := p.now().Add(-autoMailWindow); since.Before(w) {
		since = w
	}
	js, err := p.o.DB.AutoMailDue(ctx, t.ID, since, autoMailBatch)
	if err != nil {
		p.o.Log.Error("automail: listing the due checks", "tenant", t.Slug, "error", err.Error())
		return
	}
	for _, j := range js {
		if ctx.Err() != nil {
			return
		}
		ok, err := p.o.DB.ClaimAutoMail(ctx, t.ID, j.ID)
		if err != nil || !ok {
			continue
		}
		mctx, cancel := context.WithTimeout(ctx, 2*forwardTimeout)
		outcome := p.autoMail(mctx, t, a, j)
		cancel()
		if ctx.Err() != nil && outcome != store.AutoMailSent {
			// Stopped (a shutdown) while it was mailed: the outcome is
			// the cancellation's (the report "unreadable"), so the next
			// sweep tries again.
			outcome = ""
		}
		if err := p.o.DB.SetAutoMail(context.WithoutCancel(ctx), t.ID, j.ID, outcome); err != nil {
			p.o.Log.Error("automail: recording", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
		}
	}
}

// autoMail mails the report of the tenant's check j and returns the
// outcome to record ("" another attempt later).
func (p *Panel) autoMail(ctx context.Context, t *store.Tenant, a *store.AutoMail, j *store.Job) string {
	if j.RepeatOf != "" {
		return store.AutoMailRepeat
	}
	// The tenant's contact of the seller may leave it out or give its
	// own address.
	contact, err := p.o.DB.SellerContactOf(ctx, t.ID, j.Summary.Invoice.Seller)
	switch {
	case errors.Is(err, store.ErrNotFound):
		contact = nil
	case err != nil:
		p.o.Log.Warn("automail: reading the seller's contact", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
		return ""
	case contact.NoAutoMail:
		return store.AutoMailLeftOut
	}
	rep, err := api.ReadReport(ctx, p.o.Jobs, j)
	if err != nil {
		p.o.Log.Warn("automail: reading the report", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
		return store.AutoMailUnreadable
	}
	var invoiceAddr string
	if rep.Document != nil && api.ValidMailAddress(rep.Document.SellerEmail) {
		invoiceAddr = store.NormalizeEmail(rep.Document.SellerEmail)
	}
	to := store.SellerContactAddress(contact, invoiceAddr)
	if to == "" {
		return store.AutoMailNoAddress
	}
	req := api.MailRequest{To: to, ReplyTo: a.ReplyTo,
		Language: api.MailLanguage(j.Language, t.Language), TextOnly: true, Automatic: true}
	sender := t.Name
	if sender == "" {
		sender = t.Slug
	}
	var link *store.SubmitLink
	if a.SubmitLink && p.autoMailLinks() {
		r := (&http.Request{}).WithContext(ctx)
		link, err = api.MailSubmitLink(r, p.o.DB, api.SubmitURL(p.o.ShareURL), t.Slug, j, &req, store.AutoMailActor, p.now())
		if err != nil {
			// Too many links: the mail goes without one.
			p.o.Log.Warn("automail: no submission link", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
			link = nil
		}
	}
	m, err := api.MailReport(ctx, p.notify, p.o.Jobs, p.o.DB, sender, j, req, store.AutoMailActor)
	bg := context.WithoutCancel(ctx)
	if link != nil {
		if err != nil {
			p.o.DB.DeleteSubmitLink(bg, t.ID, link.ID)
		} else {
			p.autoAudit(bg, t.ID, store.AuditSubmitLinkCreate, link.Name,
				"link="+link.ID+" expires="+link.ExpiresAt.Format(time.RFC3339)+" mail="+m.ID)
		}
	}
	switch {
	case errors.Is(err, store.ErrTooManyReportMails):
		return store.AutoMailLimit
	case errors.Is(err, api.ErrMailFailed):
		p.o.Log.Warn("automail: the mail failed", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
		p.autoAudit(bg, t.ID, store.AuditReportMail, j.ID, "to="+req.To+" failed")
		if n, cerr := p.o.DB.AutoMailAttempts(bg, t.ID, j.ID); cerr == nil && n < autoMailTries {
			return ""
		}
		return store.AutoMailFailed
	case err != nil:
		p.o.Log.Warn("automail: mailing", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
		return store.AutoMailUnreadable
	}
	detail := "to=" + req.To
	if link != nil {
		detail += " link=" + link.ID
	}
	p.autoAudit(bg, t.ID, store.AuditReportMail, j.ID, detail)
	return store.AutoMailSent
}

// autoAudit records an action of the automatic report mails in the
// tenant's audit log.
func (p *Panel) autoAudit(ctx context.Context, tenantID int64, action, target, detail string) {
	e := &store.AuditEvent{TenantID: tenantID, Actor: store.AutoMailActor, Action: action, Target: target, Detail: detail}
	if err := p.o.DB.AddAudit(ctx, e); err != nil {
		p.o.Log.Error("audit log", "action", action, "error", err.Error())
	}
}

// AutoMailLoop runs AutoMails every interval until ctx ends, on one
// process of several under a lease.
func (p *Panel) AutoMailLoop(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if !p.autoMailOn() {
				continue
			}
			if lead, err := p.o.DB.Lead(ctx, AutoMailLease, 3*interval); err == nil && lead {
				p.AutoMails(ctx)
			}
		}
	}
}

var autoMailTexts = map[string]map[string]string{
	"en": {
		"settings.auto":              "Automatic report mails",
		"settings.auto_help":         "Each invalid invoice sent by the API or uploaded here is mailed back to the seller's address (the one under Sellers, else the one in the invoice), with its errors and the report, as from a check's page (at most 50 report mails a day). Not mailed: invoices of the e-mail ingestion (the sender gets an answer anyway) and of submission links (the supplier sees the result at once), repeats of an invoice checked before, invoices without the seller's address, sellers left out under Sellers, and checks marked as handled before the mail (by a user or a corrected invoice).",
		"settings.auto_on":           "Mail the report of each invalid invoice to its seller",
		"settings.auto_link":         "Add a submission link for the corrected invoice (valid 90 days)",
		"settings.auto_reply_to":     "Answers of the suppliers go to (optional)",
		"settings.bad_auto_reply_to": "The address for the answers of the suppliers is not valid.",
		"automail.title":             "Automatic mail to the seller",
		"automail.pending":           "being sent",
		"automail.sent":              "sent",
		"automail.failed":            "failed (three attempts)",
		"automail.no_address":        "not sent: the invoice gives no address of the seller",
		"automail.repeat":            "not sent: a repeat of an invoice checked before",
		"automail.limit":             "not sent: the day's bound of report mails was reached",
		"automail.unreadable":        "not sent: the report could not be read",
		"automail.left_out":          "not sent: the seller's contact leaves it out of the automatic mails",
	},
	"de": {
		"settings.auto":              "Automatische Berichte an Lieferanten",
		"settings.auto_help":         "Jede ungültige Rechnung, die per API kommt oder hier hochgeladen wird, geht an die Adresse des Verkäufers zurück (die unter „Verkäufer“ hinterlegte, sonst die aus der Rechnung), mit den Fehlern und dem Bericht, wie von der Seite einer Prüfung (höchstens 50 Berichte am Tag). Nicht gesendet: Rechnungen des E-Mail-Eingangs (der Absender bekommt ohnehin eine Antwort) und der Einreichungs-Links (der Lieferant sieht das Ergebnis sofort), Wiederholungen einer schon geprüften Rechnung, Rechnungen ohne Adresse des Verkäufers, Verkäufer, die unter „Verkäufer“ ausgenommen sind, und Prüfungen, die vor der Mail als erledigt markiert wurden (von Hand oder durch eine korrigierte Rechnung).",
		"settings.auto_on":           "Den Bericht jeder ungültigen Rechnung an ihren Verkäufer senden",
		"settings.auto_link":         "Einreichungs-Link für die korrigierte Rechnung anfügen (90 Tage gültig)",
		"settings.auto_reply_to":     "Antworten der Lieferanten gehen an (optional)",
		"settings.bad_auto_reply_to": "Die Adresse für Antworten der Lieferanten ist ungültig.",
		"automail.title":             "Automatische E-Mail an den Verkäufer",
		"automail.pending":           "wird gesendet",
		"automail.sent":              "gesendet",
		"automail.failed":            "fehlgeschlagen (drei Versuche)",
		"automail.no_address":        "nicht gesendet: die Rechnung nennt keine Adresse des Verkäufers",
		"automail.repeat":            "nicht gesendet: Wiederholung einer schon geprüften Rechnung",
		"automail.limit":             "nicht gesendet: die Tagesgrenze der Berichte war erreicht",
		"automail.unreadable":        "nicht gesendet: der Bericht war nicht lesbar",
		"automail.left_out":          "nicht gesendet: der Kontakt des Verkäufers nimmt ihn von den automatischen E-Mails aus",
	},
}

func init() {
	for lang, m := range autoMailTexts {
		for k, v := range m {
			if _, ok := texts[lang][k]; !ok {
				texts[lang][k] = v
			}
		}
	}
}
