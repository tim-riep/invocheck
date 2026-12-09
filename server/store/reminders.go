package store

import (
	"context"
	"database/sql"
	"errors"
)

// UserReminder says whether the tenant's user gets the reminder of its
// open checks (SetUserReminder). ErrNotFound: no such user.
func (d *DB) UserReminder(ctx context.Context, tenantID, userID int64) (bool, error) {
	var on int64
	err := d.sql.QueryRowContext(ctx, `SELECT reminder FROM users WHERE id = ? AND coalesce(tenant_id, 0) = ?`, userID, tenantID).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return on != 0, err
}

// SetUserReminder turns the reminder of the tenant's user on or off: a
// mail each weekday morning of the checks assigned to it and not
// handled. Only users of a tenant have one. ErrNotFound: no such user.
func (d *DB) SetUserReminder(ctx context.Context, tenantID, userID int64, on bool) error {
	if tenantID == Platform {
		return ErrNotFound
	}
	v := 0
	if on {
		v = 1
	}
	res, err := d.sql.ExecContext(ctx, `UPDATE users SET reminder = ? WHERE id = ? AND tenant_id = ?`, v, userID, tenantID)
	return affected(res, err)
}

// ReminderUsers lists the tenant's enabled users who want the reminder
// of their open checks, by e-mail address.
func (d *DB) ReminderUsers(ctx context.Context, tenantID int64) ([]*User, error) {
	if tenantID == Platform {
		return nil, nil
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT `+userCols+` FROM users WHERE tenant_id = ? AND reminder <> 0 AND enabled = ? ORDER BY email`, tenantID, true)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var us []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		us = append(us, u)
	}
	return us, rows.Err()
}

// OpenAssigned returns the tenant's checks assigned to the user and not
// handled, which are still in the buffer (not past their expiry), the
// oldest first, at most limit of them, and how many there are in all.
func (d *DB) OpenAssigned(ctx context.Context, tenantID, userID int64, limit int) ([]*Job, int, error) {
	now := d.now()
	where := `WHERE j.tenant_id = ? AND j.assignee_id = ? AND j.handled_at = 0 AND j.state <> ? AND NOT ` + pastExpiry
	args := []any{tenantID, userID, StateExpired, now}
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
