// Package sqldialect holds what the SQLite and PostgreSQL databases of the
// server (the main database, the measurement database) share to run one
// SQL text on both drivers: the queries are written with SQLite's `?`
// placeholders and Rebind numbers them for PostgreSQL; flags are integer
// columns on both, so IntBools turns Go booleans into 0 and 1.
package sqldialect

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

// Rebind replaces the `?` placeholders of q by $1, $2, …, leaving
// string literals, quoted identifiers and comments alone.
func Rebind(q string) string {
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

// IntBools returns args with every bool replaced by 0 or 1.
func IntBools(args []any) []any {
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

// DB is a pool whose queries, written in the shared dialect, are
// rewritten for PostgreSQL when PG is set.
type DB struct {
	*sql.DB
	PG bool
}

func (d *DB) rebind(q string, args []any) (string, []any) {
	if !d.PG {
		return q, args
	}
	return Rebind(q), IntBools(args)
}

func (d *DB) ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error) {
	q, args = d.rebind(q, args)
	return d.DB.ExecContext(ctx, q, args...)
}

func (d *DB) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	q, args = d.rebind(q, args)
	return d.DB.QueryContext(ctx, q, args...)
}

func (d *DB) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	q, args = d.rebind(q, args)
	return d.DB.QueryRowContext(ctx, q, args...)
}

// Begin starts a transaction with the same rewriting.
func (d *DB) Begin(ctx context.Context) (*Tx, error) {
	t, err := d.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &Tx{Tx: t, d: d}, nil
}

// Tx is a transaction of DB.
type Tx struct {
	*sql.Tx
	d *DB
}

func (t *Tx) ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error) {
	q, args = t.d.rebind(q, args)
	return t.Tx.ExecContext(ctx, q, args...)
}

func (t *Tx) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	q, args = t.d.rebind(q, args)
	return t.Tx.QueryContext(ctx, q, args...)
}

func (t *Tx) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	q, args = t.d.rebind(q, args)
	return t.Tx.QueryRowContext(ctx, q, args...)
}

// PG reports whether the transaction is on PostgreSQL.
func (t *Tx) PG() bool { return t.d.PG }
