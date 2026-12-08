package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// States of a callback delivery.
const (
	DeliveryPending   = "pending"
	DeliveryDelivered = "delivered"
	DeliveryFailed    = "failed"
)

// Delivery is a row of callback_deliveries.
type Delivery struct {
	ID       int64
	TenantID int64
	JobID    string
	// BatchID is set instead of JobID for the delivery of a batch.
	BatchID string
	State   string
	// Attempts is the number of attempts made.
	Attempts int
	// NextAt is when the next attempt is due (while pending).
	NextAt time.Time
	// LastAt, LastStatus (the HTTP status, 0 if there was no answer) and
	// LastError describe the last attempt.
	LastAt     *time.Time
	LastStatus int
	LastError  string
	CreatedAt  time.Time
	DoneAt     *time.Time
}

const deliveryCols = `id, tenant_id, COALESCE(job_id, ''), COALESCE(batch_id, ''), state, attempts, next_at, last_at, last_status, last_error, created_at, done_at`

func scanDelivery(row interface{ Scan(...any) error }) (*Delivery, error) {
	var d Delivery
	var next, created int64
	var last, done, status sql.NullInt64
	err := row.Scan(&d.ID, &d.TenantID, &d.JobID, &d.BatchID, &d.State, &d.Attempts, &next, &last, &status, &d.LastError, &created, &done)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	d.NextAt, d.CreatedAt = time.Unix(next, 0).UTC(), time.Unix(created, 0).UTC()
	d.LastAt, d.DoneAt = nullTime(last), nullTime(done)
	d.LastStatus = int(status.Int64)
	return &d, nil
}

// insertDelivery adds the pending delivery of a callback job that has
// ended, due now; a job of another mode gets none.
func (d *DB) insertDelivery(ctx context.Context, tx *dbTx, tenantID int64, jobID string) error {
	now := d.now()
	_, err := tx.ExecContext(ctx, `INSERT INTO callback_deliveries (tenant_id, job_id, next_at, created_at)
		SELECT tenant_id, id, ?, ? FROM jobs WHERE tenant_id = ? AND id = ? AND mode = 'callback'
		ON CONFLICT (job_id) DO NOTHING`, now, now, tenantID, jobID)
	return err
}

// lockBatchOf locks the row of the batch of the tenant's job, if it is
// a file of one, so the ends of two of its last files are recorded one
// after the other and the later one sees the batch ended
// (insertBatchDelivery).
func (d *DB) lockBatchOf(ctx context.Context, tx *dbTx, tenantID int64, jobID string) error {
	_, err := tx.ExecContext(ctx, `UPDATE batches SET ended_at = ended_at WHERE tenant_id = ?
		AND id = (SELECT batch_id FROM jobs WHERE tenant_id = ? AND id = ? AND batch_id <> '')`, tenantID, tenantID, jobID)
	return err
}

// insertBatchDelivery marks the batch ended and adds its pending
// delivery, due now, if no file of it is queued or running any more and
// its files are all written; a batch without a callback URL gets none.
// The batch's row must be locked (lockBatchOf).
func (d *DB) insertBatchDelivery(ctx context.Context, tx *dbTx, tenantID int64, batchID string) error {
	now := d.now()
	const open = `NOT EXISTS (SELECT 1 FROM jobs j WHERE j.tenant_id = batches.tenant_id AND j.batch_id = batches.id
		AND j.state IN ('queued', 'running'))`
	res, err := tx.ExecContext(ctx, `UPDATE batches SET ended_at = ? WHERE tenant_id = ? AND id = ? AND ended_at IS NULL
		AND files > 0 AND `+open, now, tenantID, batchID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO callback_deliveries (tenant_id, batch_id, next_at, created_at)
		SELECT tenant_id, id, ?, ? FROM batches WHERE tenant_id = ? AND id = ? AND callback_url <> ''
		ON CONFLICT (batch_id) DO NOTHING`, now, now, tenantID, batchID)
	return err
}

// endBatchOf is insertBatchDelivery for the batch of the tenant's job,
// if it is a file of one.
func (d *DB) endBatchOf(ctx context.Context, tx *dbTx, tenantID int64, jobID string) error {
	var batchID string
	err := tx.QueryRowContext(ctx, `SELECT batch_id FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, jobID).Scan(&batchID)
	if errors.Is(err, sql.ErrNoRows) || batchID == "" {
		return nil
	}
	if err != nil {
		return err
	}
	return d.insertBatchDelivery(ctx, tx, tenantID, batchID)
}

// BatchDelivery returns the delivery of the tenant's batch.
func (d *DB) BatchDelivery(ctx context.Context, tenantID int64, batchID string) (*Delivery, error) {
	return scanDelivery(d.sql.QueryRowContext(ctx, `SELECT `+deliveryCols+` FROM callback_deliveries
		WHERE tenant_id = ? AND batch_id = ?`, tenantID, batchID))
}

// Delivery returns the delivery of the tenant's job.
func (d *DB) Delivery(ctx context.Context, tenantID int64, jobID string) (*Delivery, error) {
	return scanDelivery(d.sql.QueryRowContext(ctx, `SELECT `+deliveryCols+` FROM callback_deliveries
		WHERE tenant_id = ? AND job_id = ?`, tenantID, jobID))
}

// DueDeliveries returns at most limit pending deliveries whose next
// attempt is due, the most overdue first; with perTenant > 0 at most
// perTenant of each tenant, so the backlog of one tenant does not hide the
// others' deliveries.
func (d *DB) DueDeliveries(ctx context.Context, limit, perTenant int) ([]*Delivery, error) {
	if perTenant <= 0 {
		perTenant = limit
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT `+deliveryCols+` FROM (SELECT *, ROW_NUMBER() OVER (PARTITION BY tenant_id ORDER BY next_at, id) AS n
		FROM callback_deliveries WHERE state = 'pending' AND next_at <= ?) due WHERE n <= ? ORDER BY next_at, id LIMIT ?`, d.now(), perTenant, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ds []*Delivery
	for rows.Next() {
		x, err := scanDelivery(rows)
		if err != nil {
			return nil, err
		}
		ds = append(ds, x)
	}
	return ds, rows.Err()
}

// ClaimDelivery takes the due pending delivery id, which made attempts
// attempts so far, for one attempt: its next_at moves lease ahead, so no
// other process on the database finds it due meanwhile (HA milestone H6).
// The attempt's record sets next_at again; a process that dies during the
// attempt leaves the delivery due again once the lease ran out (an
// attempt may then reach the receiver twice: callbacks are at least
// once). ErrNotFound: another process took it, or it is no longer due.
func (d *DB) ClaimDelivery(ctx context.Context, id int64, attempts int, lease time.Duration) error {
	now := d.now()
	res, err := d.sql.ExecContext(ctx, `UPDATE callback_deliveries SET next_at = ?
		WHERE id = ? AND state = 'pending' AND attempts = ? AND next_at <= ?`, now+leaseSeconds(lease), id, attempts, now)
	return affected(res, err)
}

// MaxAttemptError is the most bytes of an attempt's error that are kept.
const MaxAttemptError = 300

// Attempt is the outcome of one delivery attempt.
type Attempt struct {
	// Status is the HTTP status of the answer, 0 if there was none.
	Status int
	// Error describes a failure; empty for a 2xx answer.
	Error string
	// State is the state after the attempt.
	State string
	// NextAt is the next attempt, while the state stays pending.
	NextAt time.Time
}

// RecordAttempt records an attempt of the pending delivery id that had
// made attempts attempts before. ErrNotFound: it is no longer pending
// with that count (recorded meanwhile, or its job was deleted). The
// error is bounded to MaxAttemptError bytes and made valid text: it holds
// the receiver's reason phrase, whose bytes it chooses (a NUL or bytes
// that are not UTF-8 failed the record on PostgreSQL, so the attempt was
// never counted and the delivery was tried again without end).
func (d *DB) RecordAttempt(ctx context.Context, id int64, attempts int, a Attempt) error {
	now := d.now()
	a.Error = field(a.Error, MaxAttemptError)
	var done any
	if a.State != DeliveryPending {
		done = now
	}
	var status any
	if a.Status != 0 {
		status = a.Status
	}
	res, err := d.sql.ExecContext(ctx, `UPDATE callback_deliveries SET state = ?, attempts = attempts + 1, next_at = ?,
		last_at = ?, last_status = ?, last_error = ?, done_at = ? WHERE id = ? AND state = 'pending' AND attempts = ?`,
		a.State, a.NextAt.Unix(), now, status, a.Error, done, id, attempts)
	return affected(res, err)
}

// TenantCallbackSecret returns the callback secret of the tenant ("" if none).
func (d *DB) TenantCallbackSecret(ctx context.Context, tenantID int64) (string, error) {
	var s string
	err := d.sql.QueryRowContext(ctx, `SELECT callback_secret FROM tenants WHERE id = ?`, tenantID).Scan(&s)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return s, err
}

// SetTenantCallbackSecret replaces the tenant's callback secret; ""
// removes it.
func (d *DB) SetTenantCallbackSecret(ctx context.Context, tenantID int64, secret string) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE tenants SET callback_secret = ? WHERE id = ?`, secret, tenantID)
	return affected(res, err)
}

// SetTenantCallbackSecretBy is SetTenantCallbackSecret on behalf of the
// tenant's user by, only while by is still enabled with its session alive
// (ErrActorGone): an owner disabled while its request ran learnt the new
// secret that signs the tenant's callbacks (review BR1).
func (d *DB) SetTenantCallbackSecretBy(ctx context.Context, tenantID int64, secret string, by Actor) error {
	return d.tx(ctx, func(tx *dbTx) error {
		if err := d.actorAlive(ctx, tx, tenantID, by); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE tenants SET callback_secret = ? WHERE id = ?`, secret, tenantID)
		return affected(res, err)
	})
}
