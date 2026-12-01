// Package storetest opens the main database for the tests of the packages
// that use it: SQLite at the given path, or, when INVOCHECK_TEST_PG holds
// a PostgreSQL DSN, a schema of its own on that server, so the same tests
// run on both drivers.
package storetest

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib" // the database/sql driver "pgx"

	"github.com/tim-riep/invocheck/server/store"
)

// Env is the variable that holds the DSN of the test PostgreSQL.
const Env = "INVOCHECK_TEST_PG"

// Postgres reports whether the tests run on PostgreSQL.
func Postgres() bool { return os.Getenv(Env) != "" }

var (
	mu      sync.Mutex
	schemas = map[string]bool{}
)

// Open opens the main database of a test. path is the SQLite file; on
// PostgreSQL it names the schema (opening the same path again, as a
// restart does, opens the same schema), which is dropped when the test
// that first opened it ends. The caller closes the database.
func Open(t testing.TB, path string) (*store.DB, error) {
	t.Helper()
	dsn, err := DSN(t, path)
	if err != nil {
		return nil, err
	}
	if dsn == "" {
		return store.Open(context.Background(), path)
	}
	return store.OpenPostgres(context.Background(), dsn)
}

// DSN returns the DSN of the test's PostgreSQL schema for path (see
// Open), created empty on the first call of the test; "" on SQLite.
// Other databases (the measurement database) open it with their own
// driver code.
func DSN(t testing.TB, path string) (string, error) {
	t.Helper()
	ctx := context.Background()
	dsn := os.Getenv(Env)
	if dsn == "" {
		return "", nil
	}
	sum := sha256.Sum256([]byte(t.Name() + "\x00" + path))
	schema := "t_" + hex.EncodeToString(sum[:10])
	mu.Lock()
	created := schemas[schema]
	schemas[schema] = true
	mu.Unlock()
	if !created {
		admin, err := sql.Open("pgx", dsn)
		if err != nil {
			return "", err
		}
		defer admin.Close()
		if _, err := admin.ExecContext(ctx, `DROP SCHEMA IF EXISTS `+schema+` CASCADE; CREATE SCHEMA `+schema); err != nil {
			return "", err
		}
		t.Cleanup(func() {
			if a, err := sql.Open("pgx", dsn); err == nil {
				a.ExecContext(context.Background(), `DROP SCHEMA IF EXISTS `+schema+` CASCADE`)
				a.Close()
			}
			mu.Lock()
			delete(schemas, schema)
			mu.Unlock()
		})
	}
	return withSearchPath(dsn, schema), nil
}

// withSearchPath adds search_path to dsn (a URL or key=value pairs).
func withSearchPath(dsn, schema string) string {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err == nil {
			q := u.Query()
			q.Set("search_path", schema)
			u.RawQuery = q.Encode()
			return u.String()
		}
	}
	return dsn + " search_path=" + schema
}
