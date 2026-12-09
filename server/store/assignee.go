package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Assignee is the user of the tenant a check is assigned to, to deal
// with it.
type Assignee struct {
	UserID int64
	// Email is the user's address ("" if the user is gone).
	Email string
	At    time.Time
	// By is the e-mail address of the user who assigned the check, or
	// "api key <name> (id <id>)".
	By string
}

// Values of JobFilter.Assignee besides a user's e-mail address.
const (
	AssigneeNone = "none" // the checks assigned to nobody
	AssigneeAny  = "any"  // the checks assigned to somebody
)

// ErrBadAssignee: no enabled user of the tenant has the address.
var ErrBadAssignee = errors.New("no enabled user of the tenant has this address")

// AssignJob assigns the tenant's check to its enabled user with the
// address email, by by (a check assigned already gets the new
// assignee; one assigned to the same user keeps who assigned it and
// when, such as the seller contact of an automatic assignment).
// ErrBadAssignee: no such enabled user; ErrNotFound: no such
// check.
func (d *DB) AssignJob(ctx context.Context, tenantID int64, jobID, email, by string) (*Assignee, error) {
	if tenantID == Platform || !Storable(jobID) {
		return nil, ErrNotFound
	}
	if !Storable(by) {
		return nil, ErrBadAssignee
	}
	u, err := d.UserByEmail(ctx, tenantID, email)
	if errors.Is(err, ErrNotFound) || (err == nil && !u.Enabled) {
		return nil, ErrBadAssignee
	}
	if err != nil {
		return nil, err
	}
	a := &Assignee{UserID: u.ID, Email: u.Email, At: time.Unix(d.now(), 0).UTC(), By: by}
	// The user is checked again in the update, so a user disabled in
	// between is not assigned.
	res, err := d.sql.ExecContext(ctx, `UPDATE jobs SET assignee_id = ?,
		assigned_at = CASE WHEN assignee_id = ? THEN assigned_at ELSE ? END,
		assigned_by = CASE WHEN assignee_id = ? THEN assigned_by ELSE ? END
		WHERE tenant_id = ? AND id = ? AND EXISTS (SELECT 1 FROM users u WHERE u.id = ? AND u.tenant_id = ? AND u.enabled = ?)`,
		u.ID, u.ID, a.At.Unix(), u.ID, by, tenantID, jobID, u.ID, tenantID, true)
	err = affected(res, err)
	if errors.Is(err, ErrNotFound) {
		var one int
		err = d.sql.QueryRowContext(ctx, `SELECT 1 FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, jobID).Scan(&one)
		switch {
		case err == nil:
			return nil, ErrBadAssignee
		case errors.Is(err, sql.ErrNoRows):
			return nil, ErrNotFound
		}
	}
	if err != nil {
		return nil, err
	}
	// Who and when as kept, for a check assigned to the user before.
	var at int64
	if err := d.sql.QueryRowContext(ctx, `SELECT assigned_at, assigned_by FROM jobs WHERE tenant_id = ? AND id = ?`,
		tenantID, jobID).Scan(&at, &a.By); err != nil {
		return nil, err
	}
	a.At = time.Unix(at, 0).UTC()
	return a, nil
}

// UnassignJob makes the tenant's check nobody's; false if it was not
// assigned. ErrNotFound: no such check.
func (d *DB) UnassignJob(ctx context.Context, tenantID int64, jobID string) (bool, error) {
	if !Storable(jobID) {
		return false, ErrNotFound
	}
	var id int64
	err := d.sql.QueryRowContext(ctx, `SELECT assignee_id FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, jobID).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, ErrNotFound
		}
		return false, err
	}
	if id == 0 {
		return false, nil
	}
	res, err := d.sql.ExecContext(ctx, `UPDATE jobs SET assignee_id = 0, assigned_at = 0, assigned_by = ''
		WHERE tenant_id = ? AND id = ? AND assignee_id <> 0`, tenantID, jobID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// assigneeWhere is the condition of JobFilter.Assignee with its
// arguments; "" for none.
func assigneeWhere(tenantID int64, a string) (string, []any) {
	switch a {
	case "":
		return "", nil
	case AssigneeNone:
		return "j.assignee_id = 0", nil
	case AssigneeAny:
		return "j.assignee_id <> 0", nil
	}
	return "j.assignee_id <> 0 AND j.assignee_id = (SELECT u.id FROM users u WHERE u.tenant_id = ? AND u.email = ?)",
		[]any{tenantID, NormalizeEmail(a)}
}

// SellerAssignedPrefix starts Assignee.By of a check assigned when it
// ended, by the seller contact of its seller; the seller's name follows.
const SellerAssignedPrefix = "seller contact "

// assignBySeller assigns a check that ended invalid or rejected, and is
// nobody's, to the user responsible for its seller (the tenant's seller
// contact of the invoice's seller, SellerContact.AssigneeID), if that
// user is enabled; by SellerAssignedPrefix and the contact's name.
func (d *DB) assignBySeller(ctx context.Context, tx *dbTx, tenantID int64, id, state string, s Summary) error {
	if state != StateDone || (s.Verdict != "invalid" && s.Verdict != "reject") {
		return nil
	}
	key := SellerKey(s.Invoice.clean().Seller)
	if key == "" || !Storable(key) {
		return nil
	}
	var user int64
	var name string
	err := tx.QueryRowContext(ctx, `SELECT c.assignee_id, c.name FROM seller_contacts c
		JOIN users u ON u.id = c.assignee_id AND u.tenant_id = c.tenant_id AND u.enabled = ?
		WHERE c.tenant_id = ? AND c.name_key = ? AND c.assignee_id <> 0`, true, tenantID, key).Scan(&user, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE jobs SET assignee_id = ?, assigned_at = ?, assigned_by = ?
		WHERE tenant_id = ? AND id = ? AND assignee_id = 0`, user, d.now(), SellerAssignedPrefix+name, tenantID, id)
	return err
}
