package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// CommentState is a comment on a job in the JSON of the API.
type CommentState struct {
	ID string `json:"id"`
	// Author is the user's e-mail address or "api key <name> (id <id>)".
	Author string    `json:"author"`
	At     time.Time `json:"at"`
	Body   string    `json:"body"`
}

// CommentsResponse is the answer of GET /jobs/{id}/comments.
type CommentsResponse struct {
	Comments []CommentState `json:"comments"`
}

func commentState(c *store.Comment) CommentState {
	return CommentState{ID: c.ID, Author: c.Author, At: c.At, Body: c.Body}
}

// listComments is GET /jobs/{id}/comments: the job's comments, oldest
// first.
func (o Options) listComments(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	cs, err := o.Handled.Comments(r.Context(), j.TenantID, j.ID)
	if err != nil {
		o.internal(w, r, err, "reading a job's comments", "the comments could not be read", "job_id", j.ID)
		return
	}
	resp := CommentsResponse{Comments: []CommentState{}}
	for _, c := range cs {
		resp.Comments = append(resp.Comments, commentState(c))
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// addComment is POST /jobs/{id}/comments with {"body"}: 201 with the
// comment; the user the job is assigned to hears of it by mail.
func (o Options) addComment(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	var req struct {
		Body string `json:"body"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the body must be a JSON object with body")
		return
	}
	t := tenancy.FromContext(r.Context())
	by := shareActor(r)
	c, err := o.Handled.AddComment(r.Context(), t.ID, j.ID, httpx.NewID(), by, req.Body)
	switch {
	case err == nil:
	case errors.Is(err, store.ErrBadComment):
		httpx.Error(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("body: text of 1 to %d bytes", store.MaxCommentBody))
		return
	case errors.Is(err, store.ErrTooManyComments):
		httpx.Error(w, http.StatusConflict, "too_many_comments", fmt.Sprintf("the job has %d comments", store.MaxJobComments))
		return
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such job")
		return
	default:
		o.internal(w, r, err, "adding a comment", "the comment could not be added", "job_id", j.ID)
		return
	}
	o.auditHandled(r, t.ID, by, store.AuditJobComment, j.ID, c.ID)
	MailCommented(r.Context(), o.Handled, o.Notify, o.Log, t, j, c)
	httpx.JSON(w, http.StatusCreated, commentState(c))
}

// UserReader reads a user of a tenant (store.DB.User).
type UserReader interface {
	User(ctx context.Context, tenantID, userID int64) (*store.User, error)
}

// deleteComment is DELETE /jobs/{id}/comments/{comment}: 204 once the
// comment is gone; an API key deletes only its own comments (403
// not_author), the users' ones are deleted in the panel.
func (o Options) deleteComment(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	t := tenancy.FromContext(r.Context())
	by := shareActor(r)
	id := r.PathValue("comment")
	c, err := o.Handled.Comment(r.Context(), t.ID, j.ID, id)
	if err == nil && c.Author != by {
		httpx.Error(w, http.StatusForbidden, "not_author", "an API key deletes only its own comments")
		return
	}
	if err == nil {
		_, err = o.Handled.DeleteComment(r.Context(), t.ID, j.ID, id)
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "no such comment")
		return
	case err != nil:
		o.internal(w, r, err, "deleting a comment", "the comment could not be deleted", "job_id", j.ID)
		return
	}
	o.auditHandled(r, t.ID, by, store.AuditJobCommentDelete, j.ID, id)
	w.WriteHeader(http.StatusNoContent)
}

// MailCommented tells the user the job is assigned to of the comment c,
// unless the user wrote it, is disabled (it may have left: a check is
// kept by a disabled user until handed over), the job is assigned to
// nobody or there is no notifier. A failure is logged.
func MailCommented(ctx context.Context, users UserReader, n *notify.Notifier, log *slog.Logger, t *tenancy.Tenant, j *store.Job, c *store.Comment) {
	if n == nil || j.Assignee == nil || j.Assignee.Email == "" || j.Assignee.Email == c.Author {
		return
	}
	if u, err := users.User(ctx, t.ID, j.Assignee.UserID); err != nil || !u.Enabled {
		if err != nil && !errors.Is(err, store.ErrNotFound) && log != nil {
			log.Warn("mail of a comment", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
		}
		return
	}
	sender := t.Name
	if sender == "" {
		sender = t.Slug
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), assigneeMailTimeout)
	defer cancel()
	m := notify.Commented(MailLanguage(t.Language), sender, j.Assignee.Email, c.Author, j, c.Body, n.JobLink(t.Slug, j.ID))
	if err := n.SendReport(ctx, m); err != nil && log != nil {
		log.Warn("mail of a comment", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
	}
}
