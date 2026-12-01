package store

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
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
	return rebindPostgres(q), intBools(args)
}

// rebindPostgres replaces the `?` placeholders of q by $1, $2, …, leaving
// string literals, quoted identifiers and comments alone.
func rebindPostgres(q string) string {
	if !strings.Contains(q, "?") {
		return q
	}
	var b strings.Builder
	b.Grow(len(q) + 8)
	n := 0
	for i := 0; i < len(q); i++ {
		switch ch := q[i]; ch {
		case '\'', '"':
			j := i + 1
			for j < len(q) {
				if q[j] == ch {
					if j+1 < len(q) && q[j+1] == ch { // doubled quote
						j += 2
						continue
					}
					break
				}
				j++
			}
			if j >= len(q) {
				j = len(q) - 1
			}
			b.WriteString(q[i : j+1])
			i = j
		case '-':
			if i+1 < len(q) && q[i+1] == '-' {
				j := strings.IndexByte(q[i:], '\n')
				if j < 0 {
					j = len(q) - i - 1
				}
				b.WriteString(q[i : i+j+1])
				i += j
				continue
			}
			b.WriteByte(ch)
		case '?':
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}

// intBools returns args with every bool replaced by 0 or 1.
func intBools(args []any) []any {
	var out []any
	for i, a := range args {
		v, ok := a.(bool)
		if !ok {
			continue
		}
		if out == nil {
			out = append([]any(nil), args...)
		}
		if v {
			out[i] = int64(1)
		} else {
			out[i] = int64(0)
		}
	}
	if out == nil {
		return args
	}
	return out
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
