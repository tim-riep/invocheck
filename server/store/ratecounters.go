package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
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
	key = rateKey(key)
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

// ResetRate forgets the counts of key in every window (TakeRate), as
// after a successful login.
func (d *DB) ResetRate(ctx context.Context, key string) error {
	_, err := d.sql.ExecContext(ctx, `DELETE FROM rate_counters WHERE key = ?`, rateKey(key))
	return err
}

// rateKey is key as it is stored: a key PostgreSQL cannot hold as text (a
// NUL byte, as the login limit's tenant\x00address, or bytes that are not
// UTF-8, from a client's input) by its SHA-256, so it is counted there
// too instead of failing (and letting every attempt through); a key that
// looks like such a hash is hashed as well, so no two keys share a row.
func rateKey(key string) string {
	if Storable(key) && !strings.HasPrefix(key, "sha256:") {
		return key
	}
	h := sha256.Sum256([]byte(key))
	return "sha256:" + hex.EncodeToString(h[:])
}

// Storable reports whether s can be stored as text on both databases:
// UTF-8 without a NUL byte (PostgreSQL refuses either; SQLite stores
// them).
func Storable(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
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
