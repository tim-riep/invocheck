package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// HandledStore marks the tenants' checks as handled, assigns them to
// the tenants' users, keeps their comments and reads their history.
type HandledStore interface {
	SetHandled(ctx context.Context, tenantID int64, jobID, by, note string) (*store.Handled, error)
	ClearHandled(ctx context.Context, tenantID int64, jobID string) (bool, error)
	AssignJob(ctx context.Context, tenantID int64, jobID, email, by string) (*store.Assignee, error)
	UnassignJob(ctx context.Context, tenantID int64, jobID string) (bool, error)
	JobHistory(ctx context.Context, tenantID int64, j *store.Job) ([]store.HistoryEntry, error)
	AddComment(ctx context.Context, tenantID int64, jobID, id, author, body string) (*store.Comment, error)
	Comments(ctx context.Context, tenantID int64, jobID string) ([]*store.Comment, error)
	Comment(ctx context.Context, tenantID int64, jobID, id string) (*store.Comment, error)
	DeleteComment(ctx context.Context, tenantID int64, jobID, id string) (*store.Comment, error)
	AddAudit(ctx context.Context, e *store.AuditEvent) error
	UserReader
}

// HandledState is the mark of a handled check in the JSON of a job.
type HandledState struct {
	At time.Time `json:"at"`
	// By is the user's e-mail address or "api key <name> (id <id>)".
	By   string `json:"by"`
	Note string `json:"note,omitempty"`
	// CorrectedBy is the id of the later valid check of the same invoice
	// that marked this one (By is then "check <id>").
	CorrectedBy string `json:"corrected_by,omitempty"`
}

func handledState(h *store.Handled) *HandledState {
	if h == nil {
		return nil
	}
	return &HandledState{At: h.At, By: h.By, Note: h.Note, CorrectedBy: h.CorrectedBy()}
}

// putHandled is PUT /jobs/{id}/handled with an optional body {"note"}:
// the finished job is marked as handled (again), 200 with the mark.
func (o Options) putHandled(w http.ResponseWriter, r *http.Request) {
	// The job first: another tenant's job is 404 whatever the body.
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 16<<10))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the body could not be read")
		return
	}
	if len(body) > 0 {
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "the body must be empty or a JSON object with note")
			return
		}
	}
	t := tenancy.FromContext(r.Context())
	by := shareActor(r)
	h, err := o.Handled.SetHandled(r.Context(), t.ID, j.ID, by, req.Note)
	switch {
	case err == nil:
	case errors.Is(err, store.ErrBadNote):
		httpx.Error(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("note: text of at most %d bytes", store.MaxHandledNote))
		return
	case errors.Is(err, store.ErrNotFinished):
		w.Header().Set("Retry-After", "5")
		httpx.Error(w, http.StatusConflict, "not_done", "the job is not finished yet")
		return
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such job")
		return
	default:
		o.internal(w, r, err, "marking a job as handled", "the job could not be marked", "job_id", j.ID)
		return
	}
	o.auditHandled(r, t.ID, by, store.AuditJobHandled, j.ID, h.Note)
	httpx.JSON(w, http.StatusOK, handledState(h))
}

// deleteHandled is DELETE /jobs/{id}/handled: the job is open again, 204
// (also if it was not marked).
func (o Options) deleteHandled(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	t := tenancy.FromContext(r.Context())
	ok, err := o.Handled.ClearHandled(r.Context(), t.ID, j.ID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such job")
		return
	case err != nil:
		o.internal(w, r, err, "opening a job again", "the job could not be opened again", "job_id", j.ID)
		return
	}
	if ok {
		o.auditHandled(r, t.ID, shareActor(r), store.AuditJobReopen, j.ID, "")
	}
	w.WriteHeader(http.StatusNoContent)
}

func (o Options) auditHandled(r *http.Request, tenantID int64, actor, action, target, detail string) {
	e := &store.AuditEvent{TenantID: tenantID, Actor: actor, Action: action, Target: target, Detail: detail, IP: httpx.ClientAddr(r)}
	if err := o.Handled.AddAudit(context.WithoutCancel(r.Context()), e); err != nil {
		o.Log.Error("audit log", "action", action, "error", err.Error())
	}
}
