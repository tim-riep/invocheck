package store

import (
	"context"
	"database/sql"
	"errors"
)

// ErrBadReminder: SetUserReminder got an unknown level.
var ErrBadReminder = errors.New("unknown reminder")

// What a user of a tenant is reminded of each weekday morning
// (SetUserReminder).
const (
	ReminderOff  = 0 // no reminder
	ReminderMine = 1 // the checks assigned to the user and not handled
	// ReminderUnassigned: the user's own open checks and the tenant's
	// open invalid or rejected checks assigned to nobody (OpenUnassigned).
	ReminderUnassigned = 2
)

// UserReminder is what the tenant's user is reminded of (ReminderOff,
// ReminderMine or ReminderUnassigned). ErrNotFound: no such user.
func (d *DB) UserReminder(ctx context.Context, tenantID, userID int64) (int, error) {
	var level int
	err := d.sql.QueryRowContext(ctx, `SELECT reminder FROM users WHERE id = ? AND coalesce(tenant_id, 0) = ?`, userID, tenantID).Scan(&level)
	if errors.Is(err, sql.ErrNoRows) {
		return ReminderOff, ErrNotFound
	}
	return level, err
}

// SetUserReminder sets what the tenant's user is reminded of in a mail
// each weekday morning: nothing (ReminderOff), the checks assigned to it
// and not handled (ReminderMine), or those and the open invalid checks
// of the tenant that nobody is responsible for (ReminderUnassigned).
// Only users of a tenant have one. ErrNotFound: no such user;
// ErrBadReminder: another level.
func (d *DB) SetUserReminder(ctx context.Context, tenantID, userID int64, level int) error {
	if level < ReminderOff || level > ReminderUnassigned {
		return ErrBadReminder
	}
	if tenantID == Platform {
		return ErrNotFound
	}
	res, err := d.sql.ExecContext(ctx, `UPDATE users SET reminder = ? WHERE id = ? AND tenant_id = ?`, level, userID, tenantID)
	return affected(res, err)
}

// ReminderUser is a user who wants a reminder, and of what.
type ReminderUser struct {
	*User
	Reminder int // ReminderMine or ReminderUnassigned
}

// ReminderUsers lists the tenant's enabled users who want a reminder,
// by e-mail address.
func (d *DB) ReminderUsers(ctx context.Context, tenantID int64) ([]ReminderUser, error) {
	if tenantID == Platform {
		return nil, nil
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT `+userCols+`, reminder FROM users WHERE tenant_id = ? AND reminder <> 0 AND enabled = ? ORDER BY email`, tenantID, true)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var us []ReminderUser
	for rows.Next() {
		var level int
		u, err := scanUser(scanTail{rows, []any{&level}})
		if err != nil {
			return nil, err
		}
		us = append(us, ReminderUser{u, level})
	}
	return us, rows.Err()
}

// OpenUnassigned returns the tenant's checks that ended invalid or
// rejected (VerdictProblem), are
// not handled and assigned to nobody, which are still in the buffer, the
// oldest first, at most limit of them, and how many there are in all:
// the panel's open invalid checks without anyone responsible.
func (d *DB) OpenUnassigned(ctx context.Context, tenantID int64, limit int) ([]*Job, int, error) {
	where := `WHERE j.tenant_id = ? AND j.assignee_id = 0 AND j.handled_at = 0 AND j.state = ? AND j.verdict IN ('invalid', 'reject') AND NOT ` + pastExpiry
	return d.openJobs(ctx, where, []any{tenantID, StateDone, d.now()}, limit)
}

// OpenAssigned returns the tenant's checks assigned to the user and not
// handled, which are still in the buffer (not past their expiry), the
// oldest first, at most limit of them, and how many there are in all.
func (d *DB) OpenAssigned(ctx context.Context, tenantID, userID int64, limit int) ([]*Job, int, error) {
	where := `WHERE j.tenant_id = ? AND j.assignee_id = ? AND j.handled_at = 0 AND j.state <> ? AND NOT ` + pastExpiry
	return d.openJobs(ctx, where, []any{tenantID, userID, StateExpired, d.now()}, limit)
}

// openJobs returns the jobs of where with args, the oldest first, at
// most limit of them, and how many there are in all.
func (d *DB) openJobs(ctx context.Context, where string, args []any, limit int) ([]*Job, int, error) {
	var total int
	if err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs j `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 || limit <= 0 {
		return nil, total, nil
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT `+jobCols+jobFrom+where+` ORDER BY j.created_at, j.id LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, 0, err
	}
	js, err := collectJobs(rows)
	return js, total, err
}
