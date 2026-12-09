package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// The actions of a bulk change of checks.
const (
	BulkHandle   = "handle"
	BulkReopen   = "reopen"
	BulkAssign   = "assign"
	BulkUnassign = "unassign"
	BulkDelete   = "delete"
	BulkComment  = "comment"
)

// BulkActions are the actions of a bulk change, in the panel's order.
var BulkActions = []string{BulkHandle, BulkReopen, BulkAssign, BulkUnassign, BulkComment, BulkDelete}

// MaxBulk is the most checks one bulk change takes.
const MaxBulk = 200

// The results of a check in a bulk change.
const (
	BulkDone      = "done"      // changed
	BulkUnchanged = "unchanged" // already so
	BulkNotFound  = "not_found" // no such check of the tenant
	BulkExpired   = "expired"   // its files are deleted
	BulkNotDone   = "not_done"  // queued or running, cannot be handled yet
	// BulkTooManyComments: the check has store.MaxJobComments comments.
	BulkTooManyComments = "too_many_comments"
)

// ErrBadBulk: the bulk change has no checks, too many, or an unknown
// action.
var ErrBadBulk = errors.New("bad bulk change")

// BulkItem is the result of a check in a bulk change.
type BulkItem struct {
	ID     string `json:"id"`
	Result string `json:"result"`
}

// BulkResult is the outcome of a bulk change.
type BulkResult struct {
	// Done counts the checks changed.
	Done    int        `json:"done"`
	Results []BulkItem `json:"results"`
}

// Bulk changes several checks of a tenant at once, for the API and the
// tenant panel.
type Bulk struct {
	Jobs   *jobs.Manager
	Store  HandledStore
	Notify *notify.Notifier
	Log    *slog.Logger
	// Audit records a change (action, job id, detail).
	Audit func(action, target, detail string)
}

// Run applies the action to the tenant's checks ids (duplicates once,
// in order) as by: handle marks each finished check as handled with the
// note (one handled already keeps its mark and is unchanged), reopen
// opens it again, assign gives it to the enabled user with
// the address email, unassign makes it nobody's, delete removes it with
// its files in any state (also expired, like DELETE /jobs/{id}), comment
// adds the note as a comment by by to each check (also expired; one
// with store.MaxJobComments comments gets too_many_comments). Each check gets its
// result; an assignee gets one mail for all the checks newly given to it
// (a bulk comment mails nobody: one mail per check would flood the
// assignees). ErrBadBulk, store.ErrBadNote, store.ErrBadComment and
// store.ErrBadAssignee refuse the whole
// change before any check is changed; another error stops it after the
// checks changed so far.
func (b Bulk) Run(ctx context.Context, t *tenancy.Tenant, by, action string, ids []string, note, email string) (*BulkResult, error) {
	seen := make(map[string]bool, len(ids))
	var list []string
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			list = append(list, id)
		}
	}
	known := false
	for _, a := range BulkActions {
		known = known || a == action
	}
	if !known || len(list) == 0 || len(list) > MaxBulk {
		return nil, ErrBadBulk
	}
	if action == BulkHandle && !store.ValidHandledNote(note) {
		return nil, store.ErrBadNote
	}
	if action == BulkComment && !store.ValidComment(note) {
		return nil, store.ErrBadComment
	}
	res := &BulkResult{Results: make([]BulkItem, 0, len(list))}
	var mailed []*store.Job
	var assignee *store.Assignee
	for _, id := range list {
		r, err := b.one(ctx, t, by, action, id, note, email)
		if err != nil {
			// Note and user are the same for all the checks: the first
			// check refuses them before anything changed.
			if errors.Is(err, store.ErrBadNote) || errors.Is(err, store.ErrBadAssignee) {
				if res.Done == 0 {
					return nil, err
				}
			}
			return res, err
		}
		if r.a != nil {
			assignee = r.a
			if r.mail {
				mailed = append(mailed, r.j)
			}
		}
		if r.result == BulkDone {
			res.Done++
		}
		res.Results = append(res.Results, BulkItem{ID: id, Result: r.result})
	}
	if len(mailed) > 0 && b.Notify != nil && assignee.Email != by {
		sender := t.Name
		if sender == "" {
			sender = t.Slug
		}
		mctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), assigneeMailTimeout)
		defer cancel()
		m := notify.AssignedMany(MailLanguage(t.Language), sender, assignee.Email, by, mailed,
			b.Notify.MyChecksLink(t.Slug), b.Notify.JobLink(t.Slug, mailed[0].ID))
		if err := b.Notify.SendReport(mctx, m); err != nil && b.Log != nil {
			b.Log.Warn("mail to the assignee", "tenant", t.Slug, "checks", len(mailed), "error", err.Error())
		}
	}
	return res, nil
}

type bulkOne struct {
	result string
	j      *store.Job
	a      *store.Assignee
	mail   bool
}

func (b Bulk) one(ctx context.Context, t *tenancy.Tenant, by, action, id, note, email string) (bulkOne, error) {
	if action == BulkDelete {
		err := b.Jobs.Delete(ctx, t.ID, id)
		switch {
		case errors.Is(err, jobs.ErrNotFound):
			return bulkOne{result: BulkNotFound}, nil
		case err != nil:
			return bulkOne{}, err
		}
		b.Audit(store.AuditJobDelete, id, "")
		return bulkOne{result: BulkDone}, nil
	}
	if action == BulkComment {
		c, err := b.Store.AddComment(ctx, t.ID, id, httpx.NewID(), by, note)
		switch {
		case errors.Is(err, store.ErrTooManyComments):
			return bulkOne{result: BulkTooManyComments}, nil
		case err != nil:
			return b.gone(err)
		}
		b.Audit(store.AuditJobComment, id, c.ID)
		return bulkOne{result: BulkDone}, nil
	}
	j, err := b.Jobs.Get(ctx, t.ID, id)
	switch {
	case errors.Is(err, jobs.ErrNotFound):
		return bulkOne{result: BulkNotFound}, nil
	case errors.Is(err, jobs.ErrExpired):
		return bulkOne{result: BulkExpired}, nil
	case err != nil:
		return bulkOne{}, err
	}
	var changed bool
	switch action {
	case BulkHandle:
		if j.Handled != nil {
			// Its mark stays: who handled it, the note, a correction.
			return bulkOne{result: BulkUnchanged}, nil
		}
		h, err := b.Store.SetHandled(ctx, t.ID, id, by, note)
		switch {
		case errors.Is(err, store.ErrNotFinished):
			return bulkOne{result: BulkNotDone}, nil
		case err != nil:
			return b.gone(err)
		}
		changed = true
		b.Audit(store.AuditJobHandled, id, h.Note)
	case BulkReopen:
		changed, err = b.Store.ClearHandled(ctx, t.ID, id)
		if err != nil {
			return b.gone(err)
		}
		if changed {
			b.Audit(store.AuditJobReopen, id, "")
		}
	case BulkAssign:
		a, err := b.Store.AssignJob(ctx, t.ID, id, email, by)
		if err != nil {
			return b.gone(err)
		}
		// AssignJob also takes a check assigned to the same user (and
		// sets who and when); that counts as unchanged and mails nothing.
		changed = j.Assignee == nil || j.Assignee.UserID != a.UserID
		if changed {
			b.Audit(store.AuditJobAssign, id, a.Email)
		}
		r := bulkOne{result: BulkUnchanged, j: j, a: a, mail: changed}
		if changed {
			r.result = BulkDone
		}
		return r, nil
	case BulkUnassign:
		changed, err = b.Store.UnassignJob(ctx, t.ID, id)
		if err != nil {
			return b.gone(err)
		}
		if changed {
			var was string
			if j.Assignee != nil {
				was = j.Assignee.Email
			}
			b.Audit(store.AuditJobUnassign, id, was)
		}
	}
	if changed {
		return bulkOne{result: BulkDone}, nil
	}
	return bulkOne{result: BulkUnchanged}, nil
}

// gone is a check deleted between reading and changing it, or the error.
func (b Bulk) gone(err error) (bulkOne, error) {
	if errors.Is(err, store.ErrNotFound) {
		return bulkOne{result: BulkNotFound}, nil
	}
	return bulkOne{}, err
}

// bulkJobs is POST /jobs/bulk with {"action", "ids", "note", "email"}:
// the action on each of the checks, 200 with each check's result.
func (o Options) bulkJobs(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string   `json:"action"`
		IDs    []string `json:"ids"`
		Note   string   `json:"note"`
		Email  string   `json:"email"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the body must be a JSON object with action and ids")
		return
	}
	if req.Action == BulkComment && req.Note == "" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "note: the text of the comment")
		return
	}
	if req.Action == BulkAssign && req.Email == "" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "email: the user to assign the checks to")
		return
	}
	t := tenancy.FromContext(r.Context())
	by := shareActor(r)
	b := Bulk{Jobs: o.Jobs, Store: o.Handled, Notify: o.Notify, Log: o.Log,
		Audit: func(action, target, detail string) { o.auditHandled(r, t.ID, by, action, target, detail) }}
	res, err := b.Run(r.Context(), t, by, req.Action, req.IDs, req.Note, req.Email)
	switch {
	case err == nil:
	case errors.Is(err, ErrBadBulk):
		httpx.Error(w, http.StatusBadRequest, "bad_request",
			fmt.Sprintf("action: one of handle, reopen, assign, unassign, comment, delete; ids: 1 to %d job ids", MaxBulk))
		return
	case errors.Is(err, store.ErrBadNote):
		httpx.Error(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("note: text of at most %d bytes", store.MaxHandledNote))
		return
	case errors.Is(err, store.ErrBadComment):
		httpx.Error(w, http.StatusBadRequest, "bad_request", fmt.Sprintf("note: the comment, text of 1 to %d bytes", store.MaxCommentBody))
		return
	case errors.Is(err, store.ErrBadAssignee):
		httpx.Error(w, http.StatusBadRequest, "no_such_user", "email: no enabled user of the tenant has this address")
		return
	default:
		o.internal(w, r, err, "changing jobs in bulk", "the jobs could not all be changed", "tenant", t.Slug)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}
