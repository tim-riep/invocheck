package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Check slots across gateways: how many checks of a tenant run at once on
// all gateways of one database. Each gateway (holder) keeps a row per
// tenant with the number of the tenant's checks it runs, valid until a
// time it renews (HoldSlots); the rows of a gateway that died run out.

// TakeSlot takes a check slot of the tenant for holder, valid until ttl
// from now, if the tenant's live slots on every holder are fewer than
// limit, and reports whether it did. limit <= 0 takes none and allows.
// Takers of one tenant are serialised (on PostgreSQL by locking the
// tenant's row; SQLite's transactions are immediate), so two gateways
// never take the last slot both.
func (d *DB) TakeSlot(ctx context.Context, tenantID int64, holder string, limit int, ttl time.Duration) (bool, error) {
	if limit <= 0 {
		return true, nil
	}
	ok := false
	err := d.tx(ctx, func(tx *dbTx) error {
		now := d.now()
		if d.sql.pg {
			var id int64
			err := tx.QueryRowContext(ctx, `SELECT id FROM tenants WHERE id = ? FOR UPDATE`, tenantID).Scan(&id)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		var n int64
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(sum(n), 0) FROM check_slots WHERE tenant_id = ? AND until > ?`, tenantID, now).Scan(&n); err != nil {
			return err
		}
		if n >= int64(limit) {
			return nil
		}
		// A row of the holder that ran out (the gateway stalled) counts
		// again from nothing: its checks were counted as gone meanwhile.
		if _, err := tx.ExecContext(ctx, `INSERT INTO check_slots (tenant_id, holder, n, until) VALUES (?, ?, 1, ?)
			ON CONFLICT (tenant_id, holder) DO UPDATE SET
				n = CASE WHEN check_slots.until > ? THEN check_slots.n + 1 ELSE 1 END, until = excluded.until`,
			tenantID, holder, now+leaseSeconds(ttl), now); err != nil {
			return err
		}
		ok = true
		return nil
	})
	return ok, err
}

// GiveSlot gives a slot of TakeSlot back.
func (d *DB) GiveSlot(ctx context.Context, tenantID int64, holder string) error {
	return d.tx(ctx, func(tx *dbTx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE check_slots SET n = n - 1 WHERE tenant_id = ? AND holder = ? AND n > 0`, tenantID, holder); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM check_slots WHERE tenant_id = ? AND holder = ? AND n <= 0`, tenantID, holder)
		return err
	})
}

// HoldSlots sets holder's slots to held (tenant id → slots), valid until
// ttl from now, and removes its rows of other tenants; a gateway calls it
// regularly, so its slots stay live and a count a failed GiveSlot left
// is corrected. It also removes every holder's rows that ran out an hour
// ago. An empty held gives every slot of holder up (at a stop).
func (d *DB) HoldSlots(ctx context.Context, holder string, held map[int64]int, ttl time.Duration) error {
	return d.tx(ctx, func(tx *dbTx) error {
		now := d.now()
		if _, err := tx.ExecContext(ctx, `DELETE FROM check_slots WHERE holder = ? OR until < ?`, holder, now-3600); err != nil {
			return err
		}
		for t, n := range held {
			if n <= 0 {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO check_slots (tenant_id, holder, n, until) VALUES (?, ?, ?, ?)`,
				t, holder, n, now+leaseSeconds(ttl)); err != nil {
				return err
			}
		}
		return nil
	})
}

// Slots is the tenant's live check slots on every holder.
func (d *DB) Slots(ctx context.Context, tenantID int64) (int, error) {
	var n int
	err := d.sql.QueryRowContext(ctx, `SELECT coalesce(sum(n), 0) FROM check_slots WHERE tenant_id = ? AND until > ?`, tenantID, d.now()).Scan(&n)
	return n, err
}
