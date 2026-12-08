package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/metrics"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// Share links: a link to a job's HTML report that whoever has it can
// open without an account, for example the supplier of an invoice.
const (
	// ShareDays is the lifetime of a share link without days.
	ShareDays = 30
	// MaxShareDays bounds the lifetime of a share link.
	MaxShareDays = 365
)

// ShareStore keeps the share links (store.DB).
type ShareStore interface {
	CreateShare(ctx context.Context, tenantID int64, jobID, id, hash, hint string, expires time.Time, by string) (*store.Share, error)
	Shares(ctx context.Context, tenantID int64, jobID string) ([]*store.Share, error)
	DeleteShare(ctx context.Context, tenantID int64, jobID, id string) error
	OpenShare(ctx context.Context, tenantID int64, token string) (*store.Share, error)
	AddAudit(ctx context.Context, e *store.AuditEvent) error
	CurrentTime() time.Time
}

// ShareResponse is a share link of a job's report. URL, with the token,
// is only in the answer that creates the link.
type ShareResponse struct {
	ID           string     `json:"id"`
	JobID        string     `json:"job_id"`
	URL          string     `json:"url,omitempty"`
	Hint         string     `json:"hint"`
	CreatedBy    string     `json:"created_by,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	Views        int64      `json:"views"`
	LastViewedAt *time.Time `json:"last_viewed_at,omitempty"`
}

// ShareListResponse lists the live share links of a job.
type ShareListResponse struct {
	Shares []ShareResponse `json:"shares"`
}

// ShareResponseOf is the JSON of a share link.
func ShareResponseOf(s *store.Share) ShareResponse {
	return ShareResponse{ID: s.ID, JobID: s.JobID, Hint: s.Hint, CreatedBy: s.CreatedBy, CreatedAt: s.CreatedAt,
		ExpiresAt: s.ExpiresAt, Views: s.Views, LastViewedAt: s.LastView}
}

// ShareLimit is the expiry of a new share link of the job: days from
// now, but not after the job's own expiry. ok is false for days out of
// 1 to MaxShareDays.
func ShareLimit(now time.Time, j *store.Job, days int) (time.Time, bool) {
	if days < 1 || days > MaxShareDays {
		return time.Time{}, false
	}
	exp := now.Add(time.Duration(days) * 24 * time.Hour)
	if j.ExpiresAt.Before(exp) {
		exp = j.ExpiresAt
	}
	return exp, true
}

// Shareable reports whether a job's report can be shared: it is done
// with an HTML report and not past its expiry.
func Shareable(j *store.Job, now time.Time) bool {
	return j.State == store.StateDone && j.HTML && j.ExpiresAt.After(now)
}

// CreateShare makes a share link of the job valid for days and returns
// it with its token.
func CreateShare(ctx context.Context, ss ShareStore, j *store.Job, days int, by string, now time.Time) (*store.Share, string, error) {
	exp, ok := ShareLimit(now, j, days)
	if !ok {
		return nil, "", fmt.Errorf("days: 1 to %d", MaxShareDays)
	}
	token, hash := store.NewShareToken()
	s, err := ss.CreateShare(ctx, j.TenantID, j.ID, httpx.NewID(), hash, store.ShareHint(token), exp, by)
	return s, token, err
}

// shareActor names the API key of the request in the audit log.
func shareActor(r *http.Request) string {
	if k := auth.KeyFromContext(r.Context()); k != nil {
		return fmt.Sprintf("api key %s (id %d)", k.Name, k.ID)
	}
	return "api"
}

// createShare is POST /jobs/{id}/shares.
func (o Options) createShare(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	days := ShareDays
	if d := r.URL.Query().Get("days"); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < 1 || n > MaxShareDays {
			httpx.Error(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("days: a number of 1 to %d", MaxShareDays))
			return
		}
		days = n
	}
	now := o.Shares.CurrentTime()
	if !Shareable(j, now) {
		if j.State == store.StateQueued || j.State == store.StateRunning {
			w.Header().Set("Retry-After", "5")
			httpx.Error(w, http.StatusConflict, "not_done", "the job is not done yet")
			return
		}
		httpx.Error(w, http.StatusConflict, "no_html", "the job has no HTML report to share (it failed, or html=0)")
		return
	}
	by := shareActor(r)
	s, token, err := CreateShare(r.Context(), o.Shares, j, days, by, now)
	switch {
	case errors.Is(err, store.ErrTooManyShares):
		httpx.Error(w, http.StatusConflict, "too_many_shares", fmt.Sprintf("the job has %d share links; revoke one first", store.MaxSharesPerJob))
		return
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such job")
		return
	case err != nil:
		o.internal(w, r, err, "creating a share link", "the share link could not be created", "job_id", j.ID)
		return
	}
	o.auditShare(r, j.TenantID, by, store.AuditShareCreate, j.ID, "share="+s.ID+" expires="+s.ExpiresAt.Format(time.RFC3339))
	resp := ShareResponseOf(s)
	t := tenancy.FromContext(r.Context())
	resp.URL = o.ShareURL(r, t.Slug, token)
	httpx.JSON(w, http.StatusCreated, resp)
}

// listShares is GET /jobs/{id}/shares.
func (o Options) listShares(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	ss, err := o.Shares.Shares(r.Context(), j.TenantID, j.ID)
	if err != nil {
		o.internal(w, r, err, "listing share links", "the share links could not be read", "job_id", j.ID)
		return
	}
	resp := ShareListResponse{Shares: []ShareResponse{}}
	for _, s := range ss {
		resp.Shares = append(resp.Shares, ShareResponseOf(s))
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// deleteShare is DELETE /jobs/{id}/shares/{share}: the link stops working.
func (o Options) deleteShare(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	id, share := r.PathValue("id"), r.PathValue("share")
	err := o.Shares.DeleteShare(r.Context(), t.ID, id, share)
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such share link")
		return
	case err != nil:
		o.internal(w, r, err, "revoking a share link", "the share link could not be revoked", "job_id", id)
		return
	}
	o.auditShare(r, t.ID, shareActor(r), store.AuditShareRevoke, id, "share="+share)
	w.WriteHeader(http.StatusNoContent)
}

func (o Options) auditShare(r *http.Request, tenantID int64, actor, action, target, detail string) {
	e := &store.AuditEvent{TenantID: tenantID, Actor: actor, Action: action, Target: target, Detail: detail, IP: httpx.ClientAddr(r)}
	if err := o.Shares.AddAudit(context.WithoutCancel(r.Context()), e); err != nil {
		o.Log.Error("audit log", "action", action, "error", err.Error())
	}
}

// ShareHandler serves the shared reports of the tenant in the request
// context at /share/{token}, without an account: the job's HTML report
// while the link is live and the job is in the buffer. Every other
// answer is a plain page that tells nothing of the tenant's jobs.
func ShareHandler(ss ShareStore, jm *jobs.Manager, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		metrics.SetRoute(r.Context(), "share")
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "private, no-store")
		h.Set("X-Robots-Tag", "noindex, nofollow")
		h.Set("Content-Security-Policy", htmlCSP)
		t := tenancy.FromContext(r.Context())
		token, ok := strings.CutPrefix(r.URL.Path, "/share/")
		if t == nil || !ok || strings.Contains(token, "/") || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			sharePage(w, http.StatusNotFound)
			return
		}
		s, err := ss.OpenShare(r.Context(), t.ID, token)
		if errors.Is(err, store.ErrNotFound) {
			sharePage(w, http.StatusNotFound)
			return
		}
		if err != nil {
			log.Error("opening a share link", "tenant", t.Slug, "error", err.Error())
			sharePage(w, http.StatusInternalServerError)
			return
		}
		httpx.AddLogAttrs(r.Context(), slog.String("tenant", t.Slug), slog.String("job_id", s.JobID), slog.String("share", s.ID))
		j, err := jm.Get(r.Context(), t.ID, s.JobID)
		if err != nil || !Shareable(j, ss.CurrentTime()) {
			if err != nil && !errors.Is(err, jobs.ErrNotFound) && !errors.Is(err, jobs.ErrExpired) {
				log.Error("reading a shared job", "tenant", t.Slug, "job_id", s.JobID, "error", err.Error())
				sharePage(w, http.StatusInternalServerError)
				return
			}
			sharePage(w, http.StatusGone)
			return
		}
		f, size, err := jm.Open(r.Context(), j, jobs.ReportHTMLFile)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				sharePage(w, http.StatusGone)
				return
			}
			log.Error("opening a shared report", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
			sharePage(w, http.StatusInternalServerError)
			return
		}
		defer f.Close()
		h.Set("Content-Type", "text/html; charset=utf-8")
		if size >= 0 {
			h.Set("Content-Length", strconv.FormatInt(size, 10))
		}
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			io.Copy(w, f)
		}
	})
}

// sharePage answers a share link that does not show a report, in
// English and German.
func sharePage(w http.ResponseWriter, status int) {
	msg := map[int][2]string{
		http.StatusNotFound: {"This link is not valid, or it has been revoked or has expired.",
			"Dieser Link ist ungültig, widerrufen oder abgelaufen."},
		http.StatusGone: {"The report of this link is no longer kept.",
			"Der Prüfbericht dieses Links wird nicht mehr aufbewahrt."},
	}[status]
	if msg[0] == "" {
		msg = [2]string{"The report cannot be shown now; try again later.",
			"Der Prüfbericht kann gerade nicht angezeigt werden; bitte später erneut versuchen."}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>invocheck</title>
<style>body{font-family:system-ui,sans-serif;max-width:40rem;margin:4rem auto;padding:0 1rem;color:#222}p{line-height:1.5}</style></head>
<body><h1>invocheck</h1><p>%s</p><p lang="de">%s</p></body></html>
`, msg[0], msg[1])
}
