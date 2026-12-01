package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"
)

// Lease is a leader lease of a periodic task.
type Lease struct {
	Name   string
	Holder string
	// Fence grows by one with every change of holder; work done under a
	// lease can carry it, so a holder that lost its lease is told apart.
	Fence int64
	Until time.Time
}

// HoldLease takes or renews the lease name for holder until ttl from now:
// it succeeds when holder has it already or nobody holds it (it ran out),
// and reports whether holder holds it now, with its fence. A process
// calls it before each run of a periodic task, with ttl longer than the
// interval of the task, and runs the task only if it holds the lease.
func (d *DB) HoldLease(ctx context.Context, name, holder string, ttl time.Duration) (fence int64, held bool, err error) {
	now := d.now()
	until := now + int64((ttl+time.Second-1)/time.Second)
	err = d.sql.QueryRowContext(ctx, `INSERT INTO leader_leases (name, holder, fence, until) VALUES (?, ?, 1, ?)
		ON CONFLICT (name) DO UPDATE SET holder = excluded.holder, until = excluded.until,
			fence = CASE WHEN leader_leases.holder = excluded.holder THEN leader_leases.fence ELSE leader_leases.fence + 1 END
		WHERE leader_leases.holder = excluded.holder OR leader_leases.until <= ?
		RETURNING fence`, name, holder, until, now).Scan(&fence)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return fence, true, nil
}

// ReleaseLease gives the lease name up if holder has it (at a shutdown),
// so another process takes it over at once rather than when it runs out.
func (d *DB) ReleaseLease(ctx context.Context, name, holder string) error {
	_, err := d.sql.ExecContext(ctx, `UPDATE leader_leases SET until = 0 WHERE name = ? AND holder = ?`, name, holder)
	return err
}

// DropLease deletes the lease name if holder has it: a lease of a single
// piece of work (a tenant's export, export:{id}), whose row would
// otherwise stay for good, one for each tenant ever exported. Its fence
// starts again from 1; such work does not carry it.
func (d *DB) DropLease(ctx context.Context, name, holder string) error {
	_, err := d.sql.ExecContext(ctx, `DELETE FROM leader_leases WHERE name = ? AND holder = ?`, name, holder)
	return err
}

// Leases returns the leases by name, for the admin panel.
func (d *DB) Leases(ctx context.Context) ([]Lease, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT name, holder, fence, until FROM leader_leases ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ls []Lease
	for rows.Next() {
		var l Lease
		var until int64
		if err := rows.Scan(&l.Name, &l.Holder, &l.Fence, &until); err != nil {
			return nil, err
		}
		l.Until = time.Unix(until, 0).UTC()
		ls = append(ls, l)
	}
	return ls, rows.Err()
}

// processHolder names this process as the holder of leases: host, pid and
// a random part, so a restarted process (same host and pid in a
// container) is another holder.
var processHolder = func() string {
	host, _ := os.Hostname()
	return fmt.Sprintf("%s/%d/%s", host, os.Getpid(), randomString(6, lowerAlnum))
}()

// ProcessHolder is the holder name of this process.
func ProcessHolder() string { return processHolder }

// Lead takes or renews the lease name for this process (HoldLease with
// ProcessHolder) and reports whether the process holds it: the periodic
// task runs only then. With one process on the database it always does.
func (d *DB) Lead(ctx context.Context, name string, ttl time.Duration) (bool, error) {
	_, ok, err := d.HoldLease(ctx, name, processHolder, ttl)
	return ok, err
}
