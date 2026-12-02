package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// APIKey is a row of api_keys. The key itself is not stored, only its
// SHA-256 (KeyHash, hex) and its last four characters (Hint) to tell keys
// apart in lists.
type APIKey struct {
	ID         int64
	TenantID   int64
	Name       string
	KeyHash    string
	Hint       string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	ExpiresAt  *time.Time
	RevokedAt  *time.Time
}

const keyCols = `id, tenant_id, name, key_hash, hint, created_at, last_used_at, expires_at, revoked_at`

func scanKey(row interface{ Scan(...any) error }) (*APIKey, error) {
	var k APIKey
	var created int64
	var used, expires, revoked sql.NullInt64
	err := row.Scan(&k.ID, &k.TenantID, &k.Name, &k.KeyHash, &k.Hint, &created, &used, &expires, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	k.CreatedAt = time.Unix(created, 0).UTC()
	k.LastUsedAt, k.ExpiresAt, k.RevokedAt = nullTime(used), nullTime(expires), nullTime(revoked)
	return &k, nil
}

// Usable reports whether the key is neither revoked nor expired at now.
func (k *APIKey) Usable(now time.Time) bool {
	return k.RevokedAt == nil && (k.ExpiresAt == nil || now.Before(*k.ExpiresAt))
}

// CreateAPIKey stores a key of the tenant by its hash.
func (d *DB) CreateAPIKey(ctx context.Context, tenantID int64, name, keyHash, hint string, expires *time.Time) (*APIKey, error) {
	row := d.sql.QueryRowContext(ctx, `INSERT INTO api_keys (tenant_id, name, key_hash, hint, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)
		RETURNING `+keyCols, tenantID, name, keyHash, hint, d.now(), timeArg(expires))
	k, err := scanKey(row)
	if isUnique(err) {
		return nil, fmt.Errorf("api key: %w", ErrConflict)
	}
	return k, err
}

// CreateAPIKeyBy is CreateAPIKey on behalf of the tenant's user by, only
// while by is still enabled with its session alive (ErrActorGone): an
// owner whose disable came while its request for a key ran kept a way in
// by the key (review BR1).
func (d *DB) CreateAPIKeyBy(ctx context.Context, tenantID int64, name, keyHash, hint string, expires *time.Time, by Actor) (*APIKey, error) {
	var k *APIKey
	err := d.tx(ctx, func(tx *dbTx) error {
		if err := d.actorAlive(ctx, tx, tenantID, by); err != nil {
			return err
		}
		var err error
		k, err = scanKey(tx.QueryRowContext(ctx, `INSERT INTO api_keys (tenant_id, name, key_hash, hint, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)
			RETURNING `+keyCols, tenantID, name, keyHash, hint, d.now(), timeArg(expires)))
		if isUnique(err) {
			return fmt.Errorf("api key: %w", ErrConflict)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return k, nil
}

// APIKeyByHash returns the tenant's key with the hash, revoked and
// expired keys included (the caller tells 401 from 403).
func (d *DB) APIKeyByHash(ctx context.Context, tenantID int64, keyHash string) (*APIKey, error) {
	return scanKey(d.sql.QueryRowContext(ctx, `SELECT `+keyCols+` FROM api_keys WHERE tenant_id = ? AND key_hash = ?`, tenantID, keyHash))
}

// APIKeys lists the tenant's keys, newest first.
func (d *DB) APIKeys(ctx context.Context, tenantID int64) ([]*APIKey, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+keyCols+` FROM api_keys WHERE tenant_id = ? ORDER BY id DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ks []*APIKey
	for rows.Next() {
		k, err := scanKey(rows)
		if err != nil {
			return nil, err
		}
		ks = append(ks, k)
	}
	return ks, rows.Err()
}

// RevokeAPIKey revokes the tenant's key; revoking it again keeps the first
// time.
func (d *DB) RevokeAPIKey(ctx context.Context, tenantID, keyID int64) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE api_keys SET revoked_at = coalesce(revoked_at, ?) WHERE id = ? AND tenant_id = ?`, d.now(), keyID, tenantID)
	return affected(res, err)
}

// TouchAPIKey sets last_used_at of the tenant's key to now.
func (d *DB) TouchAPIKey(ctx context.Context, tenantID, keyID int64) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE api_keys SET last_used_at = ? WHERE id = ? AND tenant_id = ?`, d.now(), keyID, tenantID)
	return affected(res, err)
}
