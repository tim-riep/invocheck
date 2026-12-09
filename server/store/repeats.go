package store

import (
	"context"
	"database/sql"
	"errors"
)

// EarlierValid returns the id of the tenant's first check of j's
// invoice (its counting key) that came before j and found the invoice
// valid, done or expired since; empty if there is none (or j has no
// key). The forward of the e-mail ingestion leaves such an invoice out:
// it was passed on before.
func (d *DB) EarlierValid(ctx context.Context, j *Job) (string, error) {
	if j.Summary.Key == "" {
		return "", nil
	}
	var id string
	err := d.sql.QueryRowContext(ctx, `SELECT id FROM jobs WHERE tenant_id = ? AND count_key = ? AND verdict = 'valid'
		AND state IN ('done', 'expired') AND (created_at < ? OR (created_at = ? AND id < ?))
		ORDER BY created_at, id LIMIT 1`, j.TenantID, j.Summary.Key, j.CreatedAt.Unix(), j.CreatedAt.Unix(), j.ID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}
