package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// Handled is the mark of a check that a user of the tenant (or an API
// key) dealt with, such as an invalid invoice sent back to its supplier.
type Handled struct {
	At time.Time
	// By is the user's e-mail address or "api key <name>".
	By string
	// Note is the user's note, at most MaxHandledNote bytes.
	Note string
}

// Values of JobFilter.Handled.
const (
	HandledOnly = "yes"
	HandledNone = "no"
)

// MaxHandledNote is the longest note of a handled check, in bytes.
const MaxHandledNote = 1000

// ErrBadNote: the note of a handled check is too long or not text.
var ErrBadNote = errors.New("the note is too long or not text")

// ErrNotFinished: the check is queued or running, so it cannot be marked
// as handled yet.
var ErrNotFinished = errors.New("the check is not finished")

// SetHandled marks the tenant's finished check as handled by by, now,
// with the note (trimmed; ErrBadNote if longer than MaxHandledNote or not
// UTF-8); a check marked already gets the new mark. ErrNotFound: no such
// check; ErrNotFinished: it is queued or running.
func (d *DB) SetHandled(ctx context.Context, tenantID int64, jobID, by, note string) (*Handled, error) {
	note = strings.TrimSpace(note)
	if len(note) > MaxHandledNote || !utf8.ValidString(note) || !Storable(note) || !Storable(by) {
		return nil, ErrBadNote
	}
	if !Storable(jobID) {
		return nil, ErrNotFound
	}
	h := &Handled{At: time.Unix(d.now(), 0).UTC(), By: by, Note: note}
	res, err := d.sql.ExecContext(ctx, `UPDATE jobs SET handled_at = ?, handled_by = ?, handled_note = ?
		WHERE tenant_id = ? AND id = ? AND state NOT IN ('queued', 'running')`, h.At.Unix(), by, note, tenantID, jobID)
	err = affected(res, err)
	if errors.Is(err, ErrNotFound) {
		var state string
		err = d.sql.QueryRowContext(ctx, `SELECT state FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, jobID).Scan(&state)
		switch {
		case err == nil:
			return nil, ErrNotFinished
		case errors.Is(err, sql.ErrNoRows):
			return nil, ErrNotFound
		}
	}
	if err != nil {
		return nil, err
	}
	return h, nil
}

// ClearHandled opens the tenant's check again; false if it was not
// marked. ErrNotFound: no such check.
func (d *DB) ClearHandled(ctx context.Context, tenantID int64, jobID string) (bool, error) {
	if !Storable(jobID) {
		return false, ErrNotFound
	}
	var at int64
	err := d.sql.QueryRowContext(ctx, `SELECT handled_at FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, jobID).Scan(&at)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, ErrNotFound
		}
		return false, err
	}
	if at == 0 {
		return false, nil
	}
	res, err := d.sql.ExecContext(ctx, `UPDATE jobs SET handled_at = 0, handled_by = '', handled_note = ''
		WHERE tenant_id = ? AND id = ? AND handled_at <> 0`, tenantID, jobID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
