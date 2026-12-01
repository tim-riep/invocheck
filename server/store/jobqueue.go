package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// The job queue in the database (HA milestone H2). These are the
// primitives; the jobs manager still keeps its queue in memory until H2
// moves it onto them.

// ClaimJob takes the next queued job for owner: the oldest queued job of
// the tenant whose last job started longest ago (round robin over the
// tenants, to the second), moves it to running, counts the attempt and
// holds it under a lease of owner until lease from now. Several processes
// claiming at once never get the same job: on PostgreSQL the row is
// locked with FOR UPDATE SKIP LOCKED, so the others take the next one; on
// SQLite the transaction holds the write lock from its start. ErrNotFound:
// no job is queued.
func (d *DB) ClaimJob(ctx context.Context, owner string, lease time.Duration) (*Job, error) {
	q := `SELECT j.id, j.tenant_id FROM jobs j WHERE j.state = 'queued'
		ORDER BY (SELECT coalesce(max(r.started_at), 0) FROM jobs r WHERE r.tenant_id = j.tenant_id), j.created_at, j.id
		LIMIT 1`
	if d.sql.pg {
		q += ` FOR UPDATE OF j SKIP LOCKED`
	}
	var j *Job
	err := d.tx(ctx, func(tx *dbTx) error {
		var id string
		var tenantID int64
		if err := tx.QueryRowContext(ctx, q).Scan(&id, &tenantID); err != nil {
			return err
		}
		now := d.now()
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET state = 'running', started_at = ?, attempts = attempts + 1,
			lease_owner = ?, lease_until = ? WHERE id = ? AND state = 'queued'`, now, owner, now+leaseSeconds(lease), id); err != nil {
			return err
		}
		var err error
		j, err = scanJob(tx.QueryRowContext(ctx, `SELECT `+jobCols+jobFrom+`WHERE j.tenant_id = ? AND j.id = ?`, tenantID, id))
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return j, err
}

// RenewJobLease extends owner's lease of the running job until lease from
// now. ErrNotFound: the job is no longer running under owner's lease (it
// ran out and the job was queued again, or it was deleted); the owner
// then drops its check's result.
func (d *DB) RenewJobLease(ctx context.Context, tenantID int64, id, owner string, lease time.Duration) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE jobs SET lease_until = ?
		WHERE tenant_id = ? AND id = ? AND state = 'running' AND lease_owner = ?`, d.now()+leaseSeconds(lease), tenantID, id, owner)
	return affected(res, err)
}

// RequeueExpiredLeases queues again the running jobs whose lease ran out
// (their owner died or lost the database); the attempt they took stays
// counted. It returns how many it queued.
func (d *DB) RequeueExpiredLeases(ctx context.Context) (int64, error) {
	res, err := d.sql.ExecContext(ctx, `UPDATE jobs SET state = 'queued', started_at = NULL, lease_owner = '', lease_until = 0
		WHERE state = 'running' AND lease_until > 0 AND lease_until < ?`, d.now())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// leaseSeconds is lease in whole seconds, rounded up, at least one.
func leaseSeconds(lease time.Duration) int64 {
	return max(int64((lease+time.Second-1)/time.Second), 1)
}
