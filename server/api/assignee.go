package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// AssigneeState is the user a check is assigned to, in the JSON of a
// job.
type AssigneeState struct {
	// Email is the user's e-mail address.
	Email string    `json:"email"`
	At    time.Time `json:"at"`
	// By is the user or "api key <name> (id <id>)" who assigned it.
	By string `json:"by"`
}

func assigneeState(a *store.Assignee) *AssigneeState {
	if a == nil {
		return nil
	}
	return &AssigneeState{Email: a.Email, At: a.At, By: a.By}
}

// putAssignee is PUT /jobs/{id}/assignee with {"email"}: the job is
// assigned to the tenant's enabled user with this address, 200 with the
// assignee.
func (o Options) putAssignee(w http.ResponseWriter, r *http.Request) {
	// The job first: another tenant's job is 404 whatever the body.
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.Email == "" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the body must be a JSON object with email")
		return
	}
	t := tenancy.FromContext(r.Context())
	by := shareActor(r)
	a, err := o.Handled.AssignJob(r.Context(), t.ID, j.ID, req.Email, by)
	switch {
	case err == nil:
	case errors.Is(err, store.ErrBadAssignee):
		httpx.Error(w, http.StatusBadRequest, "no_such_user", "email: no enabled user of the tenant has this address")
		return
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such job")
		return
	default:
		o.internal(w, r, err, "assigning a job", "the job could not be assigned", "job_id", j.ID)
		return
	}
	o.auditHandled(r, t.ID, by, store.AuditJobAssign, j.ID, a.Email)
	MailAssignee(r.Context(), o.Notify, o.Log, t, j, a)
	httpx.JSON(w, http.StatusOK, assigneeState(a))
}

// deleteAssignee is DELETE /jobs/{id}/assignee: the job is nobody's, 204
// (also if it was not assigned).
func (o Options) deleteAssignee(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	t := tenancy.FromContext(r.Context())
	ok, err := o.Handled.UnassignJob(r.Context(), t.ID, j.ID)
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such job")
		return
	case err != nil:
		o.internal(w, r, err, "unassigning a job", "the job could not be unassigned", "job_id", j.ID)
		return
	}
	if ok {
		var was string
		if j.Assignee != nil {
			was = j.Assignee.Email
		}
		o.auditHandled(r, t.ID, shareActor(r), store.AuditJobUnassign, j.ID, was)
	}
	w.WriteHeader(http.StatusNoContent)
}

// assigneeMailTimeout bounds the mail to an assignee.
const assigneeMailTimeout = 15 * time.Second

// MailAssignee tells the user a check was assigned to, by the platform's
// SMTP server (none if n is nil, the user assigned it to itself, or j,
// read before the assignment, was assigned to the same user already: a
// repeated PUT mails once): the invoice's facts and a link to the check
// in the panel. A failure is logged, the assignment stays.
func MailAssignee(ctx context.Context, n *notify.Notifier, log *slog.Logger, t *tenancy.Tenant, j *store.Job, a *store.Assignee) {
	if n == nil || a.Email == "" || a.Email == a.By || (j.Assignee != nil && j.Assignee.UserID == a.UserID) {
		return
	}
	sender := t.Name
	if sender == "" {
		sender = t.Slug
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), assigneeMailTimeout)
	defer cancel()
	m := notify.Assigned(MailLanguage(t.Language), sender, a.Email, a.By, j, n.JobLink(t.Slug, j.ID))
	if err := n.SendReport(ctx, m); err != nil && log != nil {
		log.Warn("mail to the assignee", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
	}
}
