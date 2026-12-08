package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Batch is a row of batches: many invoices uploaded at once. Its files
// are jobs (Job.BatchID); its state is theirs (BatchJobs).
type Batch struct {
	ID         string
	TenantID   int64
	TenantSlug string
	// InputName is the name of the upload (the ZIP), if any.
	InputName string
	// Files is the number of files queued as jobs.
	Files int
	// Skipped are the entries of the upload that were not queued.
	Skipped     []Skipped
	Language    string
	HTML        bool
	CallbackURL string
	CreatedAt   time.Time
	// ExpiresAt is when the batch's row may go once its jobs are gone.
	ExpiresAt time.Time
	// EndedAt is when its last job ended (nil while one is queued or
	// running).
	EndedAt *time.Time
}

// Skipped is an entry of a batch upload that was not checked.
type Skipped struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

const batchCols = `b.id, b.tenant_id, t.slug, b.input_name, b.files, b.skipped, b.language, b.html, b.callback_url,
	b.created_at, b.expires_at, b.ended_at`

const batchFrom = ` FROM batches b JOIN tenants t ON t.id = b.tenant_id `

func scanBatch(row interface{ Scan(...any) error }) (*Batch, error) {
	var b Batch
	var skipped string
	var created, expires int64
	var ended sql.NullInt64
	err := row.Scan(&b.ID, &b.TenantID, &b.TenantSlug, &b.InputName, &b.Files, &skipped, &b.Language, &b.HTML,
		&b.CallbackURL, &created, &expires, &ended)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if skipped != "" {
		if err := json.Unmarshal([]byte(skipped), &b.Skipped); err != nil {
			return nil, err
		}
	}
	b.CreatedAt, b.ExpiresAt, b.EndedAt = time.Unix(created, 0).UTC(), time.Unix(expires, 0).UTC(), nullTime(ended)
	return &b, nil
}

// CreateBatch inserts b (id, tenant, name, files, skipped, language,
// html, callback URL, expiry). CreatedAt is set to now unless set.
func (d *DB) CreateBatch(ctx context.Context, b *Batch) error {
	now := d.now()
	if !b.CreatedAt.IsZero() {
		now = b.CreatedAt.Unix()
	}
	b.CreatedAt = time.Unix(now, 0).UTC()
	skipped := ""
	if len(b.Skipped) > 0 {
		j, err := json.Marshal(b.Skipped)
		if err != nil {
			return err
		}
		skipped = string(j)
	}
	_, err := d.sql.ExecContext(ctx, `INSERT INTO batches (id, tenant_id, input_name, files, skipped, language, html,
		callback_url, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		b.ID, b.TenantID, b.InputName, b.Files, skipped, b.Language, b.HTML, b.CallbackURL, now, b.ExpiresAt.Unix())
	if isUnique(err) {
		return ErrConflict
	}
	return err
}

// SetBatchFiles sets the number of files of the batch, once its jobs are
// created.
// If its files have all ended meanwhile, the batch ends now (its
// callback is due).
func (d *DB) SetBatchFiles(ctx context.Context, tenantID int64, id string, files int) error {
	return d.tx(ctx, func(tx *dbTx) error {
		res, err := tx.ExecContext(ctx, `UPDATE batches SET files = ? WHERE tenant_id = ? AND id = ?`, files, tenantID, id)
		if err := affected(res, err); err != nil {
			return err
		}
		return d.insertBatchDelivery(ctx, tx, tenantID, id)
	})
}

// Batch returns the tenant's batch.
func (d *DB) Batch(ctx context.Context, tenantID int64, id string) (*Batch, error) {
	if !Storable(id) {
		return nil, ErrNotFound
	}
	return scanBatch(d.sql.QueryRowContext(ctx, `SELECT `+batchCols+batchFrom+`WHERE b.tenant_id = ? AND b.id = ?`, tenantID, id))
}

// Batches lists the tenant's batches, newest first, at most limit, the
// ones created before the batch before (if set). ErrNotFound if before
// is not a batch of the tenant.
func (d *DB) Batches(ctx context.Context, tenantID int64, before string, limit int) ([]*Batch, error) {
	where := []string{"b.tenant_id = ?"}
	args := []any{tenantID}
	if before != "" {
		var created int64
		err := d.sql.QueryRowContext(ctx, `SELECT created_at FROM batches WHERE tenant_id = ? AND id = ?`, tenantID, before).Scan(&created)
		if errors.Is(err, sql.ErrNoRows) || !Storable(before) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		where = append(where, "(b.created_at < ? OR (b.created_at = ? AND b.id < ?))")
		args = append(args, created, created, before)
	}
	args = append(args, limit)
	rows, err := d.sql.QueryContext(ctx, `SELECT `+batchCols+batchFrom+`WHERE `+strings.Join(where, " AND ")+
		` ORDER BY b.created_at DESC, b.id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var bs []*Batch
	for rows.Next() {
		b, err := scanBatch(rows)
		if err != nil {
			return nil, err
		}
		bs = append(bs, b)
	}
	return bs, rows.Err()
}

// BatchJobs returns the jobs of the tenant's batch in their order. A
// finished job past its expiry is returned as expired.
func (d *DB) BatchJobs(ctx context.Context, tenantID int64, id string) ([]*Job, error) {
	if !Storable(id) || id == "" {
		return nil, nil
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT `+jobCols+jobFrom+`WHERE j.tenant_id = ? AND j.batch_id = ?
		ORDER BY j.batch_pos, j.id`, tenantID, id)
	if err != nil {
		return nil, err
	}
	js, err := collectJobs(rows)
	now := d.now()
	for _, j := range js {
		if (j.State == StateDone || j.State == StateFailed) && j.ExpiresAt.Unix() <= now {
			j.State = StateExpired
		}
	}
	return js, err
}

// DeleteBatch removes the batch's row and the rows of its jobs.
func (d *DB) DeleteBatch(ctx context.Context, tenantID int64, id string) error {
	if !Storable(id) {
		return ErrNotFound
	}
	// The batch's row first: the end of a file locks it before its job
	// (FinishJob), so the two wait for each other in the same order.
	return d.tx(ctx, func(tx *dbTx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM batches WHERE tenant_id = ? AND id = ?`, tenantID, id)
		if err := affected(res, err); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM jobs WHERE tenant_id = ? AND batch_id = ? AND batch_id <> ''`, tenantID, id)
		return err
	})
}

// PurgeBatches deletes the rows of batches past their expiry before
// cutoff that have no jobs left (the sweeper deleted them).
func (d *DB) PurgeBatches(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := d.sql.ExecContext(ctx, `DELETE FROM batches WHERE expires_at <= ?
		AND NOT EXISTS (SELECT 1 FROM jobs WHERE jobs.batch_id = batches.id)`, cutoff.Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
