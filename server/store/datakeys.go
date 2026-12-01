package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// DataKey is a row of data_keys: a tenant's data key for the encryption
// of its archive, wrapped by the master key MasterID.
type DataKey struct {
	ID        string
	TenantID  int64
	MasterID  string
	Wrapped   []byte
	CreatedAt time.Time
}

const dataKeyCols = `id, tenant_id, master_id, wrapped, created_at`

func scanDataKey(row interface{ Scan(...any) error }) (*DataKey, error) {
	var k DataKey
	var created int64
	err := row.Scan(&k.ID, &k.TenantID, &k.MasterID, &k.Wrapped, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	k.CreatedAt = time.Unix(created, 0).UTC()
	return &k, nil
}

// CreateDataKey records a data key (CreatedAt is set to now).
// ErrConflict if its id is taken.
func (d *DB) CreateDataKey(ctx context.Context, k *DataKey) error {
	k.CreatedAt = d.Now().UTC().Truncate(time.Second)
	_, err := d.sql.ExecContext(ctx, `INSERT INTO data_keys (`+dataKeyCols+`) VALUES (?, ?, ?, ?, ?)`,
		k.ID, k.TenantID, k.MasterID, k.Wrapped, k.CreatedAt.Unix())
	if isUnique(err) {
		return ErrConflict
	}
	return err
}

// CurrentDataKey is the tenant's newest data key; ErrNotFound if it has
// none.
func (d *DB) CurrentDataKey(ctx context.Context, tenantID int64) (*DataKey, error) {
	return scanDataKey(d.sql.QueryRowContext(ctx, `SELECT `+dataKeyCols+` FROM data_keys WHERE tenant_id = ?
		ORDER BY created_at DESC, rowid DESC LIMIT 1`, tenantID))
}

// DataKey is the tenant's data key of the id; ErrNotFound if the tenant
// has none of that id.
func (d *DB) DataKey(ctx context.Context, tenantID int64, id string) (*DataKey, error) {
	return scanDataKey(d.sql.QueryRowContext(ctx, `SELECT `+dataKeyCols+` FROM data_keys WHERE tenant_id = ? AND id = ?`, tenantID, id))
}

// DataKeys are all data keys, by tenant and age.
func (d *DB) DataKeys(ctx context.Context) ([]*DataKey, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+dataKeyCols+` FROM data_keys ORDER BY tenant_id, created_at, rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ks []*DataKey
	for rows.Next() {
		k, err := scanDataKey(rows)
		if err != nil {
			return nil, err
		}
		ks = append(ks, k)
	}
	return ks, rows.Err()
}

// RewrapDataKey replaces the wrapping of a data key (master key
// rotation); ErrNotFound if there is no such key.
func (d *DB) RewrapDataKey(ctx context.Context, id, masterID string, wrapped []byte) error {
	return affected(d.sql.ExecContext(ctx, `UPDATE data_keys SET master_id = ?, wrapped = ? WHERE id = ?`, masterID, wrapped, id))
}

// PlainArchives are up to limit of the archives whose objects are not
// sealed, after the id after.
func (d *DB) PlainArchives(ctx context.Context, after int64, limit int) ([]*Archive, error) {
	return scanArchives(d.sql.QueryContext(ctx, `SELECT `+archiveCols+archiveFrom+`WHERE a.encrypted = 0 AND a.id > ? ORDER BY a.id LIMIT ?`, after, limit))
}

// SetArchiveEncrypted marks an archive's objects sealed, with the size
// they have now, and changes the tenant's usage by the difference.
// ErrNotFound if the archive is gone.
func (d *DB) SetArchiveEncrypted(ctx context.Context, a *Archive, size int64) error {
	return d.tx(ctx, func(tx *sql.Tx) error {
		var old int64
		err := tx.QueryRowContext(ctx, `SELECT size_bytes FROM archives WHERE tenant_id = ? AND id = ?`, a.TenantID, a.ID).Scan(&old)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE archives SET encrypted = 1, size_bytes = ? WHERE id = ?`, size, a.ID); err != nil {
			return err
		}
		return d.addUsage(ctx, tx, a.TenantID, size-old, 0)
	})
}

// EncryptionStatus counts a tenant's archives and those sealed.
func (d *DB) EncryptionStatus(ctx context.Context, tenantID int64) (archives, encrypted int64, err error) {
	err = d.sql.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(encrypted), 0) FROM archives WHERE tenant_id = ?`, tenantID).Scan(&archives, &encrypted)
	return archives, encrypted, err
}
