package store

import (
	"context"
	"database/sql"
	"errors"
)

// ForwardedBefore returns the id of the tenant's first check other than
// jobID whose invoice, a file with the SHA-256 hash, the e-mail
// ingestion forwarded (MarkForwarded); empty if none. The forward of a
// mail leaves such an invoice out in the mode valid: it was passed on
// then. Only the same bytes count: an invoice with the same seller and
// number but other content (a correction, or a forgery sent first) is
// forwarded again (review BX1).
func (d *DB) ForwardedBefore(ctx context.Context, tenantID int64, hash, jobID string) (string, error) {
	if hash == "" {
		return "", nil
	}
	var id string
	err := d.sql.QueryRowContext(ctx, `SELECT id FROM jobs WHERE tenant_id = ? AND forwarded_hash = ? AND id <> ?
		ORDER BY created_at, id LIMIT 1`, tenantID, hash, jobID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// MarkForwarded records that the invoices of the tenant's checks were
// forwarded: hashes maps a job's id to the SHA-256 of its file.
func (d *DB) MarkForwarded(ctx context.Context, tenantID int64, hashes map[string]string) error {
	if len(hashes) == 0 {
		return nil
	}
	return d.tx(ctx, func(tx *dbTx) error {
		for id, h := range hashes {
			if _, err := tx.ExecContext(ctx, `UPDATE jobs SET forwarded_hash = ? WHERE tenant_id = ? AND id = ?`, h, tenantID, id); err != nil {
				return err
			}
		}
		return nil
	})
}
