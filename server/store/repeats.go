package store

import (
	"context"
	"database/sql"
	"errors"
)

// EarlierValid returns the id of the tenant's first check of j's
// invoice (its counting key) that came before j and found the invoice
// valid, done or expired since, of the origin if that is not empty;
// empty if there is none (or j has no key). The forward of the e-mail
// ingestion leaves out an invoice the mailbox had received valid before:
// it was passed on then.
func (d *DB) EarlierValid(ctx context.Context, j *Job, origin string) (string, error) {
	if j.Summary.Key == "" {
		return "", nil
	}
	var id string
	q := `SELECT id FROM jobs WHERE tenant_id = ? AND count_key = ? AND verdict = 'valid'
		AND state IN ('done', 'expired') AND (created_at < ? OR (created_at = ? AND id < ?))`
	args := []any{j.TenantID, j.Summary.Key, j.CreatedAt.Unix(), j.CreatedAt.Unix(), j.ID}
	if origin != "" {
		q += ` AND origin = ?`
		args = append(args, origin)
	}
	err := d.sql.QueryRowContext(ctx, q+` ORDER BY created_at, id LIMIT 1`, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}
