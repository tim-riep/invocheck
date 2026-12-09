package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// Report mails: a check's result mailed with the HTML report attached to
// an address, usually the invoice's supplier, by the platform's SMTP
// server (notify.*), from the panel's job page or by the API.
const (
	// MaxMailNote is the most characters of the sender's own words.
	MaxMailNote = 2000
	// maxMailReport bounds the JSON report read for the mail, and the
	// HTML report attached.
	maxMailReport = 16 << 20
)

// ReportMailStore keeps the report mails (store.DB).
type ReportMailStore interface {
	AddReportMail(ctx context.Context, tenantID int64, jobID, id, to, by string) (*store.ReportMail, error)
	ReportMailFailed(ctx context.Context, tenantID int64, id, reason string) error
	ReportMails(ctx context.Context, tenantID int64, jobID string) ([]*store.ReportMail, error)
	AutoMailOf(ctx context.Context, tenantID int64, jobID string) (string, error)
	Tenant(ctx context.Context, id int64) (*store.Tenant, error)
	SetTenantAutoMail(ctx context.Context, tenantID int64, a *store.AutoMail) error
	AddAudit(ctx context.Context, e *store.AuditEvent) error
	CurrentTime() time.Time
}

// Errors of MailReport.
var (
	// ErrNotMailable: the job is not done, has no HTML report or is past
	// its expiry.
	ErrNotMailable = errors.New("the job's report cannot be mailed")
	// ErrMailFailed: the SMTP server did not take the mail; the mail is
	// recorded with the error.
	ErrMailFailed = errors.New("the mail could not be sent")
)

// MailRequest is what to mail: To one plain address, Language de or en,
// Note the sender's own words (MaxMailNote characters at most),
// ReplyTo where answers go ("" none).
type MailRequest struct {
	To       string `json:"to"`
	Language string `json:"language,omitempty"`
	Note     string `json:"message,omitempty"`
	ReplyTo  string `json:"reply_to,omitempty"`
	// SubmitLink asks for a new submission link in the mail, with which
	// the supplier checks and submits the corrected invoice
	// (MailSubmitLink makes it).
	SubmitLink bool `json:"submit_link,omitempty"`
	// SubmitURL and SubmitUntil are the submission link the text gives
	// ("" none) and its expiry.
	SubmitURL   string    `json:"-"`
	SubmitUntil time.Time `json:"-"`
	// TextOnly lets a done check without an HTML report (html=0) be
	// mailed without the attachment (the automatic mails).
	TextOnly bool `json:"-"`
	// Automatic marks the mail as sent by no person (Auto-Submitted).
	Automatic bool `json:"-"`
}

// MailSubmitLink makes a submission link of the tenant of slug for the
// mail of the job's report to req.To (named by the invoice's seller, else
// the address; valid SubmitDays) and sets it in req. The caller deletes
// the link when the mail is not sent.
func MailSubmitLink(r *http.Request, sl SubmitLinkStore, submitURL func(r *http.Request, slug, token string) string, slug string, j *store.Job, req *MailRequest, by string, now time.Time) (*store.SubmitLink, error) {
	name := strings.TrimSpace(j.Summary.Invoice.Seller)
	if !ValidSubmitLinkName(name) {
		name = req.To
		if utf8.RuneCountInString(name) > MaxSubmitLinkName {
			name = string([]rune(name)[:MaxSubmitLinkName])
		}
	}
	token, hash := store.NewSubmitToken()
	l, err := sl.CreateSubmitLink(r.Context(), j.TenantID, httpx.NewID(), name, hash, store.SubmitHint(token),
		now.Add(SubmitDays*24*time.Hour), by)
	if err != nil {
		return nil, err
	}
	req.SubmitURL, req.SubmitUntil = submitURL(r, slug, token), l.ExpiresAt
	return l, nil
}

// ValidMailAddress reports whether s is one plain e-mail address.
func ValidMailAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && len(s) <= 254 && !strings.ContainsAny(s, "<>\"\r\n")
}

// CleanMailNote cleans the sender's words: valid UTF-8, line breaks and
// tabs kept, other control characters dropped; ok is false past
// MaxMailNote characters.
func CleanMailNote(s string) (string, bool) {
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
	return s, utf8.RuneCountInString(s) <= MaxMailNote
}

// Mailable reports whether a job's report can be mailed: done with an
// HTML report and not past its expiry.
func Mailable(j *store.Job, now time.Time) bool { return Shareable(j, now) }

// MailLanguage is the language of a report's mail: the first of langs
// that is de or en, else en.
func MailLanguage(langs ...string) string {
	for _, l := range langs {
		if l == "de" || l == "en" {
			return l
		}
	}
	return "en"
}

// ReadReport reads the job's JSON report.
func ReadReport(ctx context.Context, jm *jobs.Manager, j *store.Job) (*invocheck.Report, error) {
	f, _, err := jm.Open(ctx, j, jobs.ReportFile)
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

// MailReport mails the job's report of the tenant (sender: the tenant's
// name) as req says and records it, made by by. The request must be
// valid (ValidMailAddress, CleanMailNote, MailLanguage). Errors:
// ErrNotMailable, store.ErrTooManyReportMails, store.ErrNotFound, and
// ErrMailFailed with the recorded mail.
func MailReport(ctx context.Context, n *notify.Notifier, jm *jobs.Manager, db ReportMailStore, sender string, j *store.Job, req MailRequest, by string) (*store.ReportMail, error) {
	now := db.CurrentTime()
	textOnly := req.TextOnly && j.State == store.StateDone && !j.HTML && j.ExpiresAt.After(now)
	if !Mailable(j, now) && !textOnly {
		return nil, ErrNotMailable
	}
	rep, err := ReadReport(ctx, jm, j)
	if err != nil {
		return nil, err
	}
	var html []byte
	if !textOnly {
		f, _, err := jm.Open(ctx, j, jobs.ReportHTMLFile)
		if err != nil {
			return nil, err
		}
		html, err = io.ReadAll(io.LimitReader(f, maxMailReport))
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	m, err := db.AddReportMail(ctx, j.TenantID, j.ID, httpx.NewID(), req.To, by)
	if err != nil {
		return nil, err
	}
	mail := notify.ReportOf(req.Language, sender, req.To, req.ReplyTo, req.Note, j, rep, html)
	if req.SubmitURL != "" {
		mail = notify.WithSubmitLink(mail, req.Language, req.SubmitURL, req.SubmitUntil)
	}
	mail.Automatic = req.Automatic
	err = n.SendReport(ctx, mail)
	if err != nil {
		reason := err.Error()
		if ferr := db.ReportMailFailed(context.WithoutCancel(ctx), j.TenantID, m.ID, reason); ferr != nil {
			return nil, ferr
		}
		m.Error = reason
		return m, fmt.Errorf("%w: %v", ErrMailFailed, err)
	}
	return m, nil
}

// ReportMailResponse is a mail of a job's report.
type ReportMailResponse struct {
	ID     string    `json:"id"`
	JobID  string    `json:"job_id"`
	To     string    `json:"to"`
	SentBy string    `json:"sent_by,omitempty"`
	SentAt time.Time `json:"sent_at"`
	// Error is why it could not be sent (absent: sent).
	Error string `json:"error,omitempty"`
}

// ReportMailListResponse lists the mails of a job's report.
type ReportMailListResponse struct {
	Mails []ReportMailResponse `json:"mails"`
}

func reportMailResponse(m *store.ReportMail) ReportMailResponse {
	return ReportMailResponse{ID: m.ID, JobID: m.JobID, To: m.To, SentBy: m.SentBy, SentAt: m.SentAt, Error: m.Error}
}

// mailJob is POST /jobs/{id}/mail.
func (o Options) mailJob(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	var req MailRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the body must be a JSON object with optionally to, language, message, reply_to and submit_link")
		return
	}
	req.To = store.NormalizeEmail(strings.TrimSpace(req.To))
	if req.To == "" && Mailable(j, o.ReportMails.CurrentTime()) {
		// Without to: the seller contact's address, else the invoice's.
		if req.To = o.sellerAddress(r.Context(), j); req.To == "" {
			httpx.Error(w, http.StatusBadRequest, "no_address", "to: the seller has no contact address and the invoice gives none; name one")
			return
		}
	}
	// A job that cannot be mailed yet is answered by MailReport below
	// (not_done, no_html), with or without to.
	if (req.To != "" || Mailable(j, o.ReportMails.CurrentTime())) && !ValidMailAddress(req.To) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "to: one e-mail address")
		return
	}
	if req.ReplyTo = store.NormalizeEmail(strings.TrimSpace(req.ReplyTo)); req.ReplyTo != "" && !ValidMailAddress(req.ReplyTo) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "reply_to: one e-mail address")
		return
	}
	if req.Language != "" && req.Language != "de" && req.Language != "en" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "language: de or en")
		return
	}
	var ok bool
	if req.Note, ok = CleanMailNote(req.Note); !ok {
		httpx.Error(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("message: at most %d characters", MaxMailNote))
		return
	}
	t := tenancy.FromContext(r.Context())
	req.Language = MailLanguage(req.Language, j.Language, t.Language)
	sender := t.Name
	if sender == "" {
		sender = t.Slug
	}
	by := shareActor(r)
	var link *store.SubmitLink
	if req.SubmitLink {
		if o.SubmitLinks == nil || o.ShareURL == nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "submit_link: this server has no submission links")
			return
		}
		// A job that cannot be mailed gets no link; MailReport answers
		// why (not done yet, or no HTML report).
		if Mailable(j, o.ReportMails.CurrentTime()) {
			var err error
			link, err = MailSubmitLink(r, o.SubmitLinks, SubmitURL(o.ShareURL), t.Slug, j, &req, by, o.ReportMails.CurrentTime())
			switch {
			case errors.Is(err, store.ErrTooManySubmitLinks):
				httpx.Error(w, http.StatusConflict, "too_many_links", "the tenant has too many submission links; delete those no longer used")
				return
			case err != nil:
				o.internal(w, r, err, "creating a submission link", "the submission link could not be created", "job_id", j.ID)
				return
			}
		}
	}
	m, err := MailReport(r.Context(), o.Notify, o.Jobs, o.ReportMails, sender, j, req, by)
	if link != nil {
		if err != nil {
			// The supplier never got the link.
			o.SubmitLinks.DeleteSubmitLink(context.WithoutCancel(r.Context()), t.ID, link.ID)
		} else {
			o.auditShare(r, t.ID, by, store.AuditSubmitLinkCreate, link.Name, "link="+link.ID+" expires="+link.ExpiresAt.Format(time.RFC3339)+" mail="+m.ID)
		}
	}
	switch {
	case errors.Is(err, ErrNotMailable):
		if j.State == store.StateQueued || j.State == store.StateRunning {
			w.Header().Set("Retry-After", "5")
			httpx.Error(w, http.StatusConflict, "not_done", "the job is not done yet")
			return
		}
		httpx.Error(w, http.StatusConflict, "no_html", "the job has no HTML report to mail (it failed, or html=0)")
		return
	case errors.Is(err, store.ErrTooManyReportMails):
		httpx.Error(w, http.StatusTooManyRequests, "too_many_mails",
			fmt.Sprintf("at most %d report mails a tenant in 24 hours and %d a job", store.MaxReportMailsPerDay, store.MaxReportMailsPerJob))
		return
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such job")
		return
	case errors.Is(err, ErrMailFailed):
		o.Log.Warn("api: mailing a report failed", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
		o.auditMail(r, j.TenantID, by, j.ID, "to="+req.To+" failed")
		httpx.JSON(w, http.StatusBadGateway, reportMailResponse(m))
		return
	case err != nil:
		o.internal(w, r, err, "mailing a report", "the report could not be mailed", "job_id", j.ID)
		return
	}
	detail := "to=" + req.To
	if link != nil {
		detail += " link=" + link.ID
	}
	o.auditMail(r, j.TenantID, by, j.ID, detail)
	httpx.JSON(w, http.StatusCreated, reportMailResponse(m))
}

// listMails is GET /jobs/{id}/mails.
func (o Options) listMails(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	ms, err := o.ReportMails.ReportMails(r.Context(), j.TenantID, j.ID)
	if err != nil {
		o.internal(w, r, err, "listing report mails", "the mails could not be read", "job_id", j.ID)
		return
	}
	resp := ReportMailListResponse{Mails: []ReportMailResponse{}}
	for _, m := range ms {
		resp.Mails = append(resp.Mails, reportMailResponse(m))
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// auditMail records a report mail in the tenant's audit log.
func (o Options) auditMail(r *http.Request, tenantID int64, actor, target, detail string) {
	e := &store.AuditEvent{TenantID: tenantID, Actor: actor, Action: store.AuditReportMail, Target: target, Detail: detail, IP: httpx.ClientAddr(r)}
	if err := o.ReportMails.AddAudit(context.WithoutCancel(r.Context()), e); err != nil {
		o.Log.Error("audit log", "action", store.AuditReportMail, "error", err.Error())
	}
}

// sellerAddress is where the report of the tenant's job goes when the
// request names no address: the tenant's seller contact's address, else
// the seller's address in the invoice ("" none, or the report cannot be
// read).
func (o Options) sellerAddress(ctx context.Context, j *store.Job) string {
	var c *store.SellerContact
	if o.contactsOn() {
		if got, err := o.SellerContacts.SellerContactOf(ctx, j.TenantID, j.Summary.Invoice.Seller); err == nil {
			c = got
		}
	}
	var invoice string
	if rep, err := ReadReport(ctx, o.Jobs, j); err == nil && rep.Document != nil && ValidMailAddress(rep.Document.SellerEmail) {
		invoice = store.NormalizeEmail(rep.Document.SellerEmail)
	}
	return store.SellerContactAddress(c, invoice)
}
