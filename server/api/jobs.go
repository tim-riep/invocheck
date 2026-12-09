package api

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// JobResponse is the JSON of a job. Report is the JSON report (as of
// POST /check) once the job is done, in GET /jobs/{id} only.
type JobResponse struct {
	ID         string            `json:"id"`
	Mode       string            `json:"mode"`
	Status     string            `json:"status"`
	URL        string            `json:"url"`
	Language   string            `json:"language,omitempty"`
	HTML       bool              `json:"html"`
	InputName  string            `json:"input_name,omitempty"`
	InputSize  int64             `json:"input_size"`
	Attempts   int               `json:"attempts"`
	CreatedAt  time.Time         `json:"created_at"`
	StartedAt  *time.Time        `json:"started_at,omitempty"`
	FinishedAt *time.Time        `json:"finished_at,omitempty"`
	ExpiresAt  time.Time         `json:"expires_at"`
	Verdict    string            `json:"verdict,omitempty"`
	Valid      *bool             `json:"valid,omitempty"`
	Format     string            `json:"format,omitempty"`
	EN16931    string            `json:"en16931,omitempty"`
	CIUS       string            `json:"cius,omitempty"`
	DurationMS *int64            `json:"duration_ms,omitempty"`
	Error      string            `json:"error,omitempty"`
	Links      map[string]string `json:"links,omitempty"`
	Callback   *CallbackState    `json:"callback,omitempty"`
	// Invoice is what the invoice says of itself, once it is checked.
	Invoice *InvoiceFacts `json:"invoice,omitempty"`
	// RepeatOf is the id of the tenant's first check of the same invoice
	// (seller identifier and invoice number), if that came before: this
	// check is a repeat.
	RepeatOf string `json:"repeat_of,omitempty"`
	// Origin is where the job came from: "mail" (an attachment of the
	// e-mail ingestion) or "link" (a submission link); empty for the API
	// and the panel.
	Origin string `json:"origin,omitempty"`
	// Forward is the forward of an invoice of a submission link to the
	// link's address, if it has one.
	Forward *ForwardState `json:"forward,omitempty"`
	// AutoMail is what became of the automatic report mail of the check
	// to the invoice's seller (store.AutoMailSent and so on), if the
	// tenant's automatic report mails handled it.
	AutoMail string `json:"auto_mail,omitempty"`
	// Handled is the mark of a user or API key that dealt with the
	// check; none for an open check.
	Handled *HandledState `json:"handled,omitempty"`
	// Assignee is the user of the tenant the check is assigned to; none
	// for a check that is nobody's.
	Assignee *AssigneeState `json:"assignee,omitempty"`
	// BatchID is the batch the job is a file of.
	BatchID string          `json:"batch_id,omitempty"`
	Report  json.RawMessage `json:"report,omitempty"`
}

// InvoiceFacts are facts of a checked invoice as read from it (the
// business terms of EN 16931 in brackets); a term the invoice lacks is
// left out. They are gone once the job expired.
type InvoiceFacts struct {
	Number    string `json:"number,omitempty"`     // BT-1
	IssueDate string `json:"issue_date,omitempty"` // BT-2
	TypeCode  string `json:"type_code,omitempty"`  // BT-3
	Currency  string `json:"currency,omitempty"`   // BT-5
	Seller    string `json:"seller,omitempty"`     // BT-27
	Buyer     string `json:"buyer,omitempty"`      // BT-44
	AmountDue string `json:"amount_due,omitempty"` // BT-115
}

// CallbackState is the delivery of a callback job, in GET /jobs/{id}.
type CallbackState struct {
	URL string `json:"url"`
	// State is waiting (the job has not ended), pending, delivered or
	// failed.
	State       string     `json:"state"`
	Attempts    int        `json:"attempts"`
	MaxAttempts int        `json:"max_attempts"`
	NextAt      *time.Time `json:"next_at,omitempty"`
	LastAt      *time.Time `json:"last_at,omitempty"`
	LastStatus  int        `json:"last_status,omitempty"`
	LastError   string     `json:"last_error,omitempty"`
	DoneAt      *time.Time `json:"done_at,omitempty"`
}

// ListResponse is a page of jobs; Next, if set, is the before= of the
// next page.
type ListResponse struct {
	Jobs []JobResponse `json:"jobs"`
	Next string        `json:"next,omitempty"`
}

func jobResponse(ctx context.Context, j *store.Job) JobResponse {
	return baseJobResponse(tenancy.Base(ctx), j)
}

// baseJobResponse is the JSON of the job of a tenant whose API is below
// base.
func baseJobResponse(base string, j *store.Job) JobResponse {
	self := base + "/api/v1/jobs/" + j.ID
	r := JobResponse{
		ID: j.ID, Mode: j.Mode, Status: j.State, URL: self, Language: j.Language, HTML: j.HTML,
		InputName: j.InputName, InputSize: j.InputSize, Attempts: j.Attempts, CreatedAt: j.CreatedAt,
		StartedAt: j.StartedAt, FinishedAt: j.FinishedAt, ExpiresAt: j.ExpiresAt, Verdict: j.Summary.Verdict,
		Valid: j.Summary.Valid, Format: j.Summary.Format, EN16931: j.Summary.EN16931, CIUS: j.Summary.CIUS,
		Error: j.Error, BatchID: j.BatchID, RepeatOf: j.RepeatOf, Origin: j.Origin, Handled: handledState(j.Handled),
		Assignee: assigneeState(j.Assignee),
	}
	if d := j.Summary.Duration; d != nil {
		ms := d.Milliseconds()
		r.DurationMS = &ms
	}
	if v := j.Summary.Invoice; !v.IsZero() && j.State != store.StateExpired {
		r.Invoice = &InvoiceFacts{Number: v.Number, IssueDate: v.Date, TypeCode: v.Type, Currency: v.Currency,
			Seller: v.Seller, Buyer: v.Buyer, AmountDue: v.Amount}
	}
	if j.State != store.StateExpired {
		r.Links = map[string]string{"invoice_xml": self + "/invoice.xml"}
		if j.State == store.StateDone && j.HTML {
			r.Links["report_html"] = self + "/report.html"
		}
	}
	if j.Summary.Key != "" {
		if r.Links == nil {
			r.Links = map[string]string{}
		}
		r.Links["same_invoice"] = base + "/api/v1/jobs?same_as=" + j.ID
		if j.RepeatOf != "" {
			r.Links["first_check"] = base + "/api/v1/jobs/" + j.RepeatOf
		}
	}
	return r
}

// submit is POST /jobs: the invoice is queued and the answer is 202.
func (o Options) submit(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	data, params, status, err := readInvoice(r)
	if err != nil {
		readError(w, status, err)
		return
	}
	cb := params("callback_url")
	if cb == "" {
		cb = r.Header.Get("X-Callback-Url")
	}
	if cb != "" && !o.checkCallback(w, r, t.ID, t.Slug, cb) {
		return
	}
	lang := params("lang")
	switch lang {
	case "":
		lang = t.Language
	case "de", "en":
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "lang: use de or en")
		return
	}
	withHTML := true
	if h := params("html"); h != "" {
		if withHTML, err = strconv.ParseBool(h); err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "html: use 1 or 0")
			return
		}
	}
	// A full queue refuses the job before it is counted: a tenant that
	// keeps sending to its full share costs no count and refund, and no
	// job of another request is refused for the quota by a count taken
	// back a moment later. Submit checks again.
	if queueFull(w, o.Jobs.Room(t.ID)) {
		return
	}
	// The quota counts the job now; its check slot is the runner's.
	// The job is created with the time it was counted at (none without
	// limits), so a refund takes the count back from that day.
	accepted := o.Limits.Now()
	done := o.admit(w, r, t.ID, false, accepted)
	if done == nil {
		return
	}
	j, err := o.Jobs.Submit(r.Context(), jobs.Submission{
		TenantID: t.ID, TenantSlug: t.Slug, Data: data, Name: params("name"), Language: lang, HTML: withHTML,
		CallbackURL: cb, Accepted: accepted,
	})
	done(err != nil)
	if queueFull(w, err) {
		return
	}
	if err != nil {
		o.internal(w, r, err, "submitting a job", "the job could not be stored", "tenant", t.Slug)
		return
	}
	httpx.AddLogAttrs(r.Context(), slog.String("tenant", t.Slug), slog.String("job_id", j.ID), slog.String("mode", j.Mode))
	resp := jobResponse(r.Context(), j)
	w.Header().Set("Location", resp.URL)
	httpx.JSON(w, http.StatusAccepted, struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		URL    string `json:"url"`
	}{j.ID, j.State, resp.URL})
}

// checkCallback checks the callback URL of a submission, or answers why
// it cannot be used and returns false.
func (o Options) checkCallback(w http.ResponseWriter, r *http.Request, tenantID int64, slug, cb string) bool {
	if o.Callbacks == nil {
		httpx.Error(w, http.StatusNotImplemented, "not_implemented", "callback jobs are not available; poll the job")
		return false
	}
	err := o.Callbacks.CheckSubmission(r.Context(), tenantID, cb)
	switch {
	case errors.Is(err, callback.ErrNoSecret):
		httpx.Error(w, http.StatusBadRequest, "no_callback_secret", "the tenant has no callback secret; set one before using callback_url")
	case errors.Is(err, callback.ErrURL):
		httpx.Error(w, http.StatusBadRequest, "bad_callback_url", err.Error())
	case err != nil:
		o.internal(w, r, err, "checking a callback URL", "the callback could not be checked", "tenant", slug)
	default:
		return true
	}
	return false
}

// queueFull answers 429 if err is jobs.ErrQueueFull or
// jobs.ErrTenantQueueFull, and reports whether it did.
func queueFull(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, jobs.ErrQueueFull):
		w.Header().Set("Retry-After", "30")
		httpx.Error(w, http.StatusTooManyRequests, "queue_full", "too many jobs are waiting; try again later")
	case errors.Is(err, jobs.ErrTenantQueueFull):
		w.Header().Set("Retry-After", "30")
		httpx.Error(w, http.StatusTooManyRequests, "tenant_queue_full", "too many of your jobs are waiting; try again later")
	default:
		return false
	}
	return true
}

// getJob finds the job of the path for the tenant and answers 404 or 410
// if it cannot be served.
func (o Options) getJob(w http.ResponseWriter, r *http.Request) *store.Job {
	t := tenancy.FromContext(r.Context())
	j, err := o.Jobs.Get(r.Context(), t.ID, r.PathValue("id"))
	switch {
	case err == nil:
		httpx.AddLogAttrs(r.Context(), slog.String("tenant", t.Slug), slog.String("job_id", j.ID))
		return j
	case errors.Is(err, jobs.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such job")
	case errors.Is(err, jobs.ErrExpired):
		httpx.Error(w, http.StatusGone, "expired", "the job has expired and its files are deleted")
	default:
		o.internal(w, r, err, "reading a job", "the job could not be read", "tenant", t.Slug)
	}
	return nil
}

// job is GET /jobs/{id}.
func (o Options) job(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	resp := jobResponse(r.Context(), j)
	if j.Mode == store.ModeCallback && o.Callbacks != nil {
		x, err := o.Callbacks.Delivery(r.Context(), j.TenantID, j.ID)
		resp.Callback = o.callbackState(j.CallbackURL, x)
		if err != nil && !errors.Is(err, store.ErrNotFound) && r.Context().Err() == nil {
			o.Log.Error("reading a callback delivery", "job_id", j.ID, "error", err.Error())
		}
	}
	if j.Origin == store.OriginLink && o.SubmitLinks != nil {
		fw, err := o.SubmitLinks.SubmitForwardOf(r.Context(), j.TenantID, j.ID)
		if err == nil {
			resp.Forward = forwardState(fw)
		} else if !errors.Is(err, store.ErrNotFound) && r.Context().Err() == nil {
			o.Log.Error("reading a forward", "job_id", j.ID, "error", err.Error())
		}
	}
	if o.ReportMails != nil {
		a, err := o.ReportMails.AutoMailOf(r.Context(), j.TenantID, j.ID)
		if err == nil {
			resp.AutoMail = a
		} else if !errors.Is(err, store.ErrNotFound) && r.Context().Err() == nil {
			o.Log.Error("reading an automatic mail", "job_id", j.ID, "error", err.Error())
		}
	}
	if j.State == store.StateDone {
		f, _, err := o.Jobs.Open(r.Context(), j, jobs.ReportFile)
		if err == nil {
			resp.Report, err = io.ReadAll(f)
			f.Close()
		}
		if errors.Is(err, os.ErrNotExist) {
			// The row without its files: a restore of main.db brings
			// back the rows of jobs whose files have left the buffer
			// since. Gone, as an expired job is, not a server error.
			httpx.Error(w, http.StatusGone, "expired", "the job's files are deleted")
			return
		}
		if err != nil {
			o.internal(w, r, err, "reading a report", "the report could not be read", "job_id", j.ID)
			return
		}
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// jobFile serves a file of the buffer: the input or the HTML report.
func (o Options) jobFile(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		j := o.getJob(w, r)
		if j == nil {
			return
		}
		if name == jobs.ReportHTMLFile {
			switch {
			case j.State == store.StateQueued || j.State == store.StateRunning:
				w.Header().Set("Retry-After", "5")
				httpx.Error(w, http.StatusConflict, "not_done", "the job is not done yet")
				return
			case j.State != store.StateDone || !j.HTML:
				httpx.Error(w, http.StatusNotFound, "no_html", "the job has no HTML report (it failed, or html=0)")
				return
			}
		}
		f, size, err := o.Jobs.Open(r.Context(), j, name)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				// As for GET /jobs/{id}: the row of a restore whose
				// files left the buffer since.
				httpx.Error(w, http.StatusGone, "expired", "the job's files are deleted")
				return
			}
			o.internal(w, r, err, "opening a job file", "the file could not be read", "job_id", j.ID)
			return
		}
		defer f.Close()
		var body io.Reader = f
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "private, no-store")
		if name == jobs.ReportHTMLFile {
			h.Set("Content-Type", "text/html; charset=utf-8")
			h.Set("Content-Security-Policy", htmlCSP)
		} else {
			// The input is the client's own data; it is downloaded, never
			// rendered in the server's origin.
			ct, ext := "application/xml", ".xml"
			// The first KiB tells, read ahead and chained: the buffer
			// may be a provider that does not seek.
			br := bufio.NewReaderSize(f, 1024)
			if head, _ := br.Peek(1024); invocheck.IsPDF(head) {
				ct, ext = "application/pdf", ".pdf"
			}
			body = br
			h.Set("Content-Type", ct)
			h.Set("Content-Disposition", `attachment; filename="`+j.ID+ext+`"`)
			h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		}
		if size >= 0 {
			h.Set("Content-Length", strconv.FormatInt(size, 10))
		}
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			io.Copy(w, body)
		}
	}
}

// deleteJob is DELETE /jobs/{id}: 204, also for an expired job.
func (o Options) deleteJob(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	err := o.Jobs.Delete(r.Context(), t.ID, r.PathValue("id"))
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, jobs.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such job")
	default:
		o.internal(w, r, err, "deleting a job", "the job could not be deleted", "tenant", t.Slug)
	}
}

const (
	defaultPage = 50
	maxPage     = 200
	// maxQuery is the longest search (q) of the list.
	maxQuery = 200
)

// list is GET /jobs?limit=&before=&mode=&state=&verdict=&q=&seller=&repeat=&origin=&same_as=&handled=&assignee=.
func (o Options) list(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	q := r.URL.Query()
	f := store.JobFilter{Mode: q.Get("mode"), State: q.Get("state"), Verdict: q.Get("verdict"), Query: q.Get("q"),
		Seller: q.Get("seller"), SameAs: q.Get("same_as"), Before: q.Get("before"), Limit: defaultPage}
	switch q.Get("repeat") {
	case "":
	case "true":
		f.Repeat = store.RepeatOnly
	case "false":
		f.Repeat = store.RepeatNone
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "repeat: use true or false")
		return
	}
	switch q.Get("handled") {
	case "":
	case "true":
		f.Handled = store.HandledOnly
	case "false":
		f.Handled = store.HandledNone
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "handled: use true or false")
		return
	}
	switch a := q.Get("assignee"); {
	case a == "", a == store.AssigneeNone, a == store.AssigneeAny:
		f.Assignee = a
	case store.ValidEmail(store.NormalizeEmail(a)):
		f.Assignee = store.NormalizeEmail(a)
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "assignee: use none, any or a user's e-mail address")
		return
	}
	switch o := q.Get("origin"); o {
	case "", store.OriginDirect, store.OriginMail, store.OriginLink:
		f.Origin = o
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "origin: use direct, mail or link")
		return
	}
	if len(f.SameAs) > maxQuery {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "same_as: at most "+strconv.Itoa(maxQuery)+" bytes")
		return
	}
	if len(f.Query) > maxQuery {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "q: at most "+strconv.Itoa(maxQuery)+" bytes")
		return
	}
	if len(f.Seller) > maxQuery {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "seller: at most "+strconv.Itoa(maxQuery)+" bytes")
		return
	}
	if s := q.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > maxPage {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "limit: use 1 to "+strconv.Itoa(maxPage))
			return
		}
		f.Limit = n
	}
	switch f.Mode {
	case "", store.ModeSync, store.ModePoll, store.ModeCallback:
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "mode: use sync, poll or callback")
		return
	}
	switch f.State {
	case "", store.StateQueued, store.StateRunning, store.StateDone, store.StateFailed, store.StateExpired:
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "state: use queued, running, done, failed or expired")
		return
	}
	switch f.Verdict {
	case "", "valid", "invalid", "reject", "unchecked", store.VerdictProblem:
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_request", "verdict: use valid, invalid, reject, unchecked or problem")
		return
	}
	// One more than the page tells whether there is a next page.
	f.Limit++
	js, err := o.Jobs.List(r.Context(), t.ID, f)
	if errors.Is(err, jobs.ErrNotFound) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "before: no such job")
		return
	}
	if err != nil {
		o.internal(w, r, err, "listing jobs", "the jobs could not be listed", "tenant", t.Slug)
		return
	}
	resp := ListResponse{Jobs: []JobResponse{}}
	for i, j := range js {
		if i == f.Limit-1 {
			resp.Next = store.JobCursor(js[i-1])
			break
		}
		resp.Jobs = append(resp.Jobs, jobResponse(r.Context(), j))
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// CallbackBody returns the body of the deliveries: the JSON of GET
// /jobs/{id} without the callback state, with the report of a job that is
// done. base gives the prefix of a tenant's API.
func CallbackBody(jm *jobs.Manager, base func(slug string) string) callback.BodyFunc {
	return func(ctx context.Context, j *store.Job) ([]byte, error) {
		resp := baseJobResponse(base(j.TenantSlug), j)
		if j.State == store.StateDone {
			f, _, err := jm.Open(ctx, j, jobs.ReportFile)
			if err != nil {
				return nil, err
			}
			defer f.Close()
			if resp.Report, err = io.ReadAll(f); err != nil {
				return nil, err
			}
		}
		return json.Marshal(resp)
	}
}
