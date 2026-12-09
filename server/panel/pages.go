package panel

import (
	"bufio"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/batches"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/limits"
	"github.com/tim-riep/invocheck/server/store"
)

// Verdicts in the order the dashboard shows them.
var verdicts = []string{"valid", "invalid", "reject", "unchecked"}

// jobVerdicts are the verdicts of the job list's filter: those and
// both invalid and rejected (store.VerdictProblem).
var jobVerdicts = append(verdicts[:len(verdicts):len(verdicts)], store.VerdictProblem)

func (p *Panel) dashboard(w http.ResponseWriter, r *http.Request, rq *request) {
	js, err := p.o.Jobs.List(r.Context(), rq.tenant.ID, store.JobFilter{Limit: 10})
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	counts, err := p.o.DB.JobCounts(r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	// Each count links to the job list filtered to it; the verdicts
	// are of the finished checks still kept.
	type count struct {
		Key   string
		N     int
		Query template.URL
	}
	var cs []count
	for _, s := range []string{store.StateQueued, store.StateRunning, store.StateDone, store.StateFailed} {
		cs = append(cs, count{"state." + s, counts[s], template.URL("state=" + s)})
	}
	var vs []count
	for k, n := range counts {
		if v, ok := strings.CutPrefix(k, "verdict:"); ok {
			vs = append(vs, count{v, n, template.URL(url.Values{"state": {store.StateDone}, "verdict": {v}}.Encode())})
		}
	}
	order := func(s string) int {
		for i, v := range verdicts {
			if v == s {
				return i
			}
		}
		return len(verdicts)
	}
	for i := 1; i < len(vs); i++ { // a few entries: insertion sort
		for j := i; j > 0 && order(vs[j].Key) < order(vs[j-1].Key); j-- {
			vs[j], vs[j-1] = vs[j-1], vs[j]
		}
	}
	usage, err := p.usage(r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	v := p.view(rq, "dashboard")
	data := map[string]any{"Jobs": js, "States": cs, "Verdicts": vs, "Usage": usage}
	v.Data = data
	// Callbacks that failed for good, to deliver again; the overview
	// does without the note if they cannot be counted.
	if n, err := p.o.DB.FailedDeliveries(r.Context(), rq.tenant.ID); err != nil {
		p.o.Log.Warn("tenant overview callbacks", "error", err.Error())
	} else {
		data["FailedCallbacks"] = n
	}
	// The sellers whose invoices failed most, as on the Sellers page.
	if ss, _, err := p.o.DB.Sellers(r.Context(), rq.tenant.ID, store.SellerFilter{Limit: 3}); err != nil {
		p.o.Log.Warn("tenant overview sellers", "error", err.Error())
	} else {
		var worst []store.Seller
		for _, s := range ss {
			if s.Problems() > 0 {
				worst = append(worst, s)
			}
		}
		data["Sellers"] = worst
	}
	if p.o.Stats != nil {
		// The last two weeks, all modes together; the overview does
		// without it if the measurement cannot be read.
		if c, err := recentChart(r.Context(), p.o.Stats, v, rq.tenant.ID, time.Now()); err != nil {
			p.o.Log.Warn("tenant overview statistics", "error", err.Error())
		} else {
			data["Charts"] = []barChart{c}
		}
	}
	p.render(w, http.StatusOK, "dashboard", v)
}

func (p *Panel) uploadPage(w http.ResponseWriter, r *http.Request, rq *request) {
	v := p.view(rq, "upload")
	p.render(w, http.StatusOK, "upload", v)
}

// upload checks the uploaded invoice synchronously, records it as a sync
// job with its HTML report, and shows the job.
func (p *Panel) upload(w http.ResponseWriter, r *http.Request, rq *request) {
	again := func(status int, key string) {
		v := p.view(rq, "upload")
		v.Error = v.T(key)
		p.render(w, status, "upload", v)
	}
	f, fh, err := r.FormFile("invoice")
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			again(http.StatusRequestEntityTooLarge, "upload.too_large")
			return
		}
		again(http.StatusBadRequest, "upload.no_file")
		return
	}
	data, err := io.ReadAll(f)
	f.Close()
	if err != nil || len(data) == 0 {
		again(http.StatusBadRequest, "upload.no_file")
		return
	}
	lang := r.FormValue("lang")
	if lang != "de" && lang != "en" {
		lang = rq.tenant.Language
	}
	if max := p.o.Limits.Limits(rq.tenant.ID).MaxUpload; max > 0 && int64(len(data)) > max {
		again(http.StatusRequestEntityTooLarge, "upload.too_large")
		return
	}
	accepted := p.o.Limits.Now()
	done, no, err := p.o.Limits.AdmitAt(r.Context(), rq.tenant.ID, true, accepted)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if no != nil {
		w.Header().Set("Retry-After", limits.RetryAfter(no.Retry))
		again(http.StatusTooManyRequests, "upload."+no.Code)
		return
	}
	id := httpx.NewID()
	ctx, cancel := context.WithTimeout(r.Context(), p.o.SyncTimeout)
	defer cancel()
	rep, err := p.o.Worker.Check(ctx, checker.Request{Data: data, Language: lang, HTML: true, TenantID: rq.tenant.ID, Mode: store.ModeSync, ID: id})
	done(err != nil && !errors.Is(err, context.DeadlineExceeded) && r.Context().Err() == nil)
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			again(http.StatusServiceUnavailable, "upload.timeout")
			return
		case errors.Is(err, checker.ErrNoWorker):
			// The gateway's workers are all down or busy: as the API's
			// 503 no_worker, not an internal error.
			w.Header().Set("Retry-After", "30")
			again(http.StatusServiceUnavailable, "upload.no_worker")
			return
		}
		p.internal(w, rq, err)
		return
	}
	sub := jobs.Submission{TenantID: rq.tenant.ID, TenantSlug: rq.tenant.Slug, Data: data, Name: fh.Filename, HTML: true}
	if _, err := p.o.Jobs.RecordSync(context.WithoutCancel(r.Context()), sub, id, rep); err != nil {
		// The user gets an error, not the report (the panel shows a
		// check by its record): the check is taken back from the daily
		// quota, as one the server could not do. The API answers the
		// report and keeps the count.
		p.o.Limits.RefundJob(r.Context(), rq.tenant.ID, accepted)
		p.internal(w, rq, err)
		return
	}
	http.Redirect(w, r, rq.base+"/jobs/"+id, http.StatusSeeOther)
}

// jobFilter reads the filters of the job list from q; an unknown value
// is no filter, and a search longer than the API allows is cut, not
// refused.
func jobFilter(q url.Values) store.JobFilter {
	pick := func(key string, allowed []string) string {
		if v := q.Get(key); slices.Contains(allowed, v) {
			return v
		}
		return ""
	}
	f := store.JobFilter{Mode: pick("mode", jobModes), State: pick("state", jobStates), Verdict: pick("verdict", jobVerdicts)}
	f.Query = strings.TrimSpace(q.Get("q"))
	if len(f.Query) > maxQuery {
		f.Query = strings.ToValidUTF8(f.Query[:maxQuery], "")
	}
	f.Seller = q.Get("seller") // exact, as the sellers page links it
	f.Repeat = pick("repeat", []string{store.RepeatOnly, store.RepeatNone})
	f.Origin = pick("origin", jobOrigins)
	f.Handled = pick("handled", []string{store.HandledOnly, store.HandledNone})
	if s := q.Get("same_as"); len(s) <= maxQuery {
		f.SameAs = s
	}
	switch a := q.Get("assignee"); {
	case a == assigneeMe, a == store.AssigneeNone, a == store.AssigneeAny:
		f.Assignee = a
	case store.ValidEmail(store.NormalizeEmail(a)):
		f.Assignee = store.NormalizeEmail(a)
	}
	return f
}

// assigneeMe is the value of the filter assignee for the checks of the
// user of the session.
const assigneeMe = "me"

// listFilter is f as the store reads it: assigneeMe becomes the user's
// address.
func listFilter(rq *request, f store.JobFilter) store.JobFilter {
	if f.Assignee == assigneeMe {
		f.Assignee = rq.session.User.Email
	}
	return f
}

// filterQuery is the query string of f's filters, without the page.
func filterQuery(f store.JobFilter) url.Values {
	v := url.Values{}
	for k, s := range map[string]string{"mode": f.Mode, "state": f.State, "verdict": f.Verdict, "q": f.Query, "seller": f.Seller,
		"repeat": f.Repeat, "origin": f.Origin, "same_as": f.SameAs, "handled": f.Handled, "assignee": f.Assignee} {
		if s != "" {
			v.Set(k, s)
		}
	}
	return v
}

func (p *Panel) jobsPage(w http.ResponseWriter, r *http.Request, rq *request) {
	const page = 50
	q := r.URL.Query()
	f := jobFilter(q)
	f.Before, f.Limit = q.Get("before"), page+1
	js, err := p.o.Jobs.List(r.Context(), rq.tenant.ID, listFilter(rq, f))
	if err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	var next template.URL // a query encoded here, not escaped again
	if len(js) > page {
		js = js[:page]
		nq := filterQuery(f)
		nq.Set("before", store.JobCursor(js[page-1]))
		next = template.URL(nq.Encode())
	}
	// The TTL the jobs get, with the administrator's cap.
	ttl, err := p.o.Jobs.TTL(r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	users, err := p.assignable(rq)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	// The list's own address, for the bulk form to come back to and for
	// ticking all its checks.
	back := filterQuery(f)
	if f.Before != "" {
		back.Set("before", f.Before)
	}
	selectAll := url.Values{"select": {"all"}}
	for k, vs := range back {
		selectAll[k] = vs
	}
	v := p.view(rq, "jobs")
	v.Data = map[string]any{"Jobs": js, "Next": next, "TTL": formatTTL(ttl), "Filter": f,
		"CSV":   template.URL(filterQuery(f).Encode()),
		"Modes": jobModes, "States": jobStates, "Verdicts": jobVerdicts,
		"Repeats": []string{store.RepeatOnly, store.RepeatNone}, "Origins": jobOrigins,
		"Handled": []string{store.HandledNone, store.HandledOnly}, "Users": users,
		"Assignees": []string{assigneeMe, store.AssigneeNone, store.AssigneeAny},
		"Filtered":  f.Mode != "" || f.State != "" || f.Verdict != "" || f.Query != "" || f.Seller != "" || f.Repeat != "" || f.Origin != "" || f.SameAs != "" || f.Handled != "" || f.Assignee != "",
		"Bulk":      true, "BulkActions": api.BulkActions, "MaxBulk": api.MaxBulk, "Selected": q.Get("select") == "all",
		"Back": back.Encode(), "BackURL": template.URL(back.Encode()), "SelectAll": template.URL(selectAll.Encode())}
	bulkMessage(v, q)
	p.render(w, http.StatusOK, "jobs", v)
}

// maxSameInvoice is the most checks of one invoice a job's page counts.
const maxSameInvoice = 100

// maxQuery is the longest search of the job list.
const maxQuery = 200

// maxExport is the most jobs the CSV of the job list holds, newest
// first.
const maxExport = 10000

// jobsCSV is the job list with its filters as a CSV file, a line per
// check with the facts of its invoice, newest first, at most maxExport.
func (p *Panel) jobsCSV(w http.ResponseWriter, r *http.Request, rq *request) {
	f := jobFilter(r.URL.Query())
	const page = 500
	var all []*store.Job
	for len(all) < maxExport {
		f.Limit = min(page, maxExport-len(all))
		js, err := p.o.Jobs.List(r.Context(), rq.tenant.ID, listFilter(rq, f))
		if err != nil {
			p.notFoundOr(w, rq, err)
			return
		}
		all = append(all, js...)
		if len(js) < f.Limit {
			break
		}
		f.Before = store.JobCursor(js[len(js)-1])
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Security-Policy", downloadCSP)
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Disposition", `attachment; filename="invocheck-checks-`+rq.tenant.Slug+`.csv"`)
	cw := csv.NewWriter(w)
	cw.Write([]string{"created_at", "job_id", "file", "mode", "state", "verdict", "format", "cius", "invoice_number",
		"issue_date", "type_code", "currency", "seller", "buyer", "amount_due", "kept_until", "repeat_of", "assigned_to",
		"handled_at", "handled_by", "handled_note"})
	for _, j := range all {
		v := j.Summary.Invoice
		var handledAt, handledBy, handledNote string
		if h := j.Handled; h != nil {
			handledAt, handledBy, handledNote = h.At.Format(time.RFC3339), csvSafe(h.By), csvSafe(h.Note)
		}
		var assigned string
		if a := j.Assignee; a != nil {
			assigned = csvSafe(a.Email)
		}
		cw.Write([]string{j.CreatedAt.Format(time.RFC3339), j.ID, csvSafe(j.InputName), j.MeasureMode(), j.State,
			j.Summary.Verdict, j.Summary.Format, csvSafe(j.Summary.CIUS), csvSafe(v.Number), csvSafe(v.Date), csvSafe(v.Type),
			csvSafe(v.Currency), csvSafe(v.Seller), csvSafe(v.Buyer), batches.AmountCSV(v.Amount), j.ExpiresAt.Format(time.RFC3339), j.RepeatOf, assigned,
			handledAt, handledBy, handledNote})
	}
	cw.Flush()
}

// The values of the job list's filters.
var (
	jobModes = []string{store.ModeSync, store.ModePoll, store.ModeCallback}
	// jobOrigins are where a job came from, for the filter.
	jobOrigins = []string{store.OriginDirect, store.OriginMail, store.OriginLink}
	jobStates  = []string{store.StateQueued, store.StateRunning, store.StateDone, store.StateFailed, store.StateExpired}
)

// job returns the tenant's job of the path; on an error it has answered.
func (p *Panel) job(w http.ResponseWriter, r *http.Request, rq *request) (*store.Job, bool) {
	j, err := p.o.Jobs.Get(r.Context(), rq.tenant.ID, r.PathValue("id"))
	if errors.Is(err, jobs.ErrExpired) {
		p.fail(w, rq, http.StatusGone, "error.expired")
		return nil, false
	}
	if err != nil {
		p.notFoundOr(w, rq, err)
		return nil, false
	}
	return j, true
}

func (p *Panel) jobPage(w http.ResponseWriter, r *http.Request, rq *request) {
	j, ok := p.job(w, r, rq)
	if !ok {
		return
	}
	p.jobView(w, rq, j, "", "")
}

// jobView renders the page of the job, with a flash and a new share
// link shown once.
func (p *Panel) jobView(w http.ResponseWriter, rq *request, j *store.Job, flash, link string) {
	p.jobViewAt(w, rq, j, http.StatusOK, flash, "", link)
}

// jobViewAt renders the page of the job with the status, a flash or an
// error, and a new share link shown once.
func (p *Panel) jobViewAt(w http.ResponseWriter, rq *request, j *store.Job, status int, flash, errText, link string) {
	r := rq.r
	v := p.view(rq, "jobs")
	v.Title = v.T("job.title")
	v.Data = j
	v.Flash, v.Error, v.Secret = flash, errText, link
	if j.Mode == store.ModeCallback {
		x, err := p.o.DB.Delivery(r.Context(), rq.tenant.ID, j.ID)
		v.Callback = p.delivery(rq, j.CallbackURL, x, err, rq.base+"/jobs/"+j.ID+"/callback")
	}
	s, err := p.shares(rq, j)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	v.Shares = s
	if v.ReportMail, err = p.reportMails(rq, j); err != nil {
		p.internal(w, rq, err)
		return
	}
	if j.Origin == store.OriginLink {
		if v.Forward, err = p.o.DB.SubmitForwardOf(r.Context(), rq.tenant.ID, j.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
			p.internal(w, rq, err)
			return
		}
	}
	if j.Summary.Key != "" {
		same, err := p.o.Jobs.List(r.Context(), rq.tenant.ID, store.JobFilter{SameAs: j.ID, Limit: maxSameInvoice})
		if err != nil {
			p.internal(w, rq, err)
			return
		}
		v.SameInvoice = len(same)
	}
	if v.Assignable, err = p.assignable(rq); err != nil {
		p.internal(w, rq, err)
		return
	}
	if v.History, err = p.o.DB.JobHistory(r.Context(), rq.tenant.ID, j); err != nil {
		p.internal(w, rq, err)
		return
	}
	p.render(w, status, "job", v)
}

// jobFile serves a file of the job: the input and the JSON report as
// downloads, the HTML report inline under a sandboxing policy.
func (p *Panel) jobFile(w http.ResponseWriter, r *http.Request, rq *request) {
	name := r.PathValue("file")
	ctype := map[string]string{
		jobs.InvoiceFile: "application/xml", jobs.ReportFile: "application/json", jobs.ReportHTMLFile: "text/html; charset=utf-8",
	}[name]
	if ctype == "" {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	j, ok := p.job(w, r, rq)
	if !ok {
		return
	}
	f, _, err := p.o.Jobs.Open(r.Context(), j, name)
	if err != nil {
		// Only a file not in the buffer is not found (not written yet,
		// or gone with a restore). A buffer out of reach, or a sealed
		// file that cannot be opened, is the server's error, logged: it
		// was shown as a file not found, as if the job had none.
		if errors.Is(err, fs.ErrNotExist) {
			p.fail(w, rq, http.StatusNotFound, "error.not_found")
			return
		}
		p.internal(w, rq, err)
		return
	}
	defer f.Close()
	var body io.Reader = f
	file := name
	if name == jobs.InvoiceFile {
		body, ctype, file = sniffInput(f)
	}
	h := w.Header()
	h.Set("Content-Type", ctype)
	if name == jobs.ReportHTMLFile {
		h.Set("Content-Security-Policy", reportCSP)
		h.Set("X-Frame-Options", "SAMEORIGIN")
	} else {
		h.Set("Content-Disposition", `attachment; filename="`+j.ID+"-"+file+`"`)
		h.Set("Content-Security-Policy", downloadCSP)
	}
	io.Copy(w, body)
}

// sniffInput tells the type of an input file by its content: a PDF with
// an embedded invoice (ZUGFeRD, Factur-X) is downloaded as invoice.pdf,
// application/pdf, an XML as invoice.xml. The input is stored as
// invoice.xml either way.
func sniffInput(r io.Reader) (io.Reader, string, string) {
	br := bufio.NewReaderSize(r, 1024)
	head, _ := br.Peek(1024)
	if invocheck.IsPDF(head) {
		return br, "application/pdf", "invoice.pdf"
	}
	return br, "application/xml", "invoice.xml"
}

func (p *Panel) deleteJob(w http.ResponseWriter, r *http.Request, rq *request) {
	if err := p.o.Jobs.Delete(r.Context(), rq.tenant.ID, r.PathValue("id")); err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	p.audit(rq, store.AuditJobDelete, r.PathValue("id"), "")
	http.Redirect(w, r, rq.base+"/jobs", http.StatusSeeOther)
}

// usersView renders the users page with a message.
func (p *Panel) usersView(w http.ResponseWriter, rq *request, status int, flash, errKey, secret string) {
	us, err := p.o.DB.Users(rq.r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	work, err := p.o.DB.UsersWork(rq.r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	v := p.view(rq, "users")
	type row struct {
		*store.User
		store.Work
		// To are the users the work can be handed over to.
		To []*store.User
		// Self: the owner looking (it cannot disable itself).
		Self bool
	}
	rows := make([]row, len(us))
	for i, u := range us {
		rows[i] = row{User: u, Work: work[u.ID], Self: u.ID == rq.session.User.ID}
		for _, o := range us {
			if o.Enabled && o.ID != u.ID {
				rows[i].To = append(rows[i].To, o)
			}
		}
	}
	v.Data = rows
	v.Flash, v.Secret = flash, secret
	if errKey != "" {
		v.Error = v.T(errKey)
	}
	p.render(w, status, "users", v)
}

func (p *Panel) usersPage(w http.ResponseWriter, r *http.Request, rq *request) {
	p.usersView(w, rq, http.StatusOK, "", "", "")
}

// MinPassword is the shortest password the panel accepts.
const MinPassword = 12

func newPassword() string { return store.RandomString(20, store.Base62) }

func (p *Panel) createUser(w http.ResponseWriter, r *http.Request, rq *request) {
	email := store.NormalizeEmail(r.FormValue("email"))
	role := r.FormValue("role")
	if role != store.RoleOwner && role != store.RoleMember {
		role = store.RoleMember
	}
	if !store.ValidEmail(email) {
		p.usersView(w, rq, http.StatusBadRequest, "", "users.bad_email", "")
		return
	}
	password, secret := r.FormValue("password"), ""
	if password == "" {
		password = newPassword()
		secret = password
	} else if len(password) < MinPassword {
		p.usersView(w, rq, http.StatusBadRequest, "", "users.short_password", "")
		return
	}
	_, err := p.o.DB.CreateUserBy(r.Context(), rq.tenant.ID, email, auth.HashPassword(password, p.o.Password), role, actor(rq))
	if errors.Is(err, store.ErrConflict) {
		p.usersView(w, rq, http.StatusConflict, "", "users.exists", "")
		return
	}
	if err != nil {
		p.actionFailed(w, rq, err)
		return
	}
	p.audit(rq, store.AuditUserCreate, email, "role="+role)
	p.usersView(w, rq, http.StatusOK, text(rq.lang, "users.created", email), "", secret)
}

// userAction is disable, enable or password (a new random password, shown
// once; the user's sessions end).
func (p *Panel) userAction(w http.ResponseWriter, r *http.Request, rq *request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	u, err := p.o.DB.User(r.Context(), rq.tenant.ID, id)
	if err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	by := actor(rq)
	switch r.PathValue("action") {
	case "disable", "enable":
		enable := r.PathValue("action") == "enable"
		if !enable && u.ID == rq.session.User.ID {
			p.usersView(w, rq, http.StatusBadRequest, "", "users.not_self", "")
			return
		}
		// A disable, a new password and an unlink hold only while the
		// owner acting is still enabled and logged in: two owners
		// disabling each other at once, or one setting the other's
		// password while being disabled, left none (BR1).
		if enable {
			err = p.o.DB.SetUserEnabled(r.Context(), rq.tenant.ID, u.ID, true)
		} else {
			err = p.o.DB.DisableUserBy(r.Context(), rq.tenant.ID, u.ID, by)
		}
		if err != nil {
			p.actionFailed(w, rq, err)
			return
		}
		p.audit(rq, store.AuditUserChange, u.Email, r.PathValue("action"))
		if !enable {
			// Its open checks and sellers stay with it until handed over:
			// the page says so.
			if work, err := p.o.DB.UsersWork(r.Context(), rq.tenant.ID); err == nil && work[u.ID] != (store.Work{}) {
				p.usersView(w, rq, http.StatusOK, text(rq.lang, "users.disabled_work", u.Email, work[u.ID].Open, work[u.ID].Sellers), "", "")
				return
			}
		}
		http.Redirect(w, r, rq.base+"/users", http.StatusSeeOther)
	case "handover":
		p.handOver(w, r, rq, u)
	case "password":
		pw := newPassword()
		// The user's sessions end with the new password, in the same
		// transaction (BN3); for an owner's own password, all but the
		// session of this request.
		if err := p.o.DB.ResetPasswordBy(r.Context(), rq.tenant.ID, u.ID, auth.HashPassword(pw, p.o.Password), by); err != nil {
			p.actionFailed(w, rq, err)
			return
		}
		p.audit(rq, store.AuditUserChange, u.Email, "new password")
		p.usersView(w, rq, http.StatusOK, text(rq.lang, "users.password_set", u.Email), "", pw)
	case "totp":
		// The user lost its authenticator app and its recovery codes:
		// it logs in with its password alone and sets a new one up. Its
		// sessions end.
		if err := p.o.DB.ResetTOTPBy(r.Context(), rq.tenant.ID, u.ID, by); err != nil {
			p.actionFailed(w, rq, err)
			return
		}
		p.audit(rq, store.AuditUserChange, u.Email, "two-factor reset")
		p.usersView(w, rq, http.StatusOK, text(rq.lang, "users.totp_reset", u.Email), "", "")
	case "unlink":
		// The user's sessions end with the link; an owner's own, all but
		// the session of this request.
		if err := p.o.DB.ClearOIDCSubjectBy(r.Context(), rq.tenant.ID, u.ID, by); err != nil {
			p.actionFailed(w, rq, err)
			return
		}
		p.audit(rq, store.AuditUserChange, u.Email, "oidc unlinked")
		p.usersView(w, rq, http.StatusOK, text(rq.lang, "users.unlinked", u.Email), "", "")
	default:
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
	}
}

// actor is the user of the request's session, on whose behalf it changes
// the tenant's users, keys or single sign-on (store.Actor).
func actor(rq *request) store.Actor {
	return store.Actor{UserID: rq.session.User.ID, Session: rq.session.ID}
}

// actionFailed answers an owner's change that failed: the owner's own
// session ended meanwhile (store.ErrActorGone) as logged out, a user gone
// as not found, else an internal error.
func (p *Panel) actionFailed(w http.ResponseWriter, rq *request, err error) {
	if errors.Is(err, store.ErrActorGone) {
		p.fail(w, rq, http.StatusForbidden, "error.logged_out")
		return
	}
	p.notFoundOr(w, rq, err)
}

func (p *Panel) keysView(w http.ResponseWriter, rq *request, status int, flash, errKey, secret string) {
	ks, err := p.o.DB.APIKeys(rq.r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	v := p.view(rq, "keys")
	now := p.now()
	type row struct {
		*store.APIKey
		Usable bool
	}
	rows := make([]row, len(ks))
	for i, k := range ks {
		rows[i] = row{k, k.Usable(now)}
	}
	v.Data = rows
	v.Flash, v.Secret = flash, secret
	if errKey != "" {
		v.Error = v.T(errKey)
	}
	p.render(w, status, "keys", v)
}

func (p *Panel) keysPage(w http.ResponseWriter, r *http.Request, rq *request) {
	p.keysView(w, rq, http.StatusOK, "", "", "")
}

func (p *Panel) createKey(w http.ResponseWriter, r *http.Request, rq *request) {
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" || len(name) > 100 || !store.Storable(name) {
		p.keysView(w, rq, http.StatusBadRequest, "", "keys.bad_name", "")
		return
	}
	var expires *time.Time
	if d := strings.TrimSpace(r.FormValue("days")); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < 1 || n > 3650 {
			p.keysView(w, rq, http.StatusBadRequest, "", "keys.bad_days", "")
			return
		}
		e := p.now().Add(time.Duration(n) * 24 * time.Hour)
		expires = &e
	}
	key, hash, hint := auth.NewAPIKey(rq.tenant.KeyPrefix)
	k, err := p.o.DB.CreateAPIKeyBy(r.Context(), rq.tenant.ID, name, hash, hint, expires, actor(rq))
	if err != nil {
		p.actionFailed(w, rq, err)
		return
	}
	p.audit(rq, store.AuditAPIKeyCreate, name, fmt.Sprintf("id=%d hint=%s", k.ID, hint))
	p.keysView(w, rq, http.StatusOK, text(rq.lang, "keys.created", name), "", key)
}

func (p *Panel) revokeKey(w http.ResponseWriter, r *http.Request, rq *request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	if err := p.o.DB.RevokeAPIKey(r.Context(), rq.tenant.ID, id); err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	p.audit(rq, store.AuditAPIKeyRevoke, keyName(r.Context(), p.o.DB, rq.tenant.ID, id), fmt.Sprintf("id=%d", id))
	http.Redirect(w, r, rq.base+"/keys", http.StatusSeeOther)
}

func (p *Panel) secretView(w http.ResponseWriter, rq *request, secret string) {
	s, err := p.o.DB.TenantCallbackSecret(rq.r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	v := p.view(rq, "secret")
	v.Data = s != ""
	v.Secret = secret
	p.render(w, http.StatusOK, "secret", v)
}

func (p *Panel) secretPage(w http.ResponseWriter, r *http.Request, rq *request) {
	p.secretView(w, rq, "")
}

func (p *Panel) newSecret(w http.ResponseWriter, r *http.Request, rq *request) {
	s := store.RandomString(43, store.Base62) // about 256 bits, as the CLI
	if err := p.o.DB.SetTenantCallbackSecretBy(r.Context(), rq.tenant.ID, s, actor(rq)); err != nil {
		p.actionFailed(w, rq, err)
		return
	}
	p.o.Log.Info("panel callback secret replaced", "tenant", rq.tenant.Slug, "user_id", rq.session.User.ID)
	p.audit(rq, store.AuditCallbackSecret, "", "replaced")
	p.secretView(w, rq, s)
}

// maxTTL is the longest buffer TTL the tenant may choose.
func (p *Panel) maxTTL(t *store.Tenant) time.Duration {
	m := p.o.BufferMaxTTL
	if t.Settings.BufferTTLMax > 0 && (m <= 0 || t.Settings.BufferTTLMax < m) {
		m = t.Settings.BufferTTLMax
	}
	return m
}

// formatTTL writes a duration the way parseTTL reads it, short: whole
// days as 7d, else without the zero minutes and seconds Go writes (36h,
// 1h30m, not 36h0m0s).
func formatTTL(d time.Duration) string {
	if d > 0 && d%(24*time.Hour) == 0 {
		return strconv.FormatInt(int64(d/(24*time.Hour)), 10) + "d"
	}
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

// parseTTL reads a duration as Go writes it (36h) or as days (7d), at
// most 36500 days: more days would wrap around in a time.Duration (some
// 106,000 days) and come out as any other duration.
func parseTTL(s string) (time.Duration, error) {
	if n, ok := strings.CutSuffix(s, "d"); ok {
		d, err := strconv.Atoi(n)
		if err != nil {
			return 0, err
		}
		if d > 36500 || d < -36500 {
			return 0, errors.New("more than 36500 days")
		}
		return time.Duration(d) * 24 * time.Hour, nil
	}
	return time.ParseDuration(s)
}

// settingsView renders the settings; notifyTo, if not nil, are the mode
// and addresses of the notifications as entered.
func (p *Panel) settingsView(w http.ResponseWriter, rq *request, status int, flash, errText, ttlInput string, notifyTo ...string) {
	t, err := p.o.DB.Tenant(rq.r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	v := p.view(rq, "settings")
	// The default as it applies: an administrator's cap shortens it too.
	def, limit := p.o.BufferTTL, p.maxTTL(t)
	if ttlInput == "" && t.Settings.BufferTTL > 0 {
		// A choice made before a cap was lowered is shown as it applies
		// (the jobs cap it), so saving the form unchanged, say for a new
		// language, is not refused as too long.
		own := t.Settings.BufferTTL
		if limit > 0 && own > limit {
			own = limit
		}
		ttlInput = formatTTL(own)
	}
	if limit > 0 && def > limit {
		def = limit
	}
	data := map[string]any{"Language": t.Language, "TTL": ttlInput, "Default": formatTTL(def), "Max": formatTTL(limit), "Require2FA": t.Settings.RequireTwoFactor,
		"NotifyOn": p.notify != nil, "Notify": t.Settings.Notify, "NotifyTo": strings.Join(t.Settings.NotifyTo, ", "),
		"Digest": t.Settings.Digest, "AutoLinks": p.autoMailLinks(), "AutoHandle": !t.Settings.NoAutoHandle}
	if a := t.Settings.AutoMail; a != nil {
		data["Auto"], data["AutoLink"], data["AutoReplyTo"] = true, a.SubmitLink, a.ReplyTo
	}
	if len(notifyTo) == 2 {
		data["Notify"], data["NotifyTo"] = notifyTo[0], notifyTo[1]
	}
	v.Data = data
	v.Flash, v.Error = flash, errText
	p.render(w, status, "settings", v)
}

func (p *Panel) settingsPage(w http.ResponseWriter, r *http.Request, rq *request) {
	p.settingsView(w, rq, http.StatusOK, "", "", "")
}

func (p *Panel) saveSettings(w http.ResponseWriter, r *http.Request, rq *request) {
	t, err := p.o.DB.Tenant(r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	lang := r.FormValue("language")
	in := strings.TrimSpace(r.FormValue("buffer_ttl"))
	if lang != "de" && lang != "en" {
		p.settingsView(w, rq, http.StatusBadRequest, "", text(rq.lang, "settings.bad_language"), in)
		return
	}
	var ttl time.Duration
	if in != "" {
		ttl, err = parseTTL(in)
		if err != nil || ttl < time.Minute {
			p.settingsView(w, rq, http.StatusBadRequest, "", text(rq.lang, "settings.bad_ttl"), in)
			return
		}
		if m := p.maxTTL(t); m > 0 && ttl > m {
			p.settingsView(w, rq, http.StatusBadRequest, "", text(rq.lang, "settings.ttl_too_long", formatTTL(m)), in)
			return
		}
	}
	mode, toText := r.FormValue("notify"), strings.TrimSpace(r.FormValue("notify_to"))
	to, ok := notifyAddresses(mode, toText)
	if !ok {
		p.settingsView(w, rq, http.StatusBadRequest, "", text(rq.lang, "settings.bad_notify"), in, mode, toText)
		return
	}
	require, digest, autoHandle := r.FormValue("require_2fa") == "on", r.FormValue("digest") == "on", r.FormValue("auto_handle") == "on"
	// Automatic report mails: Since is kept while they stay on, so
	// saving the form does not mail the checks made before.
	// Without the platform's SMTP server the form has no such fields:
	// the setting is kept.
	auto := t.Settings.AutoMail
	if p.notify != nil {
		auto = nil
	}
	if p.notify != nil && r.FormValue("auto_mail") == "on" {
		auto = &store.AutoMail{Since: p.now().Unix(), SubmitLink: r.FormValue("auto_mail_link") == "on",
			ReplyTo: store.NormalizeEmail(strings.TrimSpace(r.FormValue("auto_mail_reply_to")))}
		if auto.ReplyTo != "" && !api.ValidMailAddress(auto.ReplyTo) {
			p.settingsView(w, rq, http.StatusBadRequest, "", text(rq.lang, "settings.bad_auto_reply_to"), in, mode, toText)
			return
		}
		if old := t.Settings.AutoMail; old != nil {
			auto.Since = old.Since
		}
	}
	if err := p.o.DB.SetTenantAutoMail(r.Context(), t.ID, auto); err != nil {
		p.internal(w, rq, err)
		return
	}
	if err := p.o.DB.SetTenantNotify(r.Context(), t.ID, mode, to); err != nil {
		p.internal(w, rq, err)
		return
	}
	if err := p.o.DB.SetTenantDigest(r.Context(), t.ID, digest); err != nil {
		p.internal(w, rq, err)
		return
	}
	if err := p.o.DB.SetTenantRequireTwoFactor(r.Context(), t.ID, require); err != nil {
		p.internal(w, rq, err)
		return
	}
	if err := p.o.DB.SetTenantAutoHandle(r.Context(), t.ID, autoHandle); err != nil {
		p.internal(w, rq, err)
		return
	}
	if err := p.o.DB.SetTenantLanguage(r.Context(), t.ID, lang); err != nil {
		p.internal(w, rq, err)
		return
	}
	if err := p.o.DB.SetTenantBufferTTL(r.Context(), t.ID, ttl); err != nil {
		p.internal(w, rq, err)
		return
	}
	notifyText := mode
	if notifyText == store.NotifyOwners {
		notifyText = "owners"
	} else if mode == store.NotifyAddresses {
		notifyText += ":" + strings.Join(to, ",")
	}
	autoText := "off"
	if auto != nil {
		autoText = fmt.Sprintf("on link=%v reply_to=%s", auto.SubmitLink, auto.ReplyTo)
	}
	p.audit(rq, store.AuditSettings, "", fmt.Sprintf("language=%s buffer_ttl=%s require_2fa=%v notify=%s digest=%v auto_mail=%s auto_handle=%v", lang, ttl, require, notifyText, digest, autoText, autoHandle))
	p.settingsView(w, rq, http.StatusOK, text(rq.lang, "settings.saved"), "", "")
}

// maxNotifyTo is the most addresses of a tenant's notifications.
const maxNotifyTo = 10

// notifyAddresses checks the notifications' mode and, for
// NotifyAddresses, its addresses (separated by commas, semicolons or
// spaces), which it returns normalised.
func notifyAddresses(mode, list string) ([]string, bool) {
	switch mode {
	case store.NotifyOwners, store.NotifyOff:
		return nil, true
	case store.NotifyAddresses:
	default:
		return nil, false
	}
	var to []string
	seen := map[string]bool{}
	for _, a := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) }) {
		a = store.NormalizeEmail(a)
		if !store.ValidEmail(a) || strings.ContainsAny(a, "<>\"\r\n") {
			return nil, false
		}
		if !seen[a] {
			seen[a] = true
			to = append(to, a)
		}
	}
	return to, len(to) > 0 && len(to) <= maxNotifyTo
}

// notifyTest sends a test mail to the recipients of the tenant's
// notifications.
func (p *Panel) notifyTest(w http.ResponseWriter, r *http.Request, rq *request) {
	if p.notify == nil {
		p.settingsView(w, rq, http.StatusConflict, "", text(rq.lang, "settings.notify_none"), "")
		return
	}
	t, err := p.o.DB.Tenant(r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	to, err := p.notify.Recipients(r.Context(), t)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if len(to) == 0 {
		p.settingsView(w, rq, http.StatusConflict, "", text(rq.lang, "settings.notify_nobody"), "")
		return
	}
	if !p.notifyTests.Allow(strconv.FormatInt(t.ID, 10)) {
		w.Header().Set("Retry-After", strconv.Itoa(int(NotifyTestEvery/time.Second)))
		p.settingsView(w, rq, http.StatusTooManyRequests, "", text(rq.lang, "settings.notify_too_many"), "")
		return
	}
	sent := "settings.notify_sent"
	if r.FormValue("what") == "digest" {
		// The summary of last week, now, whether or not it is turned on.
		sent = "settings.digest_sent"
		g, err := p.notify.LastDigest(r.Context(), t)
		if err == nil {
			err = p.notify.SendDigest(r.Context(), t, to, g)
		}
		if err != nil {
			p.o.Log.Warn("panel: a weekly summary sent by hand failed", "tenant", t.Slug, "error", err.Error())
			p.settingsView(w, rq, http.StatusBadGateway, "", text(rq.lang, "settings.notify_failed"), "")
			return
		}
	} else if err := p.notify.Test(r.Context(), to); err != nil {
		p.o.Log.Warn("panel: a test notification failed", "tenant", t.Slug, "error", err.Error())
		p.settingsView(w, rq, http.StatusBadGateway, "", text(rq.lang, "settings.notify_failed"), "")
		return
	}
	p.settingsView(w, rq, http.StatusOK, text(rq.lang, sent, strings.Join(to, ", ")), "", "")
}

// usageView is a tenant's limits and usage as the panels show them.
type usageView struct {
	limits.Usage
	// Queued are the tenant's jobs waiting; MaxUpload the upload limit
	// as text ("" if none).
	Queued    int
	MaxUpload string
	// On is false if the server enforces no limits (no guard).
	On bool
}

// usage returns the tenant's limits and usage.
func (p *Panel) usage(ctx context.Context, tenantID int64) (usageView, error) {
	u, err := p.o.Limits.Usage(ctx, tenantID)
	if err != nil {
		return usageView{}, err
	}
	v := usageView{Usage: u, On: p.o.Limits != nil}
	if p.o.Jobs != nil {
		v.Queued = p.o.Jobs.TenantDepth(tenantID)
	}
	if u.Limits.MaxUpload > 0 {
		v.MaxUpload = config.Size(u.Limits.MaxUpload).String()
	}
	return v, nil
}
