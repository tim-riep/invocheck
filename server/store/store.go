// Package store keeps the state of the server in SQLite (modernc.org/sqlite,
// pure Go): tenants, users, sessions and API keys. The schema is a list of
// SQL migrations embedded in the binary and applied in order on Open.
//
// Every repository method that reads or changes data of a tenant takes the
// tenant id and scopes its query by it, so one tenant's request cannot
// reach another tenant's rows by passing a foreign row id.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the database/sql driver "sqlite"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/tim-riep/invocheck/server/internal/sqliteuri"
)

//go:embed migrations/*.sql migrations/postgres/*.sql
var migrations embed.FS

// ErrNotFound is returned when no row matches.
var ErrNotFound = errors.New("not found")

// ErrUnsupported is returned by the features that only SQLite has (the
// backup with VACUUM INTO); on PostgreSQL its own tools (pg_dump,
// point-in-time recovery) take their place.
var ErrUnsupported = errors.New("not supported on PostgreSQL: use pg_dump or point-in-time recovery")

// ErrConflict is returned when a unique value is taken.
var ErrConflict = errors.New("already exists")

// DB is the main database.
type DB struct {
	sql  *conn
	path string
	// Now is the clock; tests replace it. On PostgreSQL it is the
	// database server's (see dbClock).
	Now func() time.Time
	// clock corrects Now on PostgreSQL (nil on SQLite).
	clock *dbClock
}

// Open opens (and creates) the database file at path, in WAL mode with a
// busy timeout and foreign keys on, and applies the migrations that are
// not applied yet.
func Open(ctx context.Context, path string) (*DB, error) {
	q := url.Values{}
	for _, p := range []string{"busy_timeout(10000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(NORMAL)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate") // writers take the lock at BEGIN, not on the first write
	db, err := sql.Open("sqlite", sqliteuri.DSN(path, q))
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	db.SetMaxOpenConns(8)
	d := &DB{sql: &conn{DB: db}, path: path, Now: time.Now}
	if err := d.Migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return d, nil
}

// Path is the database file; empty on PostgreSQL.
func (d *DB) Path() string { return d.path }

// Driver is the driver of the database: DriverSQLite or DriverPostgres.
func (d *DB) Driver() string {
	if d.sql.pg {
		return DriverPostgres
	}
	return DriverSQLite
}

// Close closes the database.
func (d *DB) Close() error {
	if d.clock != nil {
		d.clock.close()
	}
	return d.sql.Close()
}

// Ping checks the database is usable, for /healthz.
func (d *DB) Ping(ctx context.Context) error { return d.sql.PingContext(ctx) }

func (d *DB) now() int64 { return d.Now().Unix() }

// Migration is one embedded schema change.
type Migration struct {
	Version int
	Name    string
	SQL     string
}

// Migrations returns the embedded SQLite migrations in order. A file is
// named NNNN_name.sql.
func Migrations() ([]Migration, error) { return readMigrations("migrations") }

// PostgresMigrations returns the embedded PostgreSQL migrations in order;
// they carry the same versions as the SQLite ones.
func PostgresMigrations() ([]Migration, error) { return readMigrations("migrations/postgres") }

func readMigrations(dir string) ([]Migration, error) {
	entries, err := fs.ReadDir(migrations, dir)
	if err != nil {
		return nil, err
	}
	var ms []Migration
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		num, _, ok := strings.Cut(e.Name(), "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil || v <= 0 {
			return nil, fmt.Errorf("store: migration %s: name is not NNNN_name.sql", e.Name())
		}
		b, err := migrations.ReadFile(dir + "/" + e.Name())
		if err != nil {
			return nil, err
		}
		ms = append(ms, Migration{Version: v, Name: e.Name(), SQL: string(b)})
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].Version < ms[j].Version })
	for i := 1; i < len(ms); i++ {
		if ms[i].Version == ms[i-1].Version {
			return nil, fmt.Errorf("store: two migrations with version %d", ms[i].Version)
		}
	}
	return ms, nil
}

// Migrate applies the migrations not yet recorded in schema_version, each
// in its own transaction. Running it again changes nothing.
func (d *DB) Migrate(ctx context.Context) error {
	err := d.tx(ctx, func(tx *dbTx) error {
		if err := lockMigrations(ctx, tx); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_version (
		version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at BIGINT NOT NULL)`)
		return err
	})
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	ms, err := Migrations()
	if d.sql.pg {
		ms, err = PostgresMigrations()
	}
	if err != nil {
		return err
	}
	for _, m := range ms {
		err := d.tx(ctx, func(tx *dbTx) error {
			if err := lockMigrations(ctx, tx); err != nil {
				return err
			}
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM schema_version WHERE version = ?`, m.Version).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return nil
			}
			if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO schema_version (version, name, applied_at) VALUES (?, ?, ?)`, m.Version, m.Name, d.now())
			return err
		})
		if err != nil {
			return fmt.Errorf("store: migration %s: %w", m.Name, err)
		}
	}
	return nil
}

// lockMigrations makes the migration transaction tx wait for any other
// process migrating the same PostgreSQL database (a lock held until tx
// ends), so gateways starting at once apply each migration once. SQLite
// needs none: its transactions take the write lock at BEGIN.
func lockMigrations(ctx context.Context, tx *dbTx) error {
	if !tx.c.pg {
		return nil
	}
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(?)`, migrationLock)
	return err
}

// SchemaVersion is the highest applied migration.
func (d *DB) SchemaVersion(ctx context.Context) (int, error) {
	var v sql.NullInt64
	err := d.sql.QueryRowContext(ctx, `SELECT max(version) FROM schema_version`).Scan(&v)
	return int(v.Int64), err
}

func (d *DB) tx(ctx context.Context, fn func(*dbTx) error) error {
	tx, err := d.sql.begin(ctx)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// isUnique reports whether err is a violated UNIQUE constraint (SQLite's
// message, PostgreSQL's SQLSTATE 23505).
func isUnique(err error) bool {
	if err == nil {
		return false
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "23505"
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func nullTime(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(v.Int64, 0).UTC()
	return &t
}

func timeArg(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}
