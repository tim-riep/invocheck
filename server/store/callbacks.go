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
	// Duration is how long the attempt took, for its history.
	Duration time.Duration
}

// RecordAttempt records an attempt of the pending delivery id that had
// made attempts attempts before, and adds it to the delivery's history
// (the newest MaxAttemptHistory kept). ErrNotFound: it is no longer pending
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
	ms := a.Duration.Milliseconds()
	if ms < 0 {
		ms = 0
	}
	return d.tx(ctx, func(tx *dbTx) error {
		res, err := tx.ExecContext(ctx, `UPDATE callback_deliveries SET state = ?, attempts = attempts + 1, next_at = ?,
		last_at = ?, last_status = ?, last_error = ?, done_at = ? WHERE id = ? AND state = 'pending' AND attempts = ?`,
			a.State, a.NextAt.Unix(), now, status, a.Error, done, id, attempts)
		if err := affected(res, err); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO callback_attempts (delivery_id, tenant_id, attempt, attempted_at, status, error, duration_ms, state)
			SELECT id, tenant_id, ?, ?, ?, ?, ?, ? FROM callback_deliveries WHERE id = ?`,
			attempts+1, now, a.Status, a.Error, ms, a.State, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM callback_attempts WHERE delivery_id = ? AND id NOT IN
			(SELECT id FROM callback_attempts WHERE delivery_id = ? ORDER BY id DESC LIMIT ?)`, id, id, MaxAttemptHistory)
		return err
	})
}

// MaxAttemptHistory is the most attempts of a delivery kept in its
// history (a delivery redelivered several times has more).
const MaxAttemptHistory = 50

// DeliveryAttempt is an attempt in the history of a delivery.
type DeliveryAttempt struct {
	// Attempt is its number, counted from 1 again after a redelivery.
	Attempt int
	At      time.Time
	// Status is the HTTP status of the answer, 0 if there was none.
	Status int
	// Error says why it failed; empty for a 2xx answer.
	Error    string
	Duration time.Duration
	// State is the delivery's state after it: delivered, failed for
	// good, or pending (another attempt follows).
	State string
}

// DeliveryAttempts returns the history of the tenant's delivery id,
// newest first: at most MaxAttemptHistory attempts. An unknown delivery,
// or one of another tenant, has none.
func (d *DB) DeliveryAttempts(ctx context.Context, tenantID, id int64) ([]*DeliveryAttempt, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT attempt, attempted_at, status, error, duration_ms, state FROM callback_attempts
		WHERE tenant_id = ? AND delivery_id = ? ORDER BY id DESC LIMIT ?`, tenantID, id, MaxAttemptHistory)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*DeliveryAttempt
	for rows.Next() {
		var a DeliveryAttempt
		var at, ms int64
		if err := rows.Scan(&a.Attempt, &at, &a.Status, &a.Error, &ms, &a.State); err != nil {
			return nil, err
		}
		a.At, a.Duration = time.Unix(at, 0).UTC(), time.Duration(ms)*time.Millisecond
		out = append(out, &a)
	}
	return out, rows.Err()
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

// Errors of a redelivery.
var (
	// ErrDeliveryPending: the delivery has not ended yet (its job or
	// batch is still running, or its attempts go on).
	ErrDeliveryPending = errors.New("the callback delivery has not ended yet")
	// ErrDeliveryGone: the job or batch is past its expiry, so its
	// files may be gone and it cannot be delivered again.
	ErrDeliveryGone = errors.New("the job has expired")
)

// RedeliverJob starts the ended (delivered or failed) delivery of the
// tenant's job anew: pending, due now, with a full schedule of attempts;
// the last attempt's outcome stays until the next one. Only while the
// job is done or failed and not past its expiry (its files are in the
// buffer, and the pending delivery holds them from then on).
// ErrNotFound: no such job, or it has no delivery (not a callback job);
// ErrDeliveryPending; ErrDeliveryGone.
func (d *DB) RedeliverJob(ctx context.Context, tenantID int64, jobID string) error {
	now := d.now()
	res, err := d.sql.ExecContext(ctx, `UPDATE callback_deliveries SET state = 'pending', attempts = 0, next_at = ?, done_at = NULL
		WHERE tenant_id = ? AND job_id = ? AND state IN ('delivered', 'failed')
		AND EXISTS (SELECT 1 FROM jobs j WHERE j.id = callback_deliveries.job_id AND j.tenant_id = callback_deliveries.tenant_id
			AND j.state IN ('done', 'failed') AND j.expires_at > ?)`, now, tenantID, jobID, now)
	if err := affected(res, err); !errors.Is(err, ErrNotFound) {
		return err
	}
	x, err := d.Delivery(ctx, tenantID, jobID)
	return redeliverError(x, err)
}

// RedeliverBatch is RedeliverJob for the delivery of the tenant's batch,
// while the batch is not past its expiry.
func (d *DB) RedeliverBatch(ctx context.Context, tenantID int64, batchID string) error {
	now := d.now()
	res, err := d.sql.ExecContext(ctx, `UPDATE callback_deliveries SET state = 'pending', attempts = 0, next_at = ?, done_at = NULL
		WHERE tenant_id = ? AND batch_id = ? AND state IN ('delivered', 'failed')
		AND EXISTS (SELECT 1 FROM batches b WHERE b.id = callback_deliveries.batch_id AND b.tenant_id = callback_deliveries.tenant_id
			AND b.expires_at > ?)`, now, tenantID, batchID, now)
	if err := affected(res, err); !errors.Is(err, ErrNotFound) {
		return err
	}
	x, err := d.BatchDelivery(ctx, tenantID, batchID)
	return redeliverError(x, err)
}

// redeliverError says why a redelivery changed nothing, from the
// delivery as it is now.
func redeliverError(x *Delivery, err error) error {
	switch {
	case err != nil:
		return err
	case x.State == DeliveryPending:
		return ErrDeliveryPending
	default:
		return ErrDeliveryGone
	}
}

// DeliveryItem is a delivery in the tenant's list, with the name of
// its job's input (empty for a batch).
type DeliveryItem struct {
	Delivery
	InputName string
	// Gone is whether its job or batch is past its expiry, so it
	// cannot be delivered again (RedeliverJob, RedeliverBatch).
	Gone bool
}

// deliveryLive is the condition of a delivery c whose job j (or batch b)
// is not past its expiry, the condition of a redelivery; its argument is
// the time twice.
const deliveryLive = `CASE WHEN c.job_id IS NOT NULL THEN EXISTS (SELECT 1 FROM jobs j WHERE j.id = c.job_id AND j.tenant_id = c.tenant_id
		AND j.state IN ('done', 'failed') AND j.expires_at > ?)
	ELSE EXISTS (SELECT 1 FROM batches b WHERE b.id = c.batch_id AND b.tenant_id = c.tenant_id AND b.expires_at > ?) END`

// Deliveries returns at most limit of the tenant's deliveries, of the
// state if not empty, newest first (by id), those with an id below
// before if it is > 0.
func (d *DB) Deliveries(ctx context.Context, tenantID int64, state string, before int64, limit int) ([]*DeliveryItem, error) {
	q := `SELECT c.id, c.tenant_id, COALESCE(c.job_id, ''), COALESCE(c.batch_id, ''), c.state, c.attempts, c.next_at, c.last_at,
		c.last_status, c.last_error, c.created_at, c.done_at, COALESCE(j.input_name, ''), CASE WHEN ` + deliveryLive + ` THEN 0 ELSE 1 END
		FROM callback_deliveries c LEFT JOIN jobs j ON j.id = c.job_id WHERE c.tenant_id = ?`
	now := d.now()
	args := []any{now, now, tenantID}
	if state != "" {
		q += ` AND c.state = ?`
		args = append(args, state)
	}
	if before > 0 {
		q += ` AND c.id < ?`
		args = append(args, before)
	}
	q += ` ORDER BY c.id DESC LIMIT ?`
	rows, err := d.sql.QueryContext(ctx, q, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*DeliveryItem
	for rows.Next() {
		var it DeliveryItem
		var name string
		var gone int
		x, err := scanDelivery(scanTail{rows, []any{&name, &gone}})
		if err != nil {
			return nil, err
		}
		it.Delivery, it.InputName, it.Gone = *x, name, gone != 0
		out = append(out, &it)
	}
	return out, rows.Err()
}

// scanTail scans a row into the destinations of a scan and then extra.
type scanTail struct {
	row   interface{ Scan(...any) error }
	extra []any
}

func (s scanTail) Scan(dest ...any) error { return s.row.Scan(append(dest, s.extra...)...) }

// FailedDeliveries counts the tenant's deliveries that failed for good
// and can still be delivered again: one whose job or batch is past its
// expiry is left out, so the overview's note does not stay for the days
// an expired job's row is kept (review BU1).
func (d *DB) FailedDeliveries(ctx context.Context, tenantID int64) (int, error) {
	var n int
	now := d.now()
	err := d.sql.QueryRowContext(ctx, `SELECT count(*) FROM callback_deliveries c WHERE c.tenant_id = ? AND c.state = 'failed'
		AND `+deliveryLive, tenantID, now, now).Scan(&n)
	return n, err
}
