package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/tim-riep/invocheck/server/internal/sqldialect"
)

// migrationLock is the key of the PostgreSQL advisory lock taken while a
// migration is applied ("invochk" in ASCII).
const migrationLock int64 = 0x696e766f63686b

// OpenPostgres opens the main database on PostgreSQL (dsn as pgx takes
// it: a postgres:// URL or key=value pairs) and applies the PostgreSQL
// migrations not applied yet. The schema is the one of SQLite, with the
// same migration versions; times are Unix seconds and flags 0 or 1 in
// BIGINT columns, so the repositories are the same on both drivers.
func OpenPostgres(ctx context.Context, dsn string) (*DB, error) {
	return openPostgres(ctx, dsn, "")
}

// openPostgres is OpenPostgres with an optional search_path, which the
// tests use to give every test a schema of its own.
func openPostgres(ctx context.Context, dsn, schema string) (*DB, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("store: postgres dsn: %w", err)
	}
	if schema != "" {
		cfg.RuntimeParams["search_path"] = schema
	}
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(16)
	db.SetConnMaxIdleTime(5 * time.Minute)
	clock := &dbClock{db: db, stop: make(chan struct{})}
	d := &DB{sql: &conn{DB: db, pg: true}, Now: clock.now, clock: clock}
	pctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := db.PingContext(pctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: postgres: %w", err)
	}
	if err := clock.measure(pctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("store: postgres: %w", err)
	}
	if err := d.Migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	go clock.run()
	return d, nil
}

// CopyTo copies the rows of this SQLite database into dst, an empty main
// database on PostgreSQL at the same schema version (HA milestone H9,
// `db copy`), and returns the rows per table; see sqldialect.Copy.
func (d *DB) CopyTo(ctx context.Context, dst *DB) (map[string]int64, error) {
	if d.sql.pg || !dst.sql.pg {
		return nil, fmt.Errorf("store: copy goes from SQLite to PostgreSQL")
	}
	a, err := d.SchemaVersion(ctx)
	if err != nil {
		return nil, err
	}
	b, err := dst.SchemaVersion(ctx)
	if err != nil {
		return nil, err
	}
	if a != b {
		return nil, fmt.Errorf("store: copy: schema version %d of the source, %d of the destination", a, b)
	}
	return sqldialect.Copy(ctx, d.sql.DB, dst.sql.DB, "schema_version")
}
