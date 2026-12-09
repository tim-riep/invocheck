package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// Submission links by the API: the same links as the panel's page
// "Submission links" (/submit-links), for a client that hands its
// suppliers their links itself, such as an ERP that mails each new
// supplier one.

const (
	// SubmitDays is the lifetime of a submission link without days.
	SubmitDays = 90
	// MaxSubmitDays bounds the lifetime of a submission link.
	MaxSubmitDays = 730
	// MaxSubmitLinkName bounds the name of a submission link, in
	// characters.
	MaxSubmitLinkName = 100
)

// SubmitLinkStore keeps the submission links (store.DB).
type SubmitLinkStore interface {
	CreateSubmitLink(ctx context.Context, tenantID int64, id, name, hash, hint string, expires time.Time, by string) (*store.SubmitLink, error)
	SubmitLinks(ctx context.Context, tenantID int64) ([]*store.SubmitLink, error)
	DeleteSubmitLink(ctx context.Context, tenantID int64, id string) (string, error)
	SubmitLink(ctx context.Context, tenantID int64, id string) (*store.SubmitLink, error)
	SetSubmitLinkForward(ctx context.Context, tenantID int64, id, to string) error
	SubmitForwardOf(ctx context.Context, tenantID int64, jobID string) (*store.SubmitForward, error)
}

// ForwardState is the forward of a job uploaded through a submission
// link with a forward address.
type ForwardState struct {
	To       string     `json:"to"`
	Link     string     `json:"link_id"`
	State    string     `json:"state"`
	Attempts int        `json:"attempts"`
	Error    string     `json:"error,omitempty"`
	SentAt   *time.Time `json:"sent_at,omitempty"`
	NextAt   *time.Time `json:"next_attempt_at,omitempty"`
}

func forwardState(f *store.SubmitForward) *ForwardState {
	s := &ForwardState{To: f.To, Link: f.LinkID, State: f.State, Attempts: f.Attempts, Error: f.Error, SentAt: f.SentAt}
	if f.State == store.SubmitForwardPending {
		next := f.NextAt
		s.NextAt = &next
	}
	return s
}

// SubmitURL returns the address of a submission link from the address
// of a share link (ShareURL): /submit/ for /share/.
func SubmitURL(shareURL func(r *http.Request, slug, token string) string) func(r *http.Request, slug, token string) string {
	return func(r *http.Request, slug, token string) string {
		return strings.TrimSuffix(shareURL(r, slug, ""), "/share/") + "/submit/" + token
	}
}

// ValidSubmitLinkName reports whether name (trimmed) can name a link:
// 1 to MaxSubmitLinkName characters the database can hold.
func ValidSubmitLinkName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= MaxSubmitLinkName && store.Storable(name)
}

// SubmitLinkRequest is the body of POST /submit-links.
type SubmitLinkRequest struct {
	Name string `json:"name"`
	Days int    `json:"days,omitempty"`
	// ForwardTo is where the valid invoices uploaded through the link
	// are mailed ("" nowhere).
	ForwardTo string `json:"forward_to,omitempty"`
}

// SubmitLinkPatch is the body of PATCH /submit-links/{id}.
type SubmitLinkPatch struct {
	ForwardTo *string `json:"forward_to"`
}

// SubmitLinkResponse is a submission link. URL, with the token, is only
// in the answer that creates the link.
type SubmitLinkResponse struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	URL          string     `json:"url,omitempty"`
	Hint         string     `json:"hint"`
	CreatedBy    string     `json:"created_by,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	Expired      bool       `json:"expired"`
	Uploads      int64      `json:"uploads"`
	LastUploadAt *time.Time `json:"last_upload_at,omitempty"`
	ForwardTo    string     `json:"forward_to,omitempty"`
}

// SubmitLinkListResponse lists the submission links of a tenant.
type SubmitLinkListResponse struct {
	Links []SubmitLinkResponse `json:"links"`
}

func submitLinkResponse(l *store.SubmitLink, now time.Time) SubmitLinkResponse {
	return SubmitLinkResponse{ID: l.ID, Name: l.Name, Hint: l.Hint, CreatedBy: l.CreatedBy, CreatedAt: l.CreatedAt,
		ExpiresAt: l.ExpiresAt, Expired: !l.Live(now), Uploads: l.Uploads, LastUploadAt: l.LastUse,
		ForwardTo: l.ForwardTo}
}

// createSubmitLink is POST /submit-links.
func (o Options) createSubmitLink(w http.ResponseWriter, r *http.Request) {
	var req SubmitLinkRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the body must be a JSON object with name, and optionally days and forward_to")
		return
	}
	fwd, msg := o.forwardAddress(req.ForwardTo)
	if msg != "" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if !ValidSubmitLinkName(req.Name) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("name: 1 to %d characters", MaxSubmitLinkName))
		return
	}
	if req.Days == 0 {
		req.Days = SubmitDays
	}
	if req.Days < 1 || req.Days > MaxSubmitDays {
		httpx.Error(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("days: a number of 1 to %d", MaxSubmitDays))
		return
	}
	t := tenancy.FromContext(r.Context())
	now := o.Shares.CurrentTime()
	by := shareActor(r)
	token, hash := store.NewSubmitToken()
	l, err := o.SubmitLinks.CreateSubmitLink(r.Context(), t.ID, httpx.NewID(), req.Name, hash, store.SubmitHint(token),
		now.Add(time.Duration(req.Days)*24*time.Hour), by)
	switch {
	case errors.Is(err, store.ErrTooManySubmitLinks):
		httpx.Error(w, http.StatusConflict, "too_many_links", "the tenant has too many submission links; delete those no longer used")
		return
	case errors.Is(err, store.ErrBadSubmitLinkName):
		httpx.Error(w, http.StatusBadRequest, "bad_request", "name: cannot be stored")
		return
	case err != nil:
		o.internal(w, r, err, "creating a submission link", "the submission link could not be created")
		return
	}
	if fwd != "" {
		if err := o.SubmitLinks.SetSubmitLinkForward(r.Context(), t.ID, l.ID, fwd); err != nil {
			o.SubmitLinks.DeleteSubmitLink(context.WithoutCancel(r.Context()), t.ID, l.ID)
			o.internal(w, r, err, "creating a submission link", "the submission link could not be created")
			return
		}
		l.ForwardTo = fwd
	}
	o.auditShare(r, t.ID, by, store.AuditSubmitLinkCreate, l.Name, "link="+l.ID+" expires="+l.ExpiresAt.Format(time.RFC3339)+ForwardDetail(fwd))
	resp := submitLinkResponse(l, now)
	resp.URL = SubmitURL(o.ShareURL)(r, t.Slug, token)
	httpx.JSON(w, http.StatusCreated, resp)
}

// listSubmitLinks is GET /submit-links: the tenant's links, expired ones
// too, newest first.
func (o Options) listSubmitLinks(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	ls, err := o.SubmitLinks.SubmitLinks(r.Context(), t.ID)
	if err != nil {
		o.internal(w, r, err, "listing submission links", "the submission links could not be read")
		return
	}
	now := o.Shares.CurrentTime()
	resp := SubmitLinkListResponse{Links: []SubmitLinkResponse{}}
	for _, l := range ls {
		resp.Links = append(resp.Links, submitLinkResponse(l, now))
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// deleteSubmitLink is DELETE /submit-links/{id}: the link stops working.
func (o Options) deleteSubmitLink(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	id := r.PathValue("id")
	name, err := o.SubmitLinks.DeleteSubmitLink(r.Context(), t.ID, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such submission link")
		return
	case err != nil:
		o.internal(w, r, err, "deleting a submission link", "the submission link could not be deleted", "link_id", id)
		return
	}
	o.auditShare(r, t.ID, shareActor(r), store.AuditSubmitLinkDelete, name, "link="+id)
	w.WriteHeader(http.StatusNoContent)
}

// ForwardsOn reports whether the invoices of submission links can be
// forwarded: by the platform's SMTP server.
func (o Options) ForwardsOn() bool { return o.Notify != nil }

// forwardAddress checks a forward address of a link: the normalised
// address ("" none), or a message why it cannot be taken.
func (o Options) forwardAddress(to string) (string, string) {
	to = store.NormalizeEmail(strings.TrimSpace(to))
	switch {
	case to == "":
		return "", ""
	case !ValidMailAddress(to):
		return "", "forward_to: a plain e-mail address"
	case !o.ForwardsOn():
		return "", "forward_to: forwarding needs the server's SMTP server (notify.smtp_host)"
	}
	return to, ""
}

// ForwardDetail is the audit detail of a link's forward address.
func ForwardDetail(to string) string {
	if to == "" {
		return ""
	}
	return " forward_to=" + to
}

// patchSubmitLink is PATCH /submit-links/{id}: sets or clears (an empty
// string) the forward address of the link.
func (o Options) patchSubmitLink(w http.ResponseWriter, r *http.Request) {
	var req SubmitLinkPatch
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.ForwardTo == nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the body must be a JSON object with forward_to")
		return
	}
	fwd, msg := o.forwardAddress(*req.ForwardTo)
	if msg != "" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	t := tenancy.FromContext(r.Context())
	id := r.PathValue("id")
	l, err := o.SubmitLinks.SubmitLink(r.Context(), t.ID, id)
	if err == nil {
		err = o.SubmitLinks.SetSubmitLinkForward(r.Context(), t.ID, id, fwd)
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such submission link")
		return
	case err != nil:
		o.internal(w, r, err, "changing a submission link", "the submission link could not be changed", "link_id", id)
		return
	}
	detail := "link=" + id + ForwardDetail(fwd)
	if fwd == "" {
		detail += " forward_to=-"
	}
	o.auditShare(r, t.ID, shareActor(r), store.AuditSubmitLinkForward, l.Name, detail)
	l.ForwardTo = fwd
	httpx.JSON(w, http.StatusOK, submitLinkResponse(l, o.Shares.CurrentTime()))
}
