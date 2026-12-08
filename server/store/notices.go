package store

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Notifications of a tenant (Settings.Notify).
const (
	NotifyOwners    = ""          // the tenant's enabled owners (the default)
	NotifyAddresses = "addresses" // the addresses of Settings.NotifyTo
	NotifyOff       = "off"       // none
)

// SetTenantNotify sets who gets the tenant's e-mail notifications: mode
// NotifyOwners, NotifyAddresses (to) or NotifyOff.
func (d *DB) SetTenantNotify(ctx context.Context, tenantID int64, mode string, to []string) error {
	return d.tx(ctx, func(tx *dbTx) error {
		for _, kv := range []struct {
			key string
			val any
		}{{"notify", mode}, {"notify_to", to}} {
			var res sql.Result
			var err error
			empty := kv.val == ""
			if l, ok := kv.val.([]string); ok {
				empty = len(l) == 0
			}
			if empty {
				res, err = tx.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonRemove("settings_json", kv.key))+` WHERE id = ?`, tenantID)
			} else {
				b, _ := json.Marshal(kv.val)
				res, err = tx.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonSetJSON("settings_json", kv.key))+` WHERE id = ?`, string(b), tenantID)
			}
			if err := affected(res, err); err != nil {
				return err
			}
		}
		return nil
	})
}

// Notices returns the keys of the tenant's events already notified.
func (d *DB) Notices(ctx context.Context, tenantID int64) (map[string]bool, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT notice_key FROM notices WHERE tenant_id = ?`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out[k] = true
	}
	return out, rows.Err()
}

// AddNotices records the keys as notified (a key already there is
// kept).
func (d *DB) AddNotices(ctx context.Context, tenantID int64, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	return d.tx(ctx, func(tx *dbTx) error {
		for _, k := range keys {
			if _, err := tx.ExecContext(ctx, `INSERT INTO notices (tenant_id, notice_key, created_at) VALUES (?, ?, ?)
				ON CONFLICT (tenant_id, notice_key) DO NOTHING`, tenantID, k, d.now()); err != nil {
				return err
			}
		}
		return nil
	})
}

// DropNotices removes the tenant's notices of the keys (events that are
// over, so the same event notifies again should it come back).
func (d *DB) DropNotices(ctx context.Context, tenantID int64, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	return d.tx(ctx, func(tx *dbTx) error {
		for _, k := range keys {
			if _, err := tx.ExecContext(ctx, `DELETE FROM notices WHERE tenant_id = ? AND notice_key = ?`, tenantID, k); err != nil {
				return err
			}
		}
		return nil
	})
}
