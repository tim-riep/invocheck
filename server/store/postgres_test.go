package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // the database/sql driver "pgx"
)

// openPG opens the main database on the PostgreSQL of INVOCHECK_TEST_PG
// in a new schema, which is dropped when the test ends. The test is
// skipped without INVOCHECK_TEST_PG.
func openPG(t *testing.T) *DB {
	t.Helper()
	d, _ := openPGSchema(t)
	return d
}

func openPGSchema(t *testing.T) (*DB, string) {
	t.Helper()
	dsn := os.Getenv("INVOCHECK_TEST_PG")
	if dsn == "" {
		t.Skip("INVOCHECK_TEST_PG is not set")
	}
	ctx := context.Background()
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	b := make([]byte, 6)
	rand.Read(b)
	schema := "test_" + hex.EncodeToString(b)
	if _, err := admin.ExecContext(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.ExecContext(context.Background(), `DROP SCHEMA `+schema+` CASCADE`) })
	d, err := openPostgres(ctx, dsn, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d, schema
}

func TestPostgresMigrateTwice(t *testing.T) {
	ctx := context.Background()
	d, schema := openPGSchema(t)
	if d.Driver() != DriverPostgres || d.Path() != "" {
		t.Fatalf("driver %q, path %q", d.Driver(), d.Path())
	}
	if _, err := d.CreateTenant(ctx, "acme", ""); err != nil {
		t.Fatal(err)
	}
	// A second process starts on the same schema: nothing is applied twice.
	e, err := openPostgres(ctx, os.Getenv("INVOCHECK_TEST_PG"), schema)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	ms, _ := PostgresMigrations()
	if v, err := e.SchemaVersion(ctx); err != nil || v != ms[len(ms)-1].Version {
		t.Errorf("version %d, %v", v, err)
	}
	var n int
	e.sql.QueryRow(`SELECT count(*) FROM schema_version`).Scan(&n)
	if n != len(ms) {
		t.Errorf("%d rows in schema_version for %d migrations", n, len(ms))
	}
	if _, err := e.TenantBySlug(ctx, "acme"); err != nil {
		t.Errorf("data lost: %v", err)
	}
	if err := e.Backup(ctx, t.TempDir()+"/x.db"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("backup on PostgreSQL: %v", err)
	}
}

// The PostgreSQL migrations mirror the SQLite ones version by version.
func TestPostgresMigrationsMatch(t *testing.T) {
	lite, err := Migrations()
	if err != nil {
		t.Fatal(err)
	}
	pg, err := PostgresMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(lite) != len(pg) {
		t.Fatalf("%d SQLite migrations, %d PostgreSQL migrations", len(lite), len(pg))
	}
	for i := range lite {
		if lite[i].Name != pg[i].Name {
			t.Errorf("migration %d: %s vs %s", i, lite[i].Name, pg[i].Name)
		}
	}
}

// Gateways starting together on an empty database apply every migration
// once (the advisory lock of Migrate).
func TestPostgresConcurrentMigrate(t *testing.T) {
	d, schema := openPGSchema(t)
	ctx := context.Background()
	if _, err := d.sql.ExecContext(ctx, `DROP SCHEMA `+schema+` CASCADE`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.sql.ExecContext(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 4)
	for range 4 {
		go func() {
			e, err := openPostgres(ctx, os.Getenv("INVOCHECK_TEST_PG"), schema)
			if err == nil {
				e.Close()
			}
			errs <- err
		}()
	}
	for range 4 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	ms, _ := PostgresMigrations()
	var n int
	d.sql.QueryRow(`SELECT count(*) FROM schema_version`).Scan(&n)
	if n != len(ms) {
		t.Errorf("%d rows in schema_version for %d migrations", n, len(ms))
	}
}

// On PostgreSQL the clock is the server's: a measured offset moves it,
// and it agrees with the server's time.
func TestPostgresClock(t *testing.T) {
	ctx := context.Background()
	d, _ := openPGSchema(t)
	var server int64
	if err := d.sql.QueryRowContext(ctx, `SELECT extract(epoch FROM clock_timestamp())::bigint`).Scan(&server); err != nil {
		t.Fatal(err)
	}
	if diff := d.Now().Unix() - server; diff < -1 || diff > 1 {
		t.Fatalf("the clock is %d s off the server's", diff)
	}
	off := d.ClockOffset()
	d.clock.off.Store(int64(time.Hour))
	if got := d.Now().Sub(time.Now()); got < 59*time.Minute {
		t.Fatalf("an offset of an hour moved the clock by %s", got)
	}
	if err := d.clock.measure(ctx); err != nil {
		t.Fatal(err)
	}
	if got := d.ClockOffset(); got-off > time.Second || off-got > time.Second {
		t.Fatalf("measured again: %s, first %s", got, off)
	}
}
