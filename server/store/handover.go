package store

import (
	"context"
	"database/sql"
	"errors"
)

// Hand-over: a user of the tenant leaves, goes on holiday or is
// disabled, and its open checks and the sellers it is responsible for
// go to another user (or to nobody) at once, rather than one by one.

// Work is what a user of the tenant has to deal with.
type Work struct {
	// Open counts the checks assigned to the user that are not handled.
	Open int
	// Sellers counts the seller contacts the user is responsible for.
	Sellers int
}

// UsersWork is the work of each of the tenant's users that has some, by
// user id.
func (d *DB) UsersWork(ctx context.Context, tenantID int64) (map[int64]Work, error) {
	out := map[int64]Work{}
	rows, err := d.sql.QueryContext(ctx, `SELECT assignee_id, count(*) FROM jobs
		WHERE tenant_id = ? AND assignee_id <> 0 AND handled_at = 0 GROUP BY assignee_id`, tenantID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return nil, err
		}
		w := out[id]
		w.Open = n
		out[id] = w
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = d.sql.QueryContext(ctx, `SELECT assignee_id, count(*) FROM seller_contacts
		WHERE tenant_id = ? AND assignee_id <> 0 GROUP BY assignee_id`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		w := out[id]
		w.Sellers = n
		out[id] = w
	}
	return out, rows.Err()
}

// HandOver is the outcome of HandOverWork.
type HandOver struct {
	// To is the user that got the work (nil: nobody).
	To *User
	// Jobs are the ids of the checks handed over, oldest first.
	Jobs []string
	// Sellers counts the seller contacts handed over.
	Sellers int
}

// HandOverWork gives the open (not handled) checks assigned to the
// tenant's user from, and the seller contacts it is responsible for, to
// the enabled user with the address to, by by (assigned now, by by);
// with to "" they become nobody's. ErrNotFound: no such user from;
// ErrBadAssignee: no enabled user of the tenant has the address to, or
// it is from itself.
func (d *DB) HandOverWork(ctx context.Context, tenantID, from int64, to, by string) (*HandOver, error) {
	if tenantID == Platform || !Storable(by) {
		return nil, ErrNotFound
	}
	h := &HandOver{}
	err := d.tx(ctx, func(tx *dbTx) error {
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM users WHERE id = ? AND tenant_id = ?`, from, tenantID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var toID int64
		if to != "" {
			if !Storable(to) {
				return ErrBadAssignee
			}
			// The user is locked, so a disable at once waits and does
			// not leave the work with a disabled user.
			lock := ""
			if d.sql.pg {
				lock = " FOR UPDATE"
			}
			u, err := scanUser(tx.QueryRowContext(ctx, `SELECT `+userCols+` FROM users
				WHERE tenant_id = ? AND email = ?`+lock, tenantID, NormalizeEmail(to)))
			if errors.Is(err, ErrNotFound) || errors.Is(err, sql.ErrNoRows) || (err == nil && (!u.Enabled || u.ID == from)) {
				return ErrBadAssignee
			}
			if err != nil {
				return err
			}
			h.To, toID = u, u.ID
		}
		rows, err := tx.QueryContext(ctx, `SELECT id FROM jobs WHERE tenant_id = ? AND assignee_id = ? AND handled_at = 0
			ORDER BY created_at, id`, tenantID, from)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			h.Jobs = append(h.Jobs, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		at, who := d.now(), by
		if toID == 0 {
			at, who = 0, ""
		}
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET assignee_id = ?, assigned_at = ?, assigned_by = ?
			WHERE tenant_id = ? AND assignee_id = ? AND handled_at = 0`, toID, at, who, tenantID, from); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE seller_contacts SET assignee_id = ?, updated_by = ?, updated_at = ?
			WHERE tenant_id = ? AND assignee_id = ?`, toID, by, d.now(), tenantID, from)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		h.Sellers = int(n)
		return err
	})
	if err != nil {
		return nil, err
	}
	return h, nil
}
