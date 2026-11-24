package store

import (
	"context"
	"database/sql"
	"time"
)

// Backlog is the size of a queue in the database and the age of its
// oldest entry.
type Backlog struct {
	Count int64
	// Oldest is the creation of the oldest entry (zero: none).
	Oldest time.Time
}

// QueuedJobs returns how many jobs wait in state queued and since when the
// oldest waits (the metrics; one indexed scan of the queued jobs).
func (d *DB) QueuedJobs(ctx context.Context) (Backlog, error) {
	return d.backlog(ctx, `SELECT count(*), min(created_at) FROM jobs WHERE state = 'queued'`)
}

// PendingDeliveries returns how many callback deliveries are pending and
// since when the oldest is.
func (d *DB) PendingDeliveries(ctx context.Context) (Backlog, error) {
	return d.backlog(ctx, `SELECT count(*), min(created_at) FROM callback_deliveries WHERE state = 'pending'`)
}

func (d *DB) backlog(ctx context.Context, query string) (Backlog, error) {
	var b Backlog
	var oldest sql.NullInt64
	if err := d.sql.QueryRowContext(ctx, query).Scan(&b.Count, &oldest); err != nil {
		return b, err
	}
	if oldest.Valid {
		b.Oldest = time.Unix(oldest.Int64, 0).UTC()
	}
	return b, nil
}

// ProviderUsage is what the archive holds in one storage provider.
type ProviderUsage struct {
	Provider string
	Bytes    int64
	Objects  int64
	Archives int64
}

// ProviderUsages returns the archive's usage per storage provider, in
// name order; a provider without archives is missing.
func (d *DB) ProviderUsages(ctx context.Context) ([]ProviderUsage, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT provider, sum(size_bytes), sum(objects), count(*) FROM archives
		GROUP BY provider ORDER BY provider`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var us []ProviderUsage
	for rows.Next() {
		var u ProviderUsage
		if err := rows.Scan(&u.Provider, &u.Bytes, &u.Objects, &u.Archives); err != nil {
			return nil, err
		}
		us = append(us, u)
	}
	return us, rows.Err()
}
