package store

import (
	"context"
	"database/sql"

	"github.com/tim-riep/invocheck/server/internal/sqldialect"
)

// Driver names of the main database.
const (
	DriverSQLite   = "sqlite"
	DriverPostgres = "postgres"
)

// conn is the pool of the main database. The repositories write their SQL
// once, in the dialect both drivers share (SQLite's `?` placeholders,
// ON CONFLICT, RETURNING, coalesce); conn rewrites it for PostgreSQL:
// the placeholders become $1, $2, … and Go booleans become 0 and 1, as
// the schema keeps flags as integers on both drivers.
type conn struct {
	*sql.DB
	pg bool
}

func (c *conn) ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error) {
	q, args = c.rebind(q, args)
	return c.DB.ExecContext(ctx, q, args...)
}

func (c *conn) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	q, args = c.rebind(q, args)
	return c.DB.QueryContext(ctx, q, args...)
}

func (c *conn) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	q, args = c.rebind(q, args)
	return c.DB.QueryRowContext(ctx, q, args...)
}

// QueryRow is QueryRowContext without a context, for tests.
func (c *conn) QueryRow(q string, args ...any) *sql.Row {
	return c.QueryRowContext(context.Background(), q, args...)
}

func (c *conn) begin(ctx context.Context) (*dbTx, error) {
	t, err := c.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &dbTx{Tx: t, c: c}, nil
}

// dbTx is a transaction of conn, with the same rewriting.
type dbTx struct {
	*sql.Tx
	c *conn
}

func (t *dbTx) ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error) {
	q, args = t.c.rebind(q, args)
	return t.Tx.ExecContext(ctx, q, args...)
}

func (t *dbTx) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	q, args = t.c.rebind(q, args)
	return t.Tx.QueryContext(ctx, q, args...)
}

func (t *dbTx) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	q, args = t.c.rebind(q, args)
	return t.Tx.QueryRowContext(ctx, q, args...)
}

func (c *conn) rebind(q string, args []any) (string, []any) {
	if !c.pg {
		return q, args
	}
	return sqldialect.Rebind(q), sqldialect.IntBools(args)
}

// The settings of a tenant are a JSON object in a TEXT column; these build
// the SQL that changes one key of it in place, json_set and json_remove on
// SQLite, jsonb on PostgreSQL. jsonText turns the result back into the
// column's text.

// jsonRemove is expr without key.
func (c *conn) jsonRemove(expr, key string) string {
	if c.pg {
		return `(CAST(` + expr + ` AS jsonb) - '` + key + `')`
	}
	return `json_remove(` + expr + `, '$.` + key + `')`
}

// jsonSetJSON is expr with key set to the JSON text of the next `?`.
func (c *conn) jsonSetJSON(expr, key string) string {
	if c.pg {
		return `jsonb_set(CAST(` + expr + ` AS jsonb), '{` + key + `}', CAST(? AS jsonb))`
	}
	return `json_set(` + expr + `, '$.` + key + `', json(?))`
}

// jsonSetText is expr with key set to the string of the next `?`.
func (c *conn) jsonSetText(expr, key string) string {
	if c.pg {
		return `jsonb_set(CAST(` + expr + ` AS jsonb), '{` + key + `}', to_jsonb(CAST(? AS text)))`
	}
	return `json_set(` + expr + `, '$.` + key + `', ?)`
}

// jsonText is the JSON expression expr as the text of settings_json.
func (c *conn) jsonText(expr string) string {
	if c.pg {
		return `CAST(` + expr + ` AS text)`
	}
	return expr
}
