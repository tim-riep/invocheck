// Package api is the public JSON API of the server, below the prefix of a
// tenant.
package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/batches"
	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/limits"
	"github.com/tim-riep/invocheck/server/metrics"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/profiles"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// Options configure the API.
type Options struct {
	Worker checker.Worker
	// Jobs records the checks (sync ones too) and runs the asynchronous
	// ones. Without it there is no jobs API and sync checks are not
	// recorded.
	Jobs *jobs.Manager
	// Callbacks, if set, allows callback jobs.
	Callbacks *callback.Deliverer
	// SyncTimeout bounds a synchronous check, waiting for a slot included.
	SyncTimeout time.Duration
	// Limits, if set, enforces the tenants' daily quota and checks at
	// once (the requests a minute and the upload size are its
	// Middleware's).
	Limits *limits.Guard
	// Batch are the limits of a batch upload (POST /batches); without
	// MaxFiles there is no batch API.
	Batch batches.Limits
	// Profiles, if set, serves the tenant's rule profile (GET and PUT
	// /profile, /profile/rules).
	Profiles profiles.Store
	// Shares and ShareURL, if both set, serve the share links of the
	// jobs' reports (/jobs/{id}/shares); ShareURL is the address of a
	// link with the token for the tenant of the slug.
	Shares   ShareStore
	ShareURL func(r *http.Request, slug, token string) string
	// SubmitLinks, if set with Shares and ShareURL, serves the tenant's
	// submission links (/submit-links); set only where their public
	// pages are served.
	SubmitLinks SubmitLinkStore
	// Notify and ReportMails, if both set, mail the jobs' reports by the
	// platform's SMTP server (/jobs/{id}/mail, /jobs/{id}/mails).
	Notify      *notify.Notifier
	ReportMails ReportMailStore
	// SellerContacts, if set, keeps the tenant's seller contacts
	// (/seller-contacts): the address of a seller for its report mails
	// (used with Notify and ReportMails) and the user responsible for it.
	SellerContacts SellerContactStore
	// Handled, if set, marks the jobs as handled (/jobs/{id}/handled).
	Handled HandledStore
	// Log gets the errors that are not answered (nil: slog.Default).
	Log *slog.Logger
}

// StatusClientClosed is the status of a request whose client left before
// its answer (nginx's 499): it is written for the log line and the
// metrics, not for the client.
const StatusClientClosed = httpx.StatusClientClosed

// internal answers err, an error of the server, with 500 and the message,
// and logs it at level ERROR as msg with the attributes. An error that is
// the cancellation of a request whose client has left (its context
// canceled a database query) is answered StatusClientClosed and logged at
// level INFO: nobody reads the answer, and it is no error of the server,
// though it was logged as one and counted among the 5xx answers (BN2).
func (o Options) internal(w http.ResponseWriter, r *http.Request, err error, msg, message string, attrs ...any) {
	attrs = append(attrs, "error", err.Error())
	if r.Context().Err() != nil && errors.Is(err, context.Canceled) {
		o.Log.Info(msg+": the client left", attrs...)
		httpx.Error(w, StatusClientClosed, "cancelled", "request cancelled")
		return
	}
	o.Log.Error(msg, attrs...)
	httpx.Error(w, http.StatusInternalServerError, "internal", message)
}

// admit admits a check of the tenant accepted at the time at
// (limits.Guard.AdmitAt) or answers 429 and returns nil.
func (o Options) admit(w http.ResponseWriter, r *http.Request, tenantID int64, slot bool, at time.Time) func(refund bool) {
	done, no, err := o.Limits.AdmitAt(r.Context(), tenantID, slot, at)
	if err != nil {
		o.internal(w, r, err, "tenant limits", "the check could not be admitted", "tenant_id", tenantID)
		return nil
	}
	if no != nil {
		httpx.AddLogAttrs(r.Context(), slog.String("refused", no.Code))
		w.Header().Set("Retry-After", limits.RetryAfter(no.Retry))
		httpx.Error(w, http.StatusTooManyRequests, no.Code, no.Message)
		return nil
	}
	return done
}

// Handler serves the API of one tenant; the tenant is in the context of
// the request and the path is below the tenant's prefix.
func Handler(o Options) http.Handler {
	if o.Log == nil {
		o.Log = slog.Default()
	}
	mux := http.NewServeMux()
	for _, rt := range o.routes() {
		mux.HandleFunc(rt.pattern, func(w http.ResponseWriter, r *http.Request) {
			// The pattern is the route label of the request metrics.
			metrics.SetRoute(r.Context(), rt.pattern)
			rt.fn(w, r)
		})
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, http.StatusNotFound, "not_found", "no such endpoint")
	})
	return mux
}

type route struct {
	pattern string
	fn      http.HandlerFunc
}

func (o Options) routes() []route {
	rs := []route{{"POST /api/v1/check", o.check}}
	if o.Profiles != nil {
		rs = append(rs,
			route{"GET /api/v1/profile", o.getProfile},
			route{"PUT /api/v1/profile", o.putProfile},
			route{"DELETE /api/v1/profile", o.deleteProfile},
			route{"GET /api/v1/profile/rules", o.getRules},
			route{"PUT /api/v1/profile/rules", o.putRules},
			route{"DELETE /api/v1/profile/rules", o.deleteRules},
		)
	}
	if o.Jobs != nil {
		rs = append(rs,
			route{"POST /api/v1/jobs", o.submit},
			route{"GET /api/v1/jobs", o.list},
			route{"GET /api/v1/sellers", o.sellers},
			route{"GET /api/v1/summary", o.summary},
			route{"GET /api/v1/jobs/{id}", o.job},
			route{"DELETE /api/v1/jobs/{id}", o.deleteJob},
			route{"GET /api/v1/jobs/{id}/report.html", o.jobFile(jobs.ReportHTMLFile)},
			route{"GET /api/v1/jobs/{id}/invoice.xml", o.jobFile(jobs.InvoiceFile)},
		)
		if o.Batch.MaxFiles > 0 {
			rs = append(rs,
				route{"POST /api/v1/batches", o.submitBatch},
				route{"GET /api/v1/batches", o.listBatches},
				route{"GET /api/v1/batches/{id}", o.batch},
				route{"DELETE /api/v1/batches/{id}", o.deleteBatch},
				route{"GET /api/v1/batches/{id}/summary.json", o.batchSummary("json")},
				route{"GET /api/v1/batches/{id}/results.csv", o.batchSummary("csv")},
				route{"GET /api/v1/batches/{id}/report.html", o.batchSummary("html")},
			)
		}
		if o.Handled != nil {
			rs = append(rs,
				route{"PUT /api/v1/jobs/{id}/handled", o.putHandled},
				route{"DELETE /api/v1/jobs/{id}/handled", o.deleteHandled},
				route{"PUT /api/v1/jobs/{id}/assignee", o.putAssignee},
				route{"DELETE /api/v1/jobs/{id}/assignee", o.deleteAssignee},
				route{"GET /api/v1/jobs/{id}/history", o.jobHistory},
				route{"GET /api/v1/jobs/{id}/comments", o.listComments},
				route{"POST /api/v1/jobs/{id}/comments", o.addComment},
				route{"DELETE /api/v1/jobs/{id}/comments/{comment}", o.deleteComment},
				route{"POST /api/v1/jobs/bulk", o.bulkJobs},
			)
		}
		if o.Shares != nil && o.ShareURL != nil {
			rs = append(rs,
				route{"POST /api/v1/jobs/{id}/shares", o.createShare},
				route{"GET /api/v1/jobs/{id}/shares", o.listShares},
				route{"DELETE /api/v1/jobs/{id}/shares/{share}", o.deleteShare},
			)
		}
		if o.SubmitLinks != nil && o.Shares != nil && o.ShareURL != nil {
			rs = append(rs,
				route{"POST /api/v1/submit-links", o.createSubmitLink},
				route{"GET /api/v1/submit-links", o.listSubmitLinks},
				route{"DELETE /api/v1/submit-links/{id}", o.deleteSubmitLink},
				route{"PATCH /api/v1/submit-links/{id}", o.patchSubmitLink},
			)
		}
		if o.Notify != nil && o.ReportMails != nil {
			rs = append(rs,
				route{"POST /api/v1/jobs/{id}/mail", o.mailJob},
				route{"GET /api/v1/jobs/{id}/mails", o.listMails},
				route{"GET /api/v1/auto-mail", o.getAutoMail},
				route{"PUT /api/v1/auto-mail", o.putAutoMail},
			)
		}
		if o.SellerContacts != nil {
			rs = append(rs,
				route{"GET /api/v1/seller-contacts", o.listSellerContacts},
				route{"PUT /api/v1/seller-contacts", o.putSellerContact},
				route{"POST /api/v1/seller-contacts/import", o.importSellerContacts},
				route{"DELETE /api/v1/seller-contacts/{id}", o.deleteSellerContact},
			)
		}
		if o.Callbacks != nil {
			rs = append(rs,
				route{"GET /api/v1/jobs/{id}/callback", o.jobCallback},
				route{"POST /api/v1/jobs/{id}/callback", o.redeliverJob},
				route{"POST /api/v1/callbacks/test", o.testCallback},
			)
			if o.Batch.MaxFiles > 0 {
				rs = append(rs,
					route{"GET /api/v1/batches/{id}/callback", o.batchCallback},
					route{"POST /api/v1/batches/{id}/callback", o.redeliverBatch},
				)
			}
		}
	}
	return rs
}

// Routes returns the patterns of the API with the options ("GET
// /api/v1/jobs/{id}"); the tenant isolation test walks them.
func Routes(o Options) []string {
	var ps []string
	for _, rt := range o.routes() {
		ps = append(ps, rt.pattern)
	}
	return ps
}

// CheckResponse is the JSON answer of a check: the report of the library
// with the id of the check and the explanation of the verdict. HTML holds
// the HTML report if it was asked for with html=1.
type CheckResponse = jobs.Result

// htmlCSP is the policy of the HTML report: it is self-contained, with
// inline styles and no scripts.
const htmlCSP = "default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func (o Options) check(w http.ResponseWriter, r *http.Request) {
	data, params, status, err := readInvoice(r)
	if err != nil {
		readError(w, status, err)
		return
	}
	lang := params("lang")
	if lang != "" && lang != "de" && lang != "en" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "lang: use de or en")
		return
	}
	asHTML := wantsHTML(r.Header.Get("Accept"))
	withHTML := asHTML
	if h := params("html"); h != "" {
		b, err := strconv.ParseBool(h)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "html: use 1 or 0")
			return
		}
		withHTML = withHTML || b
	}
	id := httpx.NewID()
	t := tenancy.FromContext(r.Context())
	if t != nil {
		httpx.AddLogAttrs(r.Context(), slog.String("tenant", t.Slug))
		if lang == "" {
			lang = t.Language
		}
	}
	httpx.AddLogAttrs(r.Context(), slog.String("job_id", id), slog.String("mode", "sync"))

	ctx, cancel := context.WithTimeout(r.Context(), o.SyncTimeout)
	defer cancel()
	creq := checker.Request{Data: data, Language: lang, HTML: withHTML, Mode: store.ModeSync, ID: id}
	var done func(refund bool)
	if t != nil {
		creq.TenantID = t.ID
		if done = o.admit(w, r, t.ID, true, o.Limits.Now()); done == nil {
			return
		}
	}
	rep, err := o.Worker.Check(ctx, creq)
	if done != nil {
		// A check the server could not do is not counted against the
		// tenant's quota; one that took too long is.
		done(err != nil && !errors.Is(err, context.DeadlineExceeded) && r.Context().Err() == nil)
	}
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded) && r.Context().Err() == nil:
			w.Header().Set("Retry-After", "60")
			httpx.Error(w, http.StatusServiceUnavailable, "sync_timeout",
				fmt.Sprintf("the check did not finish within %s; check large invoices asynchronously", o.SyncTimeout))
		case r.Context().Err() != nil:
			// The client is gone; nobody reads the answer.
			httpx.Error(w, StatusClientClosed, "cancelled", "request cancelled")
		case errors.Is(err, checker.ErrNoWorker):
			w.Header().Set("Retry-After", "30")
			httpx.Error(w, http.StatusServiceUnavailable, "no_worker", "no worker is available; try again later")
		default:
			// The cause is the gateway's to log: a worker's answer that
			// could not be read, or that it refused (413 for its own
			// http.max_body), reached no log at all, and the client
			// got 500 without a word anywhere why (BO2).
			o.Log.Error("sync check", "job_id", id, "error", err.Error())
			httpx.Error(w, http.StatusInternalServerError, "check_failed", "the check could not be done")
		}
		return
	}
	httpx.AddLogAttrs(r.Context(), slog.String("verdict", rep.Verdict.String()))
	if o.Jobs != nil && t != nil {
		// The check is done whatever happens to its record: a failure to
		// record it is logged, not answered.
		sub := jobs.Submission{TenantID: t.ID, TenantSlug: t.Slug, Data: data, Name: params("name"), HTML: withHTML}
		if _, err := o.Jobs.RecordSync(context.WithoutCancel(r.Context()), sub, id, rep); err != nil {
			o.Log.Error("recording a sync check", "tenant", t.Slug, "job_id", id, "error", err.Error())
		}
	}
	w.Header().Set("X-Invocheck-Id", id)
	w.Header().Set("X-Invocheck-Verdict", rep.Verdict.String())
	if asHTML {
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", htmlCSP)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		w.WriteHeader(http.StatusOK)
		w.Write(rep.HTML)
		return
	}
	resp := jobs.NewResult(id, rep)
	if withHTML {
		resp.HTML = string(rep.HTML)
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// readError answers the error of readInvoice.
func readError(w http.ResponseWriter, status int, err error) {
	code := map[int]string{
		http.StatusRequestEntityTooLarge: "too_large", http.StatusUnsupportedMediaType: "unsupported_media_type",
	}[status]
	if code == "" {
		code = "bad_request"
	}
	httpx.Error(w, status, code, err.Error())
}

// wantsHTML reports whether text/html is the first type of an Accept header
// that names one of text/html and application/json.
func wantsHTML(accept string) bool {
	for _, part := range strings.Split(accept, ",") {
		t, _, _ := strings.Cut(part, ";")
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "text/html", "application/xhtml+xml":
			return true
		case "application/json":
			return false
		}
	}
	return false
}

// readInvoice reads the invoice of a check request: the body as XML or a
// PDF with embedded XML (ZUGFeRD, Factur-X), or the
// part "invoice" of a multipart form. params returns a parameter from the
// query, else from the form. On an error, status is the HTTP status.
func readInvoice(r *http.Request) (data []byte, params func(string) string, status int, err error) {
	q := r.URL.Query()
	form := map[string]string{}
	params = func(k string) string {
		if v := q.Get(k); v != "" {
			return v
		}
		return form[k]
	}
	ct := r.Header.Get("Content-Type")
	mt, mp, perr := mime.ParseMediaType(ct)
	if ct == "" || perr != nil {
		return nil, params, http.StatusUnsupportedMediaType, errors.New("send the invoice as application/xml, application/pdf or multipart/form-data with a field invoice")
	}
	switch {
	case mt == "application/xml" || mt == "text/xml" || strings.HasSuffix(mt, "+xml") || mt == "application/pdf":
		data, err = io.ReadAll(r.Body)
	case mt == "multipart/form-data":
		if mp["boundary"] == "" {
			return nil, params, http.StatusBadRequest, errors.New("multipart/form-data without boundary")
		}
		data, err = readMultipart(r, form)
		if err == nil && data == nil {
			return nil, params, http.StatusBadRequest, errors.New("the form has no field invoice")
		}
	default:
		return nil, params, http.StatusUnsupportedMediaType, fmt.Errorf("content type %s: send the invoice as application/xml, application/pdf or multipart/form-data with a field invoice", mt)
	}
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return nil, params, http.StatusRequestEntityTooLarge, fmt.Errorf("the request is larger than %d bytes", mbe.Limit)
		}
		return nil, params, http.StatusBadRequest, fmt.Errorf("reading the request: %v", err)
	}
	if len(data) == 0 {
		return nil, params, http.StatusBadRequest, errors.New("the invoice is empty")
	}
	return data, params, 0, nil
}

// readMultipart reads the parts of a form: the file of "invoice", and the
// small fields lang and html into form, and the file name of "invoice"
// as form["name"]. Other parts are skipped.
func readMultipart(r *http.Request, form map[string]string) ([]byte, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	var data []byte
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			return data, nil
		}
		if err != nil {
			return nil, err
		}
		switch name := p.FormName(); name {
		case "invoice":
			if data != nil {
				return nil, errors.New("more than one field invoice")
			}
			if data, err = io.ReadAll(p); err != nil {
				return nil, err
			}
			form["name"] = p.FileName()
			if data == nil {
				data = []byte{}
			}
		case "lang", "html", "callback_url":
			limit := int64(16)
			if name == "callback_url" {
				limit = callback.MaxURL + 1 // longer is refused, not cut
			}
			b, err := io.ReadAll(io.LimitReader(p, limit))
			if err != nil {
				return nil, err
			}
			form[name] = strings.TrimSpace(string(b))
		default:
			if _, err := io.Copy(io.Discard, p); err != nil {
				return nil, err
			}
		}
	}
}
