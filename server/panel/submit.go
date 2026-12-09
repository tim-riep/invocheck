package panel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/limits"
	"github.com/tim-riep/invocheck/server/metrics"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// Submission links: an owner makes a link for a supplier; whoever has it
// uploads invoices at {tenant}/submit/{token} without an account. Each
// upload is a check of the tenant (origin "link", counted as sync) and
// the uploader sees its verdict and the HTML report by a share link of
// the check made for it.

// Days a submission link is valid by default, and at most.
const (
	SubmitDays    = api.SubmitDays
	MaxSubmitDays = api.MaxSubmitDays
)

// submitURL is the address of a submission link: the address of a share
// link with /submit/ for /share/.
func (p *Panel) submitURL(r *http.Request, slug, token string) string {
	return api.SubmitURL(p.o.ShareURL)(r, slug, token)
}

// submitLinksOn reports whether the submission links are on (they need
// share links: the uploader's report is one).
func (p *Panel) submitLinksOn() bool { return p.o.ShareURL != nil }

// linksView is the data of the page of submission links.
type linksView struct {
	List []linkRow
	Days int
	Max  int
	// Forward: submissions can be forwarded (the platform's SMTP server).
	Forward bool
}

type linkRow struct {
	*store.SubmitLink
	Live bool
}

func (p *Panel) linksPage(w http.ResponseWriter, r *http.Request, rq *request) {
	p.linksView(w, rq, http.StatusOK, "", "", "")
}

func (p *Panel) linksView(w http.ResponseWriter, rq *request, status int, flash, errKey, secret string) {
	ls, err := p.o.DB.SubmitLinks(rq.r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	v := p.view(rq, "links")
	now := p.now()
	d := linksView{Days: SubmitDays, Max: MaxSubmitDays, Forward: p.forwardsOn()}
	for _, l := range ls {
		d.List = append(d.List, linkRow{SubmitLink: l, Live: l.Live(now)})
	}
	v.Data = d
	v.Flash, v.Secret = flash, secret
	if errKey != "" {
		v.Error = v.T(errKey)
	}
	p.render(w, status, "links", v)
}

func (p *Panel) createLink(w http.ResponseWriter, r *http.Request, rq *request) {
	name := strings.TrimSpace(r.FormValue("name"))
	if !api.ValidSubmitLinkName(name) {
		p.linksView(w, rq, http.StatusBadRequest, "", "links.bad_name", "")
		return
	}
	days := SubmitDays
	if d := strings.TrimSpace(r.FormValue("days")); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < 1 || n > MaxSubmitDays {
			p.linksView(w, rq, http.StatusBadRequest, "", "links.bad_days", "")
			return
		}
		days = n
	}
	fwd, ok := p.forwardAddress(r)
	if !ok {
		p.linksView(w, rq, http.StatusBadRequest, "", "links.bad_forward", "")
		return
	}
	token, hash := store.NewSubmitToken()
	l, err := p.o.DB.CreateSubmitLink(r.Context(), rq.tenant.ID, httpx.NewID(), name, hash, store.SubmitHint(token),
		p.now().Add(time.Duration(days)*24*time.Hour), rq.session.User.Email)
	if errors.Is(err, store.ErrTooManySubmitLinks) {
		p.linksView(w, rq, http.StatusConflict, "", "links.too_many", "")
		return
	}
	if err != nil {
		p.actionFailed(w, rq, err)
		return
	}
	if fwd != "" {
		if err := p.o.DB.SetSubmitLinkForward(r.Context(), rq.tenant.ID, l.ID, fwd); err != nil {
			p.o.DB.DeleteSubmitLink(context.WithoutCancel(r.Context()), rq.tenant.ID, l.ID)
			p.actionFailed(w, rq, err)
			return
		}
	}
	p.audit(rq, store.AuditSubmitLinkCreate, name, "link="+l.ID+" expires="+l.ExpiresAt.Format(time.RFC3339)+api.ForwardDetail(fwd))
	p.linksView(w, rq, http.StatusOK, text(rq.lang, "links.created", name, l.ExpiresAt.Format("2006-01-02")), "",
		p.submitURL(r, rq.tenant.Slug, token))
}

func (p *Panel) deleteLink(w http.ResponseWriter, r *http.Request, rq *request) {
	id := r.PathValue("id")
	name, err := p.o.DB.DeleteSubmitLink(r.Context(), rq.tenant.ID, id)
	if err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	// The target is the link's name, as at its creation (review BY2).
	p.audit(rq, store.AuditSubmitLinkDelete, name, "link="+id)
	http.Redirect(w, r, rq.base+"/links", http.StatusSeeOther)
}

// forwardAddress is the address of the form's forward_to, normalised
// ("" none); ok is false for an address that is not valid, or any
// address where submissions cannot be forwarded.
func (p *Panel) forwardAddress(r *http.Request) (string, bool) {
	to := store.NormalizeEmail(strings.TrimSpace(r.PostFormValue("forward_to")))
	if to == "" {
		return "", true
	}
	return to, p.forwardsOn() && api.ValidMailAddress(to)
}

// setLinkForward sets or clears the forward address of a link.
func (p *Panel) setLinkForward(w http.ResponseWriter, r *http.Request, rq *request) {
	fwd, ok := p.forwardAddress(r)
	if !ok {
		p.linksView(w, rq, http.StatusBadRequest, "", "links.bad_forward", "")
		return
	}
	id := r.PathValue("id")
	l, err := p.o.DB.SubmitLink(r.Context(), rq.tenant.ID, id)
	if err == nil {
		err = p.o.DB.SetSubmitLinkForward(r.Context(), rq.tenant.ID, id, fwd)
	}
	if err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	detail := "link=" + id + api.ForwardDetail(fwd)
	if fwd == "" {
		detail += " forward_to=-"
	}
	p.audit(rq, store.AuditSubmitLinkForward, l.Name, detail)
	http.Redirect(w, r, rq.base+"/links", http.StatusSeeOther)
}

// submitPage is the data of the public page of a submission link.
type submitPage struct {
	Name   string
	Action string
	// Result, after an upload: the check's verdict, file name and the
	// address of its report.
	Verdict, File, Report string
	// Forwards: the link forwards valid invoices to the tenant; Forward
	// the state of this upload's forward ("" none).
	Forwards bool
	Forward  string
}

// Limits of the public pages of submission links: a client address
// gets a burst of 60 requests and one a second after it; a link takes
// a burst of 30 uploads and one a minute after it (the tenant's daily
// quota applies as well).
var (
	submitPerIP   = auth.NewLimiter(60, time.Second)
	submitPerLink = auth.NewLimiter(30, time.Minute)
)

// SubmitHandler serves the public pages of the submission links of the
// tenant in the request context at /submit/{token} (nil if share links
// are off: the uploader sees its report by one).
func (p *Panel) SubmitHandler() http.Handler {
	if p.o.ShareURL == nil {
		return nil
	}
	return http.HandlerFunc(p.serveSubmit)
}

func (p *Panel) serveSubmit(w http.ResponseWriter, r *http.Request) {
	metrics.SetRoute(r.Context(), "submit")
	h := w.Header()
	h.Set("Content-Security-Policy", panelCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "private, no-store")
	h.Set("X-Robots-Tag", "noindex, nofollow")
	t := tenancy.FromContext(r.Context())
	token, ok := strings.CutPrefix(r.URL.Path, "/submit/")
	if t == nil || !ok || strings.Contains(token, "/") {
		http.NotFound(w, r)
		return
	}
	rq := &request{r: r, tenant: t, base: tenancy.Base(r.Context()) + "/panel"}
	rq.lang = language(r.Header.Get("Accept-Language"), t.Language)
	if !submitPerIP.Allow(httpx.ClientAddr(r)) {
		h.Set("Retry-After", "1")
		p.submitFail(w, rq, http.StatusTooManyRequests, "submit.rate")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodPost {
		h.Set("Allow", "GET, HEAD, POST")
		p.submitFail(w, rq, http.StatusMethodNotAllowed, "submit.not_found")
		return
	}
	l, err := p.o.DB.OpenSubmitLink(r.Context(), t.ID, token)
	if errors.Is(err, store.ErrNotFound) {
		p.submitFail(w, rq, http.StatusNotFound, "submit.not_found")
		return
	}
	if err != nil {
		p.o.Log.Error("opening a submission link", "tenant", t.Slug, "error", err.Error())
		p.submitFail(w, rq, http.StatusInternalServerError, "submit.internal")
		return
	}
	httpx.AddLogAttrs(r.Context(), slog.String("tenant", t.Slug), slog.String("submit_link", l.ID))
	page := &submitPage{Name: l.Name, Action: tenancy.Base(r.Context()) + r.URL.Path, Forwards: l.ForwardTo != "" && p.forwardsOn()}
	if r.Method != http.MethodPost {
		p.submitRender(w, rq, http.StatusOK, page, "")
		return
	}
	if !submitPerLink.Allow(fmt.Sprintf("%d/%s", t.ID, l.ID)) {
		h.Set("Retry-After", "60")
		p.submitRender(w, rq, http.StatusTooManyRequests, page, "submit.rate")
		return
	}
	up := http.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { p.submitUpload(w, r, rq, l, page) }))
	if p.o.Uploads != nil {
		up = p.o.Uploads(up)
	}
	up.ServeHTTP(w, r)
}

func (p *Panel) submitUpload(w http.ResponseWriter, r *http.Request, rq *request, l *store.SubmitLink, page *submitPage) {
	t := rq.tenant
	f, fh, err := r.FormFile("invoice")
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			p.submitRender(w, rq, http.StatusRequestEntityTooLarge, page, "upload.too_large")
			return
		}
		p.submitRender(w, rq, http.StatusBadRequest, page, "upload.no_file")
		return
	}
	data, err := io.ReadAll(f)
	f.Close()
	if err != nil || len(data) == 0 {
		p.submitRender(w, rq, http.StatusBadRequest, page, "upload.no_file")
		return
	}
	if max := p.o.Limits.Limits(t.ID).MaxUpload; max > 0 && int64(len(data)) > max {
		p.submitRender(w, rq, http.StatusRequestEntityTooLarge, page, "upload.too_large")
		return
	}
	accepted := p.o.Limits.Now()
	done, no, err := p.o.Limits.AdmitAt(r.Context(), t.ID, true, accepted)
	if err != nil {
		p.o.Log.Error("submission link: admitting a check", "tenant", t.Slug, "error", err.Error())
		p.submitRender(w, rq, http.StatusInternalServerError, page, "submit.internal")
		return
	}
	if no != nil {
		w.Header().Set("Retry-After", limits.RetryAfter(no.Retry))
		p.submitRender(w, rq, http.StatusTooManyRequests, page, "submit.rate")
		return
	}
	id := httpx.NewID()
	ctx, cancel := context.WithTimeout(r.Context(), p.o.SyncTimeout)
	defer cancel()
	rep, err := p.o.Worker.Check(ctx, checker.Request{Data: data, Language: rq.lang, HTML: true, TenantID: t.ID, Mode: store.ModeSync, ID: id})
	done(err != nil && !errors.Is(err, context.DeadlineExceeded) && r.Context().Err() == nil)
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			p.submitRender(w, rq, http.StatusServiceUnavailable, page, "upload.timeout")
		case errors.Is(err, checker.ErrNoWorker):
			w.Header().Set("Retry-After", "30")
			p.submitRender(w, rq, http.StatusServiceUnavailable, page, "upload.no_worker")
		default:
			p.o.Log.Error("submission link: checking", "tenant", t.Slug, "error", err.Error())
			p.submitRender(w, rq, http.StatusInternalServerError, page, "submit.internal")
		}
		return
	}
	bg := context.WithoutCancel(r.Context())
	sub := jobs.Submission{TenantID: t.ID, TenantSlug: t.Slug, Data: data, Name: fh.Filename, HTML: true, Origin: store.OriginLink}
	j, err := p.o.Jobs.RecordSync(bg, sub, id, rep)
	if err != nil {
		p.o.Limits.RefundJob(bg, t.ID, accepted)
		p.o.Log.Error("submission link: recording the check", "tenant", t.Slug, "error", err.Error())
		p.submitRender(w, rq, http.StatusInternalServerError, page, "submit.internal")
		return
	}
	if err := p.o.DB.CountSubmitUpload(bg, t.ID, l.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		p.o.Log.Error("submission link: counting", "tenant", t.Slug, "error", err.Error())
	}
	if f := p.forwardSubmission(bg, t, l, j, data); f != nil {
		page.Forward = f.State
	}
	page.Verdict, page.File = j.Summary.Verdict, j.InputName
	if page.File == "" {
		page.File = fh.Filename
	}
	if api.Shareable(j, p.now()) {
		_, token, err := api.CreateShare(bg, p.o.DB, j, api.ShareDays, "submission link: "+l.Name, p.now())
		if err != nil {
			p.o.Log.Error("submission link: sharing the report", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
		} else {
			page.Report = p.o.ShareURL(r, t.Slug, token)
		}
	}
	p.submitRender(w, rq, http.StatusOK, page, "")
}

func (p *Panel) submitFail(w http.ResponseWriter, rq *request, status int, key string) {
	p.submitRender(w, rq, status, nil, key)
}

func (p *Panel) submitRender(w http.ResponseWriter, rq *request, status int, page *submitPage, errKey string) {
	v := &view{Lang: rq.lang, Base: rq.base, Tenant: rq.tenant, Nav: "submit"}
	v.Title = v.T("submit.title")
	if errKey != "" {
		v.Error = v.T(errKey)
	}
	if page != nil {
		v.Data = page
	} else {
		v.Data = &submitPage{}
	}
	p.render(w, status, "submit", v)
}
