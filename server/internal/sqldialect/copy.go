package sqldialect

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

// copyBatch is the most rows of one INSERT of Copy.
const copyBatch = 200

// Copy copies every table of the SQLite database src into the PostgreSQL
// database dst (HA milestone H9, `db copy`). Both must have the same
// schema (the same tables with the same columns; dst may have columns of
// its own that SQLite has implicitly, such as rowid), and every table of
// dst must be empty. The tables named in skip (the schema version) are
// left out. The rows go in one transaction of dst, the tables in the
// order of their foreign keys; identity columns get the copied values
// and their sequences continue after the largest. It returns the rows
// copied per table, checked against a count of both sides.
func Copy(ctx context.Context, src, dst *sql.DB, skip ...string) (map[string]int64, error) {
	tables, err := pgTables(ctx, dst, skip)
	if err != nil {
		return nil, err
	}
	srcTables, err := sqliteTables(ctx, src, skip)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(tables, srcTables) {
		return nil, fmt.Errorf("copy: the tables differ: source %v, destination %v (are both at the same schema version?)", srcTables, tables)
	}
	order, err := fkOrder(ctx, dst, tables)
	if err != nil {
		return nil, err
	}
	for _, t := range order {
		var n int64
		if err := dst.QueryRowContext(ctx, `SELECT count(*) FROM `+quote(t)).Scan(&n); err != nil {
			return nil, fmt.Errorf("copy: %s: %w", t, err)
		}
		if n != 0 {
			return nil, fmt.Errorf("copy: the destination is not empty: %s has %d rows", t, n)
		}
	}
	tx, err := dst.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	counts := map[string]int64{}
	for _, t := range order {
		n, err := copyTable(ctx, src, tx, t)
		if err != nil {
			return nil, fmt.Errorf("copy: %s: %w", t, err)
		}
		counts[t] = n
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	for _, t := range order {
		var a, b int64
		if err := src.QueryRowContext(ctx, `SELECT count(*) FROM `+quote(t)).Scan(&a); err != nil {
			return counts, err
		}
		if err := dst.QueryRowContext(ctx, `SELECT count(*) FROM `+quote(t)).Scan(&b); err != nil {
			return counts, err
		}
		if a != b || a != counts[t] {
			return counts, fmt.Errorf("copy: %s: %d rows in the source, %d copied, %d in the destination", t, a, counts[t], b)
		}
	}
	return counts, nil
}

func quote(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

func pgTables(ctx context.Context, db *sql.DB, skip []string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT table_name FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'`)
	if err != nil {
		return nil, err
	}
	return names(rows, skip)
}

func sqliteTables(ctx context.Context, db *sql.DB, skip []string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\'`)
	if err != nil {
		return nil, err
	}
	return names(rows, skip)
}

func names(rows *sql.Rows, skip []string) ([]string, error) {
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		if !slices.Contains(skip, n) {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out, rows.Err()
}

// fkOrder sorts the tables so that each comes after the tables its
// foreign keys refer to.
func fkOrder(ctx context.Context, db *sql.DB, tables []string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT c.conrelid::regclass::text, c.confrelid::regclass::text
		FROM pg_constraint c JOIN pg_namespace n ON n.oid = c.connamespace
		WHERE c.contype = 'f' AND n.nspname = current_schema()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	deps := map[string][]string{}
	for rows.Next() {
		var from, to string
		if err := rows.Scan(&from, &to); err != nil {
			return nil, err
		}
		from, to = strings.Trim(from, `"`), strings.Trim(to, `"`)
		if from != to {
			deps[from] = append(deps[from], to)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var order []string
	state := map[string]int{} // 1 visiting, 2 done
	var visit func(t string) error
	visit = func(t string) error {
		switch state[t] {
		case 1:
			return fmt.Errorf("copy: the foreign keys of %s form a cycle", t)
		case 2:
			return nil
		}
		state[t] = 1
		for _, d := range deps[t] {
			if slices.Contains(tables, d) {
				if err := visit(d); err != nil {
					return err
				}
			}
		}
		state[t] = 2
		order = append(order, t)
		return nil
	}
	for _, t := range tables {
		if err := visit(t); err != nil {
			return nil, err
		}
	}
	return order, nil
}

type column struct {
	name, typ string
	identity  bool
}

func copyTable(ctx context.Context, src *sql.DB, tx *sql.Tx, table string) (int64, error) {
	crows, err := tx.QueryContext(ctx, `SELECT column_name, data_type, is_identity FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = $1 ORDER BY ordinal_position`, table)
	if err != nil {
		return 0, err
	}
	var cols []column
	for crows.Next() {
		var c column
		var ident string
		if err := crows.Scan(&c.name, &c.typ, &ident); err != nil {
			crows.Close()
			return 0, err
		}
		c.identity = ident == "YES"
		cols = append(cols, c)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return 0, err
	}
	names := make([]string, len(cols))
	for i, c := range cols {
		names[i] = quote(c.name)
	}
	rows, err := src.QueryContext(ctx, `SELECT `+strings.Join(names, ", ")+` FROM `+quote(table))
	if err != nil {
		return 0, fmt.Errorf("source: %w", err)
	}
	defer rows.Close()
	var n int64
	var batch []any
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		var b strings.Builder
		b.WriteString(`INSERT INTO ` + quote(table) + ` (` + strings.Join(names, ", ") + `) OVERRIDING SYSTEM VALUE VALUES `)
		for r := 0; r < len(batch)/len(cols); r++ {
			if r > 0 {
				b.WriteString(", ")
			}
			b.WriteByte('(')
			for i := range cols {
				if i > 0 {
					b.WriteString(", ")
				}
				fmt.Fprintf(&b, "$%d", r*len(cols)+i+1)
			}
			b.WriteByte(')')
		}
		_, err := tx.ExecContext(ctx, b.String(), batch...)
		batch = batch[:0]
		return err
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return n, err
		}
		for i, c := range cols {
			batch = append(batch, convert(vals[i], c.typ))
		}
		n++
		if n%copyBatch == 0 {
			if err := flush(); err != nil {
				return n, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return n, err
	}
	if err := flush(); err != nil {
		return n, err
	}
	for _, c := range cols {
		if !c.identity {
			continue
		}
		if _, err := tx.ExecContext(ctx, `SELECT setval(pg_get_serial_sequence($1, $2), coalesce(max(`+quote(c.name)+`), 0) + 1, false) FROM `+quote(table),
			quote(table), c.name); err != nil {
			return n, fmt.Errorf("sequence of %s: %w", c.name, err)
		}
	}
	return n, nil
}

// convert turns a value of SQLite into one of the PostgreSQL column's
// type: text and blobs may be stored as either in SQLite. Text that
// PostgreSQL refuses, which SQLite took (a NUL byte, bytes that are not
// UTF-8: a file name or a user agent stored by an older version), is
// made valid: the NULs go, other bytes become U+FFFD; the copy failed on
// it before.
func convert(v any, typ string) any {
	switch x := v.(type) {
	case string:
		if typ == "bytea" {
			return []byte(x)
		}
		return validText(x)
	case []byte:
		if typ != "bytea" {
			return validText(string(x))
		}
		return slices.Clone(x)
	}
	return v
}

func validText(s string) string {
	if utf8.ValidString(s) && !strings.ContainsRune(s, 0) {
		return s
	}
	return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "")
}
