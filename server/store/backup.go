package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"

	"github.com/tim-riep/invocheck/server/internal/sqliteuri"
)

// Backup writes a consistent copy of the database to dest with VACUUM
// INTO, while the server runs: it reads one snapshot of the database
// (WAL included) and writes a compact file without a WAL. dest must not
// exist. The copy is readable by the owner only (0600), as it holds the
// hashes of passwords and API keys and the tenants' callback and OIDC
// secrets; VACUUM INTO alone created it by the umask, world-readable as a
// rule.
func (d *DB) Backup(ctx context.Context, dest string) error {
	if d.sql.pg {
		return ErrUnsupported
	}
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
	db, err := sql.Open("sqlite", sqliteuri.DSN(path, q))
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
	return d.tx(ctx, func(tx *dbTx) error {
		var slug string
		err := tx.QueryRowContext(ctx, `SELECT slug FROM tenants WHERE id = ?`, tenantID).Scan(&slug)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO deleted_tenants (id, slug, deleted_at) VALUES (?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET slug = excluded.slug, deleted_at = excluded.deleted_at`, tenantID, slug, d.now()); err != nil {
			return err
		}
		return affected(tx.ExecContext(ctx, `DELETE FROM tenants WHERE id = ?`, tenantID))
	})
}

// RestoreCopy writes a consistent copy of the database file at src to
// dest (which must not exist) for a restore, as CheckBackup reads it: a
// -wal beside src (the database a restore kept, after a crash) is part
// of it. A copy of the file alone lacked the changes in the WAL, though
// the check had read them. src is opened read-only, and dest is synced
// to the disk.
func RestoreCopy(ctx context.Context, src, dest string) error {
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("store: %w", err)
	}
	q := url.Values{}
	q.Set("mode", "ro")
	q.Add("_pragma", "busy_timeout(10000)")
	db, err := sql.Open("sqlite", sqliteuri.DSN(src, q))
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	defer db.Close()
	d := &DB{sql: &conn{DB: db}, path: src}
	if err := d.Backup(ctx, dest); err != nil {
		return err
	}
	f, err := os.OpenFile(dest, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return fmt.Errorf("store: %w", err)
	}
	return f.Close()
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
	db, err := sql.Open("sqlite", sqliteuri.DSN(src, q))
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	defer db.Close()
	d := &DB{sql: &conn{DB: db}, path: src}
	return d.Backup(ctx, dest)
}

// KnownTenants returns the ids and slugs of the tenants of the database
// file at path, present and deleted, read-only. A restore reads them
// from the database it replaces (ForgetTenants).
func KnownTenants(ctx context.Context, path string) (map[int64]string, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	q := url.Values{}
	q.Set("mode", "ro")
	q.Add("_pragma", "busy_timeout(10000)")
	db, err := sql.Open("sqlite", sqliteuri.DSN(path, q))
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer db.Close()
	known := map[int64]string{}
	read := func(query string) error {
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			return fmt.Errorf("store: %s: %w", path, err)
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var slug string
			if err := rows.Scan(&id, &slug); err != nil {
				return err
			}
			known[id] = slug
		}
		return rows.Err()
	}
	if err := read(`SELECT id, slug FROM tenants`); err != nil {
		return nil, err
	}
	// deleted_tenants came with migration 9.
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'deleted_tenants'`).Scan(&n); err != nil {
		return nil, fmt.Errorf("store: %s: %w", path, err)
	}
	if n > 0 {
		if err := read(`SELECT id, slug FROM deleted_tenants`); err != nil {
			return nil, err
		}
	}
	return known, nil
}

// ForgetTenants records the tenants of known that the database does not
// have as deleted, so their ids are not given to a new tenant again, and
// returns the slugs of those it recorded. After a restore, these are the tenants
// created (or deleted) after the backup: the measurement keeps their
// counts by id, which a new tenant given the id would add to.
func (d *DB) ForgetTenants(ctx context.Context, known map[int64]string) ([]string, error) {
	var slugs []string
	err := d.tx(ctx, func(tx *dbTx) error {
		slugs = nil
		for id, slug := range known {
			res, err := tx.ExecContext(ctx, `INSERT INTO deleted_tenants (id, slug, deleted_at)
				SELECT CAST(? AS BIGINT), CAST(? AS TEXT), CAST(? AS BIGINT) WHERE NOT EXISTS (SELECT 1 FROM tenants WHERE id = ?)
				ON CONFLICT DO NOTHING`, id, slug, d.now(), id)
			if err != nil {
				return err
			}
			if k, _ := res.RowsAffected(); k > 0 {
				slugs = append(slugs, slug)
			}
		}
		return nil
	})
	slices.Sort(slugs)
	return slugs, err
}

// Restrictions are what the database a restore replaces had shut that the
// backup may have open: API keys revoked, users disabled or unlinked from
// their single sign-on account and tenants disabled or deleted after the
// backup was written. A restore keeps them (only in
// that direction: a key created after the backup is gone, a user enabled
// again after it stays disabled), so a key revoked because it leaked, or
// a user or tenant disabled for abuse, does not come back with the
// backup.
type Restrictions struct {
	// RevokedKeys maps the hash of a revoked key to its revocation time.
	RevokedKeys map[string]int64
	// DisabledUsers are the users disabled, by id with tenant and e-mail
	// (an id of a user deleted with its tenant may be another's since).
	DisabledUsers []UserRef
	// Unlinked are the tenants' users with their single sign-on link
	// (Subject, empty without one): a link removed or replaced after the
	// backup (its account at the provider taken over or passed on) does
	// not come back; a replaced one is set again (AM1).
	Unlinked []UserRef
	// DisabledTenants maps the id of a tenant disabled or deleted to its
	// slug.
	DisabledTenants map[int64]string
	// DeletedTenants maps the id of a tenant deleted to its slug (a part
	// of DisabledTenants): the restore names those it brings back.
	DeletedTenants map[int64]string
	// DataKeys are the tenants' data keys (encryption at rest): one made
	// after the backup (a tenant's first sealed object, keys rotate
	// -data-keys) seals objects the backup cannot read without it.
	DataKeys []DataKey
	// Links are the token hashes of the share links and the submission
	// links the database has, by table (report_shares, submit_links; a
	// table it lacks is not in the map): a link deleted after the backup,
	// because it was given to the wrong person or leaked, does not work
	// again (BY1).
	Links map[string]map[string]bool
}

// linkTables are the tables of links whose tokens a restore keeps
// deleted (Restrictions.Links).
var linkTables = []string{"report_shares", "submit_links"}

// UserRef names a user by id, tenant (Platform for administrators) and
// e-mail address.
type UserRef struct {
	ID       int64
	TenantID int64
	Email    string
	// Subject is the user's single sign-on link, only in Unlinked, with
	// the issuer and client id of the tenant's single sign-on it was
	// made for: a subject names an account only at its issuer (V3).
	Subject, Issuer, ClientID string
}

// ReadRestrictions reads the restrictions of the database file at path,
// read-only (a restore reads the database it replaces).
func ReadRestrictions(ctx context.Context, path string) (*Restrictions, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	q := url.Values{}
	q.Set("mode", "ro")
	q.Add("_pragma", "busy_timeout(10000)")
	db, err := sql.Open("sqlite", sqliteuri.DSN(path, q))
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer db.Close()
	r := &Restrictions{RevokedKeys: map[string]int64{}, DisabledTenants: map[int64]string{}, DeletedTenants: map[int64]string{}}
	each := func(query string, scan func(*sql.Rows) error) error {
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			return fmt.Errorf("store: %s: %w", path, err)
		}
		defer rows.Close()
		for rows.Next() {
			if err := scan(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	if err := each(`SELECT key_hash, revoked_at FROM api_keys WHERE revoked_at IS NOT NULL`, func(rows *sql.Rows) error {
		var h string
		var at int64
		if err := rows.Scan(&h, &at); err != nil {
			return err
		}
		r.RevokedKeys[h] = at
		return nil
	}); err != nil {
		return nil, err
	}
	if err := each(`SELECT id, coalesce(tenant_id, 0), email FROM users WHERE enabled = 0`, func(rows *sql.Rows) error {
		var u UserRef
		if err := rows.Scan(&u.ID, &u.TenantID, &u.Email); err != nil {
			return err
		}
		r.DisabledUsers = append(r.DisabledUsers, u)
		return nil
	}); err != nil {
		return nil, err
	}
	for _, q := range []struct {
		query string
		to    *[]UserRef
	}{
		{`SELECT u.id, u.tenant_id, u.email, coalesce(u.oidc_subject, ''), coalesce(c.issuer, ''), coalesce(c.client_id, '')
			FROM users u LEFT JOIN oidc_configs c ON c.tenant_id = u.tenant_id WHERE u.tenant_id IS NOT NULL`, &r.Unlinked},
	} {
		if err := each(q.query, func(rows *sql.Rows) error {
			var u UserRef
			if err := rows.Scan(&u.ID, &u.TenantID, &u.Email, &u.Subject, &u.Issuer, &u.ClientID); err != nil {
				return err
			}
			*q.to = append(*q.to, u)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	// A tenant deleted after the backup comes back disabled (deleted_tenants
	// came with migration 9).
	tenants := `SELECT id, slug FROM tenants WHERE enabled = 0`
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'deleted_tenants'`).Scan(&n); err != nil {
		return nil, fmt.Errorf("store: %s: %w", path, err)
	}
	if n > 0 {
		tenants += ` UNION SELECT id, slug FROM deleted_tenants`
		if err := each(`SELECT id, slug FROM deleted_tenants`, func(rows *sql.Rows) error {
			var id int64
			var slug string
			if err := rows.Scan(&id, &slug); err != nil {
				return err
			}
			r.DeletedTenants[id] = slug
			return nil
		}); err != nil {
			return nil, err
		}
	}
	if err := each(tenants, func(rows *sql.Rows) error {
		var id int64
		var slug string
		if err := rows.Scan(&id, &slug); err != nil {
			return err
		}
		r.DisabledTenants[id] = slug
		return nil
	}); err != nil {
		return nil, err
	}
	// data_keys came with migration 11.
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'data_keys'`).Scan(&n); err != nil {
		return nil, fmt.Errorf("store: %s: %w", path, err)
	}
	if n > 0 {
		if err := each(`SELECT `+dataKeyCols+` FROM data_keys ORDER BY created_at, rowid`, func(rows *sql.Rows) error {
			k, err := scanDataKey(rows)
			if err != nil {
				return err
			}
			r.DataKeys = append(r.DataKeys, *k)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	r.Links = map[string]map[string]bool{}
	for _, table := range linkTables {
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil {
			return nil, fmt.Errorf("store: %s: %w", path, err)
		}
		if n == 0 {
			continue
		}
		hashes := map[string]bool{}
		if err := each(`SELECT token_hash FROM `+table, func(rows *sql.Rows) error {
			var h string
			if err := rows.Scan(&h); err != nil {
				return err
			}
			hashes[h] = true
			return nil
		}); err != nil {
			return nil, err
		}
		r.Links[table] = hashes
	}
	return r, nil
}

// KeepLinks deletes the share and submission links that the database
// has and r does not (deleted after the backup), of the tables r read,
// and returns how many. A link created after the backup is not in the
// database anyway.
func (d *DB) KeepLinks(ctx context.Context, r *Restrictions) (int, error) {
	n := 0
	err := d.tx(ctx, func(tx *dbTx) error {
		n = 0
		for _, table := range linkTables {
			kept, ok := r.Links[table]
			if !ok {
				continue
			}
			rows, err := tx.QueryContext(ctx, `SELECT token_hash FROM `+table)
			if err != nil {
				return err
			}
			var gone []string
			for rows.Next() {
				var h string
				if err := rows.Scan(&h); err != nil {
					rows.Close()
					return err
				}
				if !kept[h] {
					gone = append(gone, h)
				}
			}
			if err := rows.Close(); err != nil {
				return err
			}
			if err := rows.Err(); err != nil {
				return err
			}
			for _, h := range gone {
				res, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE token_hash = ?`, h)
				if err != nil {
					return err
				}
				m, err := res.RowsAffected()
				if err != nil {
					return err
				}
				n += int(m)
			}
		}
		return nil
	})
	return n, err
}

// KeepDataKeys records the data keys of r that the database lacks, of
// its tenants, and returns how many: objects sealed after the backup
// with a data key made after it (a tenant's first sealed object, or keys
// rotate -data-keys) stay readable after a restore, instead of lost with
// the key. A key the database has already is left as it is.
func (d *DB) KeepDataKeys(ctx context.Context, r *Restrictions) (int, error) {
	n := 0
	err := d.tx(ctx, func(tx *dbTx) error {
		n = 0
		for _, k := range r.DataKeys {
			res, err := tx.ExecContext(ctx, `INSERT INTO data_keys (`+dataKeyCols+`) SELECT ?, ?, ?, ?, ?
				WHERE EXISTS (SELECT 1 FROM tenants WHERE id = ?) ON CONFLICT DO NOTHING`,
				k.ID, k.TenantID, k.MasterID, k.Wrapped, k.CreatedAt.Unix(), k.TenantID)
			if err != nil {
				return err
			}
			m, err := res.RowsAffected()
			if err != nil {
				return err
			}
			n += int(m)
		}
		return nil
	})
	return n, err
}

// KeepRestrictions applies r to the database: it revokes the keys,
// disables the users and the tenants that r has and the database has
// open, removes the single sign-on links r does not have, and ends the sessions of those users and
// tenants. It returns how many keys, users and tenants it changed.
func (d *DB) KeepRestrictions(ctx context.Context, r *Restrictions) (keys, users, tenants int, err error) {
	err = d.tx(ctx, func(tx *dbTx) error {
		keys, users, tenants = 0, 0, 0
		count := func(res sql.Result, err error) (int, error) {
			if err != nil {
				return 0, err
			}
			n, err := res.RowsAffected()
			return int(n), err
		}
		for h, at := range r.RevokedKeys {
			n, err := count(tx.ExecContext(ctx, `UPDATE api_keys SET revoked_at = ? WHERE key_hash = ? AND revoked_at IS NULL`, at, h))
			if err != nil {
				return err
			}
			keys += n
		}
		changed, cleared := map[int64]bool{}, map[int64]bool{}
		for _, c := range []struct {
			users   []UserRef
			query   string
			subject bool
		}{
			{r.DisabledUsers, `UPDATE users SET enabled = 0 WHERE id = ? AND coalesce(tenant_id, 0) = ? AND email = ? AND enabled = 1`, false},
			// A link the replaced database does not have, or has to
			// another account, goes.
			{r.Unlinked, `UPDATE users SET oidc_subject = NULL WHERE id = ? AND tenant_id = ? AND email = ? AND oidc_subject IS NOT NULL AND oidc_subject <> ?`, true},
		} {
			for _, u := range c.users {
				args := []any{u.ID, u.TenantID, u.Email}
				if c.subject {
					args = append(args, u.Subject)
				}
				n, err := count(tx.ExecContext(ctx, c.query, args...))
				if err != nil {
					return err
				}
				if n == 0 {
					continue
				}
				if c.subject {
					cleared[u.ID] = true
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND coalesce(tenant_id, 0) = ?`, u.ID, u.TenantID); err != nil {
					return err
				}
				if !changed[u.ID] {
					changed[u.ID] = true
					users++
				}
			}
		}
		// A link replaced since the backup is set again where no other
		// user of the tenant has it: the account linked before stays
		// refused, while a user without a link would be linked by the
		// next login with the address, whoever's account it is (AM1).
		// Only while the restored tenant signs on at the issuer and with
		// the client id the link was made for: at another issuer the same
		// subject is another person's account (V3), so the user stays
		// without a link, as a change of the issuer leaves them (AN1).
		for _, u := range r.Unlinked {
			if u.Subject == "" || !cleared[u.ID] {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE users SET oidc_subject = ? WHERE id = ? AND tenant_id = ? AND email = ? AND oidc_subject IS NULL
				AND NOT EXISTS (SELECT 1 FROM users o WHERE o.tenant_id = ? AND o.oidc_subject = ?)
				AND coalesce((SELECT issuer FROM oidc_configs WHERE tenant_id = ?), '') = ?
				AND coalesce((SELECT client_id FROM oidc_configs WHERE tenant_id = ?), '') = ?`,
				u.Subject, u.ID, u.TenantID, u.Email, u.TenantID, u.Subject, u.TenantID, u.Issuer, u.TenantID, u.ClientID); err != nil {
				return err
			}
		}
		for id, slug := range r.DisabledTenants {
			n, err := count(tx.ExecContext(ctx, `UPDATE tenants SET enabled = 0 WHERE id = ? AND slug = ? AND enabled = 1`, id, slug))
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE tenant_id = ?`, id); err != nil {
				return err
			}
			tenants += n
		}
		return nil
	})
	return keys, users, tenants, err
}

// TenantsBack returns the slugs of the tenants of deleted (id to slug)
// that the database has, sorted: after a restore, the tenants deleted
// after the backup that came back with it.
func (d *DB) TenantsBack(ctx context.Context, deleted map[int64]string) ([]string, error) {
	var back []string
	for id, slug := range deleted {
		t, err := d.Tenant(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if t.Slug == slug {
			back = append(back, slug)
		}
	}
	slices.Sort(back)
	return back, nil
}

// SlugTakenBefore reports whether a tenant other than tenantID had slug
// before (a deleted tenant, or one a restore forgot): objects below the
// slug that no row names may be that tenant's.
func (d *DB) SlugTakenBefore(ctx context.Context, slug string, tenantID int64) (bool, error) {
	var n int
	err := d.sql.QueryRowContext(ctx, `SELECT count(*) FROM deleted_tenants WHERE slug = ? AND id != ?`, slug, tenantID).Scan(&n)
	return n > 0, err
}
