package store

import (
	"context"
	"time"
)

// Day is the UTC day of t as tenant_daily keys it.
func Day(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// TakeDailyCheck counts a check of the tenant today, unless quota (> 0)
// checks are counted already; it reports whether it counted. quota <= 0
// always counts.
func (d *DB) TakeDailyCheck(ctx context.Context, tenantID int64, quota int) (bool, error) {
	return d.TakeDailyCheckOn(ctx, tenantID, quota, d.Now())
}

// TakeDailyCheckOn is TakeDailyCheck on the day of at (UTC): the caller
// keeps at to refund the check on the same day (RefundDailyCheckOn), even
// if the check ends after midnight.
func (d *DB) TakeDailyCheckOn(ctx context.Context, tenantID int64, quota int, at time.Time) (bool, error) {
	day := Day(at)
	if quota <= 0 {
		_, err := d.sql.ExecContext(ctx, `INSERT INTO tenant_daily (tenant_id, day, checks) VALUES (?, ?, 1)
			ON CONFLICT (tenant_id, day) DO UPDATE SET checks = tenant_daily.checks + 1`, tenantID, day)
		return err == nil, err
	}
	res, err := d.sql.ExecContext(ctx, `INSERT INTO tenant_daily (tenant_id, day, checks) VALUES (?, ?, 1)
		ON CONFLICT (tenant_id, day) DO UPDATE SET checks = tenant_daily.checks + 1 WHERE tenant_daily.checks < ?`, tenantID, day, quota)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// RefundDailyCheck takes back a check counted today that the server
// could not do.
func (d *DB) RefundDailyCheck(ctx context.Context, tenantID int64) error {
	return d.RefundDailyCheckOn(ctx, tenantID, d.Now())
}

// RefundDailyCheckOn takes back a check counted on the day of at (UTC),
// for a job accepted then and failed later by the server's fault.
func (d *DB) RefundDailyCheckOn(ctx context.Context, tenantID int64, at time.Time) error {
	_, err := d.sql.ExecContext(ctx, `UPDATE tenant_daily SET checks = checks - 1 WHERE tenant_id = ? AND day = ? AND checks > 0`,
		tenantID, Day(at))
	return err
}

// DailyChecks is the number of the tenant's checks counted today.
func (d *DB) DailyChecks(ctx context.Context, tenantID int64) (int, error) {
	var n int
	err := d.sql.QueryRowContext(ctx, `SELECT COALESCE(SUM(checks), 0) FROM tenant_daily WHERE tenant_id = ? AND day = ?`,
		tenantID, Day(d.Now())).Scan(&n)
	return n, err
}

// PurgeDailyBefore deletes the counts of days before t.
func (d *DB) PurgeDailyBefore(ctx context.Context, t time.Time) (int64, error) {
	res, err := d.sql.ExecContext(ctx, `DELETE FROM tenant_daily WHERE day < ?`, Day(t))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
