package measure

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite" // the database/sql driver "sqlite"

	"github.com/tim-riep/invocheck/server/internal/sqldialect"
	"github.com/tim-riep/invocheck/server/internal/sqliteuri"
)

// schema is the measurement database. Each statement is idempotent;
// user_version records the version for later migrations.
const schema = `
CREATE TABLE IF NOT EXISTS batches (
	id          TEXT PRIMARY KEY,
	source      TEXT NOT NULL,
	received_at INTEGER NOT NULL,
	events      INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS events (
	id        INTEGER PRIMARY KEY,
	batch_id  TEXT REFERENCES batches(id),
	tenant_id INTEGER NOT NULL,
	mode      TEXT NOT NULL,
	at        INTEGER NOT NULL,
	key_hash  TEXT,
	countable INTEGER NOT NULL,
	verdict   TEXT NOT NULL,
	format    TEXT NOT NULL,
	worker    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS events_tenant_at ON events (tenant_id, at);
CREATE INDEX IF NOT EXISTS events_at ON events (at);
CREATE INDEX IF NOT EXISTS events_batch ON events (batch_id);
CREATE INDEX IF NOT EXISTS batches_received ON batches (received_at);
CREATE TABLE IF NOT EXISTS documents (
	tenant_id INTEGER NOT NULL,
	key_hash  TEXT NOT NULL,
	first_at  INTEGER NOT NULL,
	PRIMARY KEY (tenant_id, key_hash)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS daily (
	tenant_id   INTEGER NOT NULL,
	day         TEXT NOT NULL,
	mode        TEXT NOT NULL,
	verdict     TEXT NOT NULL,
	checks      INTEGER NOT NULL DEFAULT 0,
	documents   INTEGER NOT NULL DEFAULT 0,
	uncountable INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (tenant_id, day, mode, verdict)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS daily_day ON daily (day);
`

// version is the version of the schema that migrate brings a database
// to.
const version = 3

// migrate brings a database of an earlier version up to date: version 2
// adds the check id of an event (events.check_id), unique per tenant, so
// a check reported twice counts once; version 3 adds the mode and verdict
// of a document's first check (documents.mode, documents.verdict), so a
// check of the key that arrives later but happened earlier can move the
// document to its own group. Each step runs in its own transaction.
func migrate(ctx context.Context, db *sql.DB) error {
	var v int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	if v >= version {
		return nil
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// column adds a column unless the table has it already.
	column := func(tx *sql.Tx, table, name string) error {
		var has int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`, table, name).Scan(&has); err != nil || has > 0 {
			return err
		}
		_, err := tx.ExecContext(ctx, `ALTER TABLE `+table+` ADD COLUMN `+name+` TEXT`)
		return err
	}
	// The group of a document's first check is that of the first event
	// of its key at first_at: the one that inserted it. If its events
	// are pruned already it stays NULL, and the document stays where it
	// was counted.
	first := `(SELECT e.%s FROM events e WHERE e.tenant_id = documents.tenant_id AND e.at = documents.first_at
		AND e.key_hash = documents.key_hash AND e.countable ORDER BY e.id LIMIT 1)`
	steps := []struct {
		columns [][2]string
		queries []string
	}{
		2: {[][2]string{{"events", "check_id"}},
			[]string{`CREATE UNIQUE INDEX IF NOT EXISTS events_check ON events (tenant_id, check_id) WHERE check_id IS NOT NULL`}},
		3: {[][2]string{{"documents", "mode"}, {"documents", "verdict"}},
			[]string{`UPDATE documents SET mode = ` + fmt.Sprintf(first, "mode") + `, verdict = ` + fmt.Sprintf(first, "verdict") +
				` WHERE mode IS NULL`}},
	}
	for to := max(v+1, 2); to <= version; to++ {
		err := func() error {
			tx, err := conn.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			defer tx.Rollback()
			for _, c := range steps[to].columns {
				if err := column(tx, c[0], c[1]); err != nil {
					return err
				}
			}
			for _, q := range append(steps[to].queries, fmt.Sprintf(`PRAGMA user_version = %d`, to)) {
				if _, err := tx.ExecContext(ctx, q); err != nil {
					return err
				}
			}
			return tx.Commit()
		}()
		if err != nil {
			return fmt.Errorf("version %d: %w", to, err)
		}
	}
	return nil
}

// pgSchema is the measurement database on PostgreSQL (HA milestone H7):
// the schema of SQLite at its version 3, with BIGINT for the integers and
// an identity key for events. measure_version records the version for
// later migrations.
const pgSchema = `
CREATE TABLE IF NOT EXISTS measure_version (version BIGINT NOT NULL);
CREATE TABLE IF NOT EXISTS batches (
	id          TEXT PRIMARY KEY,
	source      TEXT NOT NULL,
	received_at BIGINT NOT NULL,
	events      BIGINT NOT NULL
);
CREATE TABLE IF NOT EXISTS events (
	id        BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
	batch_id  TEXT REFERENCES batches(id),
	tenant_id BIGINT NOT NULL,
	mode      TEXT NOT NULL,
	at        BIGINT NOT NULL,
	key_hash  TEXT,
	countable BIGINT NOT NULL,
	verdict   TEXT NOT NULL,
	format    TEXT NOT NULL,
	worker    TEXT NOT NULL DEFAULT '',
	check_id  TEXT
);
CREATE INDEX IF NOT EXISTS events_tenant_at ON events (tenant_id, at);
CREATE INDEX IF NOT EXISTS events_at ON events (at);
CREATE INDEX IF NOT EXISTS events_batch ON events (batch_id);
CREATE UNIQUE INDEX IF NOT EXISTS events_check ON events (tenant_id, check_id) WHERE check_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS batches_received ON batches (received_at);
CREATE TABLE IF NOT EXISTS documents (
	tenant_id BIGINT NOT NULL,
	key_hash  TEXT NOT NULL,
	first_at  BIGINT NOT NULL,
	mode      TEXT,
	verdict   TEXT,
	PRIMARY KEY (tenant_id, key_hash)
);
CREATE TABLE IF NOT EXISTS daily (
	tenant_id   BIGINT NOT NULL,
	day         TEXT NOT NULL,
	mode        TEXT NOT NULL,
	verdict     TEXT NOT NULL,
	checks      BIGINT NOT NULL DEFAULT 0,
	documents   BIGINT NOT NULL DEFAULT 0,
	uncountable BIGINT NOT NULL DEFAULT 0,
	PRIMARY KEY (tenant_id, day, mode, verdict)
);
CREATE INDEX IF NOT EXISTS daily_day ON daily (day);
`

// schemaLock is the key of the advisory lock taken while the schema is
// created on PostgreSQL, so measurement servers starting together do
// not race ("invmeas" in ASCII).
const schemaLock int64 = 0x696e766d656173

// Store is the measurement database: measure.db, or a PostgreSQL
// database shared by several measurement servers.
type Store struct {
	db *sqldialect.DB
	// Now is the clock of received_at; tests replace it.
	Now func() time.Time
}

// Open opens (and creates) the measurement database at path.
func Open(ctx context.Context, path string) (*Store, error) {
	q := url.Values{}
	for _, p := range []string{"busy_timeout(10000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(NORMAL)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	db, err := sql.Open("sqlite", sqliteuri.DSN(path, q))
	if err != nil {
		return nil, fmt.Errorf("measure: %w", err)
	}
	db.SetMaxOpenConns(4)
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("measure: schema: %w", err)
	}
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, fmt.Errorf("measure: migration: %w", err)
	}
	return &Store{db: &sqldialect.DB{DB: db}, Now: time.Now}, nil
}

// OpenPostgres opens the measurement database on PostgreSQL (dsn as pgx
// takes it) and creates its schema if it is missing. The queries are
// those of SQLite (package sqldialect rewrites them); ingest stays
// idempotent by batch id and check id, so several measurement servers
// may share the database behind a balancer.
func OpenPostgres(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("measure: postgres dsn: %w", err)
	}
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(8)
	db.SetConnMaxIdleTime(5 * time.Minute)
	err = func() error {
		pctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := db.PingContext(pctx); err != nil {
			return err
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, schemaLock); err != nil {
			return err
		}
		// A schema made already is left alone: its statements, if
		// not exists, still lock the tables (CREATE INDEX takes a
		// share lock), one after another, while another measurement
		// server's ingest takes them in its own order, which
		// deadlocked a server starting next to one taking batches.
		var made bool
		if err := tx.QueryRowContext(ctx, `SELECT to_regclass('measure_version') IS NOT NULL`).Scan(&made); err != nil {
			return err
		}
		if made {
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM measure_version WHERE version >= $1)`, version).Scan(&made); err != nil {
				return err
			}
		}
		if made {
			return tx.Commit()
		}
		if _, err := tx.ExecContext(ctx, pgSchema); err != nil {
			return fmt.Errorf("schema: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO measure_version (version) SELECT $1::BIGINT
			WHERE NOT EXISTS (SELECT 1 FROM measure_version)`, version); err != nil {
			return err
		}
		return tx.Commit()
	}()
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("measure: postgres: %w", err)
	}
	return &Store{db: &sqldialect.DB{DB: db, PG: true}, Now: time.Now}, nil
}

// Postgres reports whether the store is on PostgreSQL.
func (s *Store) Postgres() bool { return s.db.PG }

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Ping checks the database answers.
func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

// ErrKnownBatch is returned by Ingest for a batch id seen before.
var ErrKnownBatch = errors.New("measure: batch already received")

// Ingest stores a batch: the batch id, its events, the new documents and
// the daily rollups, in one transaction. A batch id seen before changes
// nothing and returns ErrKnownBatch, so a retry counts nothing twice. A
// batch that does not validate returns an error wrapping ErrRejected.
func (s *Store) Ingest(ctx context.Context, b Batch) error {
	if err := b.Validate(); err != nil {
		return fmt.Errorf("%w: %w", ErrRejected, err)
	}
	return s.tx(ctx, func(tx *sqldialect.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO batches (id, source, received_at, events) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			b.ID, b.Source, s.Now().Unix(), len(b.Events))
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrKnownBatch
		}
		return addEvents(ctx, tx, b.ID, b.Events)
	})
}

// Record stores one event without a batch: the in-process recorder of
// the all-in-one role.
func (s *Store) Record(ctx context.Context, e Event) error {
	if err := e.Validate(); err != nil {
		return fmt.Errorf("measure: event: %w", err)
	}
	return s.tx(ctx, func(tx *sqldialect.Tx) error { return addEvents(ctx, tx, "", []Event{e}) })
}

// group is a row of daily.
type group struct {
	tenant             int64
	day, mode, verdict string
}

// counts are the changes of a daily row by one batch.
type counts struct{ checks, documents, uncountable int }

// addEvents stores the events, their documents and the changes of the
// daily rollups. Two transactions of the measurement database (two
// measurement servers on one PostgreSQL, or one server taking batches of
// several reporters at once) lock the same rows; taken in the order of
// each batch they deadlocked, so most concurrent batches failed and were
// sent again. The locks are taken in one order instead: the events and
// their documents sorted by tenant, key and time, then the daily rows,
// each changed once with the batch's sum, sorted by their key. Events of
// one key at the same time (a minute) keep the order of the batch: the
// first of them is the document's first check, as before.
func addEvents(ctx context.Context, tx *sqldialect.Tx, batch string, evs []Event) error {
	var bid any
	if batch != "" {
		bid = batch
	}
	evs = slices.Clone(evs)
	slices.SortStableFunc(evs, func(a, b Event) int {
		return cmp.Or(cmp.Compare(a.TenantID, b.TenantID), cmp.Compare(a.KeyHash, b.KeyHash), cmp.Compare(a.At, b.At))
	})
	daily := map[group]*counts{}
	add := func(g group) *counts {
		c := daily[g]
		if c == nil {
			c = &counts{}
			daily[g] = c
		}
		return c
	}
	for _, e := range evs {
		var key, check any
		if e.Countable {
			key = e.KeyHash
		}
		if e.Check != "" {
			check = e.Check
		}
		// A check id known already (of the tenant) is the same check
		// reported again: it changes nothing.
		res, err := tx.ExecContext(ctx, `INSERT INTO events (batch_id, tenant_id, mode, at, key_hash, countable, verdict, format, worker, check_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, bid, e.TenantID, e.Mode, e.At, key, e.Countable, e.Verdict, e.Format, e.Worker, check)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		c := add(group{e.TenantID, time.Unix(e.At, 0).UTC().Format(time.DateOnly), e.Mode, e.Verdict})
		c.checks++
		if !e.Countable {
			c.uncountable++
			continue
		}
		first, from, err := firstOfDocument(ctx, tx, e)
		if err != nil {
			return err
		}
		if first {
			c.documents++
		}
		if from != nil {
			add(*from).documents--
		}
	}
	groups := slices.Collect(maps.Keys(daily))
	slices.SortFunc(groups, func(a, b group) int {
		return cmp.Or(cmp.Compare(a.tenant, b.tenant), cmp.Compare(a.day, b.day), cmp.Compare(a.mode, b.mode), cmp.Compare(a.verdict, b.verdict))
	})
	for _, g := range groups {
		c := daily[g]
		var err error
		if c.checks == 0 {
			// Only documents taken back: a group without checks of
			// this batch is not made, and never counts below zero.
			_, err = tx.ExecContext(ctx, `UPDATE daily SET documents = CASE WHEN documents + ? < 0 THEN 0 ELSE documents + ? END
				WHERE tenant_id = ? AND day = ? AND mode = ? AND verdict = ?`,
				c.documents, c.documents, g.tenant, g.day, g.mode, g.verdict)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO daily (tenant_id, day, mode, verdict, checks, documents, uncountable)
				VALUES (?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT (tenant_id, day, mode, verdict) DO UPDATE SET checks = daily.checks + excluded.checks,
					documents = CASE WHEN daily.documents + ? < 0 THEN 0 ELSE daily.documents + ? END,
					uncountable = daily.uncountable + excluded.uncountable`,
				g.tenant, g.day, g.mode, g.verdict, c.checks, max(c.documents, 0), c.uncountable, c.documents, c.documents)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// firstOfDocument records the countable check e in documents and reports
// whether it is the first check of its key: a key not seen before, or a
// check before the one counted so far (batches of two reporters need not
// arrive in the order of their checks). In that case the document is to
// be taken back from the daily group of the later check, which from
// names, so it is counted once, on the day and in the mode and verdict
// of its first check. A document whose group is not known (counted
// before version 3, its events pruned) stays where it is.
func firstOfDocument(ctx context.Context, tx *sqldialect.Tx, e Event) (first bool, from *group, err error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO documents (tenant_id, key_hash, first_at, mode, verdict) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT DO NOTHING`, e.TenantID, e.KeyHash, e.At, e.Mode, e.Verdict)
	if err != nil {
		return false, nil, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return true, nil, nil
	}
	var (
		firstAt       int64
		mode, verdict sql.NullString
	)
	// On PostgreSQL the row is locked: two measurement servers may count
	// checks of one key at once (SQLite's transactions are immediate).
	lock := ""
	if tx.PG() {
		lock = " FOR UPDATE"
	}
	if err := tx.QueryRowContext(ctx, `SELECT first_at, mode, verdict FROM documents WHERE tenant_id = ? AND key_hash = ?`+lock,
		e.TenantID, e.KeyHash).Scan(&firstAt, &mode, &verdict); err != nil {
		return false, nil, err
	}
	if e.At >= firstAt {
		return false, nil, nil
	}
	if mode.Valid && verdict.Valid {
		from = &group{e.TenantID, time.Unix(firstAt, 0).UTC().Format(time.DateOnly), mode.String, verdict.String}
	} else {
		return false, nil, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE documents SET first_at = ?, mode = ?, verdict = ? WHERE tenant_id = ? AND key_hash = ?`,
		e.At, e.Mode, e.Verdict, e.TenantID, e.KeyHash); err != nil {
		return false, nil, err
	}
	return true, from, nil
}

func (s *Store) tx(ctx context.Context, fn func(*sqldialect.Tx) error) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("measure: %w", err)
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		if errors.Is(err, ErrKnownBatch) {
			return err
		}
		return fmt.Errorf("measure: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("measure: %w", err)
	}
	return nil
}

// Prune deletes the events of the checks before before, and the batch
// ids received before it with their events. The statistics (daily) and
// the distinct documents stay: a key seen again later still counts once.
// A batch id is only needed while a reporter may resend it, so before
// must be older than the reporters' measurement.max_age.
func (s *Store) Prune(ctx context.Context, before time.Time) (events, batches int64, err error) {
	at := before.Unix()
	// In chunks, each its own transaction: the first prune after an
	// upgrade may delete millions of rows, and one transaction would hold
	// the write lock (and the ingest of batches) for all of them.
	chunk := func(q string, args ...any) (int64, error) {
		var total int64
		for {
			var n int64
			err := s.tx(ctx, func(tx *sqldialect.Tx) error {
				res, err := tx.ExecContext(ctx, q, append(args, pruneChunk)...)
				if err != nil {
					return err
				}
				n, _ = res.RowsAffected()
				return nil
			})
			total += n
			if err != nil || n < int64(pruneChunk) {
				return total, err
			}
		}
	}
	events, err = chunk(`DELETE FROM events WHERE id IN (SELECT id FROM events
		WHERE at < ? OR batch_id IN (SELECT id FROM batches WHERE received_at < ?) LIMIT ?)`, at, at)
	if err != nil {
		return events, 0, err
	}
	batches, err = chunk(`DELETE FROM batches WHERE id IN (SELECT id FROM batches b WHERE received_at < ?
		AND NOT EXISTS (SELECT 1 FROM events e WHERE e.batch_id = b.id) LIMIT ?)`, at)
	return events, batches, err
}

// pruneChunk is the most rows Prune deletes in one transaction.
var pruneChunk = 5000

// KeepEvents runs Prune with the time keep ago now and then every
// interval until ctx is done; errors go to log.
func (s *Store) KeepEvents(ctx context.Context, keep, interval time.Duration, log *slog.Logger) {
	if keep <= 0 {
		return
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			ev, b, err := s.Prune(ctx, s.Now().Add(-keep))
			switch {
			case err != nil && ctx.Err() == nil:
				log.Error("measurement: pruning old events", "error", err.Error())
			case ev > 0 || b > 0:
				log.Info("measurement: old events pruned", "events", ev, "batches", b)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// Totals are the counters of the database as a whole, for the overview.
type Totals struct {
	Batches   int64 `json:"batches"`
	Events    int64 `json:"events"`
	Documents int64 `json:"documents"`
}

// Totals counts batches, events and documents.
func (s *Store) Totals(ctx context.Context) (Totals, error) {
	var t Totals
	err := s.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM batches), (SELECT count(*) FROM events), (SELECT count(*) FROM documents)`).
		Scan(&t.Batches, &t.Events, &t.Documents)
	if err != nil {
		return t, fmt.Errorf("measure: %w", err)
	}
	return t, nil
}

// CopyTo copies the rows of this SQLite measurement database into dst,
// an empty one on PostgreSQL (HA milestone H9, `db copy`), and returns
// the rows per table; see sqldialect.Copy.
func (s *Store) CopyTo(ctx context.Context, dst *Store) (map[string]int64, error) {
	if s.db.PG || !dst.db.PG {
		return nil, errors.New("measure: copy goes from SQLite to PostgreSQL")
	}
	return sqldialect.Copy(ctx, s.db.DB, dst.db.DB, "measure_version")
}
