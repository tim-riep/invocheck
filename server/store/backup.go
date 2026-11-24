package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
)

// Backup writes a consistent copy of the database to dest with VACUUM
// INTO, while the server runs: it reads one snapshot of the database
// (WAL included) and writes a compact file without a WAL. dest must not
// exist. The copy is readable by the owner only (0600), as it holds the
// hashes of passwords and API keys and the tenants' callback and OIDC
// secrets; VACUUM INTO alone created it by the umask, world-readable as a
// rule.
func (d *DB) Backup(ctx context.Context, dest string) error {
	// VACUUM INTO writes into an empty file that exists; O_EXCL refuses
	// one that exists already, also a link.
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("store: backup: %s exists", dest)
	}
	if err != nil {
		return fmt.Errorf("store: backup: %w", err)
	}
	f.Close()
	if _, err := d.sql.ExecContext(ctx, `VACUUM INTO ?`, dest); err != nil {
		os.Remove(dest)
		return fmt.Errorf("store: backup: %w", err)
	}
	return nil
}

// CheckBackup opens the database file at path read-only, runs SQLite's
// integrity check on it and returns its schema version. A restore checks
// the file with it first.
func CheckBackup(ctx context.Context, path string) (int, error) {
	if _, err := os.Stat(path); err != nil {
		return 0, fmt.Errorf("store: %w", err)
	}
	q := url.Values{}
	q.Set("mode", "ro")
	q.Add("_pragma", "busy_timeout(10000)")
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return 0, fmt.Errorf("store: %w", err)
	}
	defer db.Close()
	var res string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&res); err != nil {
		return 0, fmt.Errorf("store: %s: %w", path, err)
	}
	if res != "ok" {
		return 0, fmt.Errorf("store: %s: integrity check: %s", path, res)
	}
	var v sql.NullInt64
	if err := db.QueryRowContext(ctx, `SELECT max(version) FROM schema_version`).Scan(&v); err != nil {
		return 0, fmt.Errorf("store: %s is no database of the server: %w", path, err)
	}
	return int(v.Int64), nil
}

// DeleteTenant removes the tenant and, by the foreign keys, every row of
// it: users, sessions, API keys, jobs, callbacks, domains, OIDC, archives
// (the rows; their objects are the caller's), usage, daily counts and
// its audit log. The caller removes the files first.
func (d *DB) DeleteTenant(ctx context.Context, tenantID int64) error {
	if tenantID == Platform {
		return ErrNotFound
	}
	return d.tx(ctx, func(tx *sql.Tx) error {
		var slug string
		err := tx.QueryRowContext(ctx, `SELECT slug FROM tenants WHERE id = ?`, tenantID).Scan(&slug)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO deleted_tenants (id, slug, deleted_at) VALUES (?, ?, ?)`, tenantID, slug, d.now()); err != nil {
			return err
		}
		return affected(tx.ExecContext(ctx, `DELETE FROM tenants WHERE id = ?`, tenantID))
	})
}

// BackupFile writes a consistent copy of the SQLite database at src (any
// of the server's: measure.db, outbox.db) to dest with VACUUM INTO, as
// Backup does; src must exist.
func BackupFile(ctx context.Context, src, dest string) error {
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("store: backup: %w", err)
	}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(10000)")
	db, err := sql.Open("sqlite", "file:"+src+"?"+q.Encode())
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	defer db.Close()
	d := &DB{sql: db, path: src}
	return d.Backup(ctx, dest)
}
