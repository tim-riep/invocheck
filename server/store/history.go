package store

import (
	"context"
	"sort"
	"strings"
	"time"
)

// HistoryEntry is a step in the history of a check: what happened to it,
// when and by whom.
type HistoryEntry struct {
	At time.Time
	// Kind is a History* constant or the action of an audit event
	// (AuditJobHandled, AuditReportMail, ...).
	Kind string
	// Actor is the user's e-mail address, "api key <name> (id <id>)",
	// "system" or "cli"; "" for the steps of the check itself and for a
	// platform administrator's (Admin).
	Actor string
	// Detail is more about it: the mode, the verdict, a note, an
	// address.
	Detail string
	// CommentID is the id of the comment of a HistoryComment entry.
	CommentID string
	// Admin marks a step done by a platform administrator.
	Admin bool
}

// Kinds of HistoryEntry besides audit actions.
const (
	HistoryReceived = "received" // Detail: the mode, or the origin mail or link
	HistoryStarted  = "started"
	HistoryFinished = "finished" // Detail: the verdict
	HistoryFailed   = "failed"   // Detail: the error
	// HistoryCorrected: marked as handled by a later valid check of the
	// same invoice (Detail: its id).
	HistoryCorrected = "corrected"
	// HistorySellerAssigned: assigned when it ended to the user
	// responsible for its seller (Detail: "<user> (<seller>)").
	HistorySellerAssigned = "seller_assigned"
)

// historyActions are the audit actions whose target is a job's id.
var historyActions = []string{
	AuditJobHandled, AuditJobReopen, AuditJobAssign, AuditJobUnassign,
	AuditReportMail, AuditShareCreate, AuditShareRevoke, AuditCallbackRedeliver,
	AuditJobCommentDelete,
}

// MaxHistory is the most audit events a check's history shows (its
// newest).
const MaxHistory = 200

// JobHistory returns the history of the tenant's check j, oldest first:
// its own steps (received, started, finished) from the job, what people
// and API keys did to it from the audit log, and the marks the server
// set by itself (handled by a correction, assigned by the seller), and
// the comments on it (HistoryComment).
// Admin entries have no actor; no entry has an IP address.
func (d *DB) JobHistory(ctx context.Context, tenantID int64, j *Job) ([]HistoryEntry, error) {
	var hs []HistoryEntry
	how := j.MeasureMode()
	if j.Origin == OriginLink {
		how = OriginLink
	}
	hs = append(hs, HistoryEntry{At: j.CreatedAt, Kind: HistoryReceived, Detail: how})
	if j.StartedAt != nil && j.Mode != ModeSync {
		hs = append(hs, HistoryEntry{At: *j.StartedAt, Kind: HistoryStarted})
	}
	if j.FinishedAt != nil {
		if j.Error != "" || j.State == StateFailed {
			hs = append(hs, HistoryEntry{At: *j.FinishedAt, Kind: HistoryFailed, Detail: j.Error})
		} else {
			hs = append(hs, HistoryEntry{At: *j.FinishedAt, Kind: HistoryFinished, Detail: j.Summary.Verdict})
		}
	}
	if id := j.Handled.CorrectedBy(); id != "" {
		hs = append(hs, HistoryEntry{At: j.Handled.At, Kind: HistoryCorrected, Detail: id})
	}
	if a := j.Assignee; a != nil {
		if seller, ok := strings.CutPrefix(a.By, SellerAssignedPrefix); ok {
			hs = append(hs, HistoryEntry{At: a.At, Kind: HistorySellerAssigned, Detail: a.Email + " (" + seller + ")"})
		}
	}
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(historyActions)), ", ")
	args := []any{tenantID, j.ID}
	for _, a := range historyActions {
		args = append(args, a)
	}
	args = append(args, MaxHistory)
	rows, err := d.sql.QueryContext(ctx, `SELECT at, actor, action, detail, by_admin FROM audit_log
		WHERE tenant_id = ? AND target = ? AND action IN (`+marks+`)
		ORDER BY id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var audit []HistoryEntry
	for rows.Next() {
		var h HistoryEntry
		var at int64
		if err := rows.Scan(&at, &h.Actor, &h.Kind, &h.Detail, &h.Admin); err != nil {
			return nil, err
		}
		h.At = time.Unix(at, 0).UTC()
		if h.Admin {
			h.Actor = ""
		}
		audit = append(audit, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := len(audit) - 1; i >= 0; i-- { // oldest first, after the job's own steps of the same second
		hs = append(hs, audit[i])
	}
	cs, err := d.Comments(ctx, tenantID, j.ID)
	if err != nil {
		return nil, err
	}
	for _, c := range cs {
		hs = append(hs, HistoryEntry{At: c.At, Kind: HistoryComment, Actor: c.Author, Detail: c.Body, CommentID: c.ID})
	}
	sort.SliceStable(hs, func(a, b int) bool { return hs[a].At.Before(hs[b].At) })
	return hs, nil
}
