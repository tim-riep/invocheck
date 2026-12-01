package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// The job queue in the database (HA milestone H2): the jobs manager claims
// the queued jobs from the table, so several gateways on one database
// share one queue.

// turnNow is the turn of a job entering the queue or claimed now (Unix
// nanoseconds of the process's clock, not DB.Now: the round robin needs
// an order finer than a second, and a test's frozen clock would tie
// every turn). On PostgreSQL the clock is corrected by the offset from
// the database server's (ClockOffset), as for the leases: the turns of
// several gateways are compared with each other, and those of a gateway
// whose clock ran a minute ahead put the tenants it claimed last behind
// every other tenant for that minute.
func (d *DB) turnNow() int64 { return time.Now().Add(d.ClockOffset()).UnixNano() }

// claimOrder orders the claimable jobs: the tenant whose turn came longest
// ago first, the later of its last claim and its oldest queued job (a
// tenant whose queue ran empty gets its turn after the tenants already
// waiting), then the job that entered the queue first.
//
// Each part of a tenant's turn is a min or max of one state of the
// tenant, which both databases read from the index jobs_tenant_turn
// (tenant_id, state, turn) in a lookup: the last claim as one max over
// every state but queued scanned all the tenant's finished jobs, for each
// queued job, so a claim took seconds with some ten thousand jobs kept.
const claimOrder = ` ORDER BY (SELECT max(x.m) FROM (
		SELECT min(q.turn) AS m FROM jobs q WHERE q.tenant_id = j.tenant_id AND q.state = 'queued'
		UNION ALL SELECT max(r.turn) FROM jobs r WHERE r.tenant_id = j.tenant_id AND r.state = 'running'
		UNION ALL SELECT max(r.turn) FROM jobs r WHERE r.tenant_id = j.tenant_id AND r.state = 'done'
		UNION ALL SELECT max(r.turn) FROM jobs r WHERE r.tenant_id = j.tenant_id AND r.state = 'failed'
		UNION ALL SELECT max(r.turn) FROM jobs r WHERE r.tenant_id = j.tenant_id AND r.state = 'expired') x),
	j.turn, j.created_at, j.id LIMIT 1`

// ClaimJob takes the next queued job for owner (round robin over the
// tenants, see claimOrder), moves it to running, counts the attempt and
// holds it under a lease of owner until lease from now. A job requeued to
// wait (RequeueJob's notBefore) is not taken before its time. accept, if
// not nil, is asked for the tenant of the job about to be claimed: false
// passes the tenant over for this claim (its limit of checks at once is
// reached); it is called inside the claim's transaction and must be quick.
// Several processes claiming at once never get the same job: on
// PostgreSQL the row is locked with FOR UPDATE SKIP LOCKED, so the others
// take the next one; on SQLite the transaction holds the write lock from
// its start. ErrNotFound: no job is queued that may be claimed.
func (d *DB) ClaimJob(ctx context.Context, owner string, lease time.Duration, accept func(tenantID int64) bool) (*Job, error) {
	var j *Job
	err := d.tx(ctx, func(tx *dbTx) error {
		now := d.now()
		var skip []int64
		for {
			q := `SELECT j.id, j.tenant_id FROM jobs j WHERE j.state = 'queued' AND j.lease_until <= ?`
			args := []any{now}
			for _, t := range skip {
				q += ` AND j.tenant_id <> ?`
				args = append(args, t)
			}
			q += claimOrder
			if d.sql.pg {
				q += ` FOR UPDATE OF j SKIP LOCKED`
			}
			var id string
			var tenantID int64
			if err := tx.QueryRowContext(ctx, q, args...).Scan(&id, &tenantID); err != nil {
				return err
			}
			if accept != nil && !accept(tenantID) {
				skip = append(skip, tenantID)
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE jobs SET state = 'running', started_at = ?, attempts = attempts + 1,
				lease_owner = ?, lease_until = ?, turn = ? WHERE id = ? AND state = 'queued'`, now, owner, now+leaseSeconds(lease), d.turnNow(), id); err != nil {
				return err
			}
			var err error
			j, err = scanJob(tx.QueryRowContext(ctx, `SELECT `+jobCols+jobFrom+`WHERE j.tenant_id = ? AND j.id = ?`, tenantID, id))
			return err
		}
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return j, err
}

// ReadyJob lets the queued job be claimed at once (it waited for a
// healthy worker under RequeueJob's notBefore).
func (d *DB) ReadyJob(ctx context.Context, tenantID int64, id string) error {
	_, err := d.sql.ExecContext(ctx, `UPDATE jobs SET lease_until = 0 WHERE tenant_id = ? AND id = ? AND state = 'queued'`, tenantID, id)
	return err
}

// RequeueAllJobs queues again every running job and lets every queued job
// be claimed at once: the start of the only process on the database (a
// single node), whose running jobs were cut off by its last stop. It
// returns how many jobs are queued then.
func (d *DB) RequeueAllJobs(ctx context.Context) (int64, error) {
	var n int64
	err := d.tx(ctx, func(tx *dbTx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET state = 'queued', started_at = NULL, lease_owner = '', lease_until = 0
			WHERE state = 'running' OR (state = 'queued' AND lease_until <> 0)`); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT count(*) FROM jobs WHERE state = 'queued'`).Scan(&n)
	})
	return n, err
}

// QueuedCount is how many jobs are queued, of the tenant or (tenantID 0)
// of all tenants.
func (d *DB) QueuedCount(ctx context.Context, tenantID int64) (int, error) {
	var n int
	var err error
	if tenantID == 0 {
		err = d.sql.QueryRowContext(ctx, `SELECT count(*) FROM jobs WHERE state = 'queued'`).Scan(&n)
	} else {
		err = d.sql.QueryRowContext(ctx, `SELECT count(*) FROM jobs WHERE tenant_id = ? AND state = 'queued'`, tenantID).Scan(&n)
	}
	return n, err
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
