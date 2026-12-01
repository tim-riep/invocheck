package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// TakeRate counts one request of key in the current fixed window of the
// given length and reports whether it is within limit; if not, retry is
// the time until the window ends. Every process on the database counts in
// the same row, so the limit holds across gateways; a client can get up
// to twice the limit across the edge of two windows (the drift accepted
// in the HA design, H4). limit <= 0 allows every request without counting.
func (d *DB) TakeRate(ctx context.Context, key string, window time.Duration, limit int) (ok bool, retry time.Duration, err error) {
	if limit <= 0 {
		return true, 0, nil
	}
	w := max(int64(window/time.Second), 1)
	now := d.now()
	start := now - now%w
	var n int64
	err = d.sql.QueryRowContext(ctx, `INSERT INTO rate_counters (key, win, n) VALUES (?, ?, 1)
		ON CONFLICT (key, win) DO UPDATE SET n = rate_counters.n + 1 WHERE rate_counters.n < ?
		RETURNING n`, key, start, limit).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return false, time.Duration(start+w-now) * time.Second, nil
	}
	if err != nil {
		return false, 0, err
	}
	return true, 0, nil
}

// PurgeRateCounters deletes the counters of windows that started before
// cutoff, and returns how many.
func (d *DB) PurgeRateCounters(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := d.sql.ExecContext(ctx, `DELETE FROM rate_counters WHERE win < ?`, cutoff.Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
