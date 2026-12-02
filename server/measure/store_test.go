package measure

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/internal/storetest"
)

func openStore(t *testing.T) *Store {
	t.Helper()
	s, err := openAt(t, filepath.Join(t.TempDir(), "measure.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// openAt opens the measurement database at path, or on PostgreSQL (with
// INVOCHECK_TEST_PG) the test's schema named by path: opened again, the
// same database (HA milestone H7).
func openAt(t *testing.T, path string) (*Store, error) {
	t.Helper()
	dsn, err := storetest.DSN(t, path)
	if err != nil {
		return nil, err
	}
	if dsn != "" {
		return OpenPostgres(context.Background(), dsn)
	}
	return Open(context.Background(), path)
}

var day1 = time.Date(2026, 11, 2, 10, 15, 0, 0, time.UTC) // Monday, week 45
var day2 = time.Date(2026, 11, 3, 23, 59, 0, 0, time.UTC)

func ev(tenant int64, mode string, at time.Time, key string, verdict string) Event {
	e := Event{TenantID: tenant, Mode: mode, At: Minute(at), Verdict: verdict, Format: "ubl-invoice"}
	if key != "" {
		e.Countable, e.KeyHash = true, Key{"VAT", "DE123456788", key}.Hash(tenant)
	}
	return e
}

func total(t *testing.T, s *Store, q Query) Row {
	t.Helper()
	rows, err := s.Stats(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %+v, want one", rows)
	}
	return rows[0]
}

func TestSameKeyTwice(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	for _, e := range []Event{ev(1, ModeSync, day1, "A", "valid"), ev(1, ModeSync, day1, "A", "valid")} {
		if err := s.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	got := total(t, s, Query{})
	want := Row{Checks: 2, Countable: 2, Documents: 1}
	if got != want {
		t.Errorf("total = %+v, want %+v", got, want)
	}
	// The same key in another tenant is another document.
	if err := s.Record(ctx, ev(2, ModeSync, day1, "A", "valid")); err != nil {
		t.Fatal(err)
	}
	if got := total(t, s, Query{}); got.Documents != 2 || got.Checks != 3 {
		t.Errorf("total = %+v", got)
	}
}

func TestBatchTwiceChangesNothing(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	b := Batch{ID: "batch-0001", Source: "worker-1", Events: []Event{
		ev(1, ModePoll, day1, "A", "valid"), ev(1, ModePoll, day1, "", "invalid"),
	}}
	if err := s.Ingest(ctx, b); err != nil {
		t.Fatal(err)
	}
	before := total(t, s, Query{})
	tot1, _ := s.Totals(ctx)
	b.Events = append(b.Events, ev(1, ModePoll, day1, "B", "valid"))
	if err := s.Ingest(ctx, b); !errors.Is(err, ErrKnownBatch) {
		t.Fatalf("second ingest: %v, want ErrKnownBatch", err)
	}
	if after := total(t, s, Query{}); after != before {
		t.Errorf("after = %+v, before = %+v", after, before)
	}
	if tot2, _ := s.Totals(ctx); tot2 != tot1 || tot1 != (Totals{Batches: 1, Events: 2, Documents: 1}) {
		t.Errorf("totals %+v then %+v", tot1, tot2)
	}
	want := Row{Checks: 2, Countable: 1, Uncountable: 1, Documents: 1}
	if before != want {
		t.Errorf("total = %+v, want %+v", before, want)
	}
}

func TestIngestRejectsBadBatchAtomically(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	bad := ev(1, "upload", day1, "A", "valid")
	if err := s.Ingest(ctx, Batch{ID: "batch-0002", Events: []Event{ev(1, ModeSync, day1, "A", "valid"), bad}}); err == nil {
		t.Fatal("a batch with a bad mode was taken")
	}
	if tot, _ := s.Totals(ctx); tot != (Totals{}) {
		t.Errorf("totals = %+v, want nothing", tot)
	}
	// The id of the refused batch is still free.
	if err := s.Ingest(ctx, Batch{ID: "batch-0002", Events: []Event{ev(1, ModeSync, day1, "A", "valid")}}); err != nil {
		t.Fatal(err)
	}
}

func TestRollupsAndGroups(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	evs := []Event{
		ev(1, ModeSync, day1, "A", "valid"),
		ev(1, ModeSync, day1, "", "invalid"),
		ev(1, ModePoll, day1, "B", "invalid"),
		ev(1, ModeCallback, day2, "A", "valid"), // a document seen on day 1
		ev(2, ModeSync, day2, "A", "reject"),
		ev(2, ModePoll, day2, "C", "valid"),
	}
	if err := s.Ingest(ctx, Batch{ID: "batch-rollups", Events: evs}); err != nil {
		t.Fatal(err)
	}
	q := func(group string, mod func(*Query)) []Row {
		t.Helper()
		g, err := ParseGroup(group)
		if err != nil {
			t.Fatal(err)
		}
		qq := Query{Group: g}
		if mod != nil {
			mod(&qq)
		}
		rows, err := s.Stats(ctx, qq)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	check := func(name string, got, want []Row) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
		}
	}
	check("day", q("day", nil), []Row{
		{Period: "2026-11-02", Checks: 3, Countable: 2, Uncountable: 1, Documents: 2},
		{Period: "2026-11-03", Checks: 3, Countable: 3, Documents: 2},
	})
	check("mode", q("mode", nil), []Row{
		{Mode: "callback", Checks: 1, Countable: 1},
		{Mode: "poll", Checks: 2, Countable: 2, Documents: 2},
		{Mode: "sync", Checks: 3, Countable: 2, Uncountable: 1, Documents: 2},
	})
	check("tenant", q("tenant", nil), []Row{
		{TenantID: 1, Checks: 4, Countable: 3, Uncountable: 1, Documents: 2},
		{TenantID: 2, Checks: 2, Countable: 2, Documents: 2},
	})
	check("verdict", q("verdict", nil), []Row{
		{Verdict: "invalid", Checks: 2, Countable: 1, Uncountable: 1, Documents: 1},
		{Verdict: "reject", Checks: 1, Countable: 1, Documents: 1},
		{Verdict: "valid", Checks: 3, Countable: 3, Documents: 2},
	})
	check("week", q("week", nil), []Row{{Period: "2026-W45", Checks: 6, Countable: 5, Uncountable: 1, Documents: 4}})
	check("month,tenant", q("month,tenant", nil), []Row{
		{TenantID: 1, Period: "2026-11", Checks: 4, Countable: 3, Uncountable: 1, Documents: 2},
		{TenantID: 2, Period: "2026-11", Checks: 2, Countable: 2, Documents: 2},
	})
	check("tenant filter", q("mode", func(q *Query) { q.TenantID = 2 }), []Row{
		{Mode: "poll", Checks: 1, Countable: 1, Documents: 1},
		{Mode: "sync", Checks: 1, Countable: 1, Documents: 1},
	})
	check("from", q("", func(q *Query) { q.From = day2 }), []Row{{Checks: 3, Countable: 3, Documents: 2}})
	check("to", q("", func(q *Query) { q.To = day1 }), []Row{{Checks: 3, Countable: 2, Uncountable: 1, Documents: 2}})
	check("empty", q("", func(q *Query) { q.From = day2.AddDate(0, 0, 1) }), []Row{})
}

func TestParseGroup(t *testing.T) {
	for _, bad := range []string{"day,week", "year", "tenant,month,day"} {
		if _, err := ParseGroup(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	g, err := ParseGroup(" mode, tenant,mode,")
	if err != nil || !reflect.DeepEqual(g, []string{"mode", "tenant"}) {
		t.Errorf("group = %v, %v", g, err)
	}
}

func TestReopenKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "measure.db")
	ctx := context.Background()
	s, err := openAt(t, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Record(ctx, ev(1, ModeSync, day1, "A", "valid")); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = openAt(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Record(ctx, ev(1, ModeSync, day1, "A", "valid")); err != nil {
		t.Fatal(err)
	}
	if tot, _ := s.Totals(ctx); tot.Events != 2 || tot.Documents != 1 {
		t.Errorf("totals = %+v", tot)
	}
}

// Prune deletes the old events and batch ids but keeps the statistics
// and the documents: a key seen again after the prune still counts once,
// and a batch received after the horizon is still known.
func TestPruneKeepsStatistics(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	now := day1
	s.Now = func() time.Time { return now }
	if err := s.Ingest(ctx, Batch{ID: "batch-old-1", Events: []Event{ev(1, ModePoll, day1, "A", "valid"), ev(1, ModePoll, day1, "", "invalid")}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(ctx, ev(1, ModeSync, day1, "B", "valid")); err != nil {
		t.Fatal(err)
	}
	now = day2
	if err := s.Ingest(ctx, Batch{ID: "batch-new-1", Events: []Event{ev(1, ModePoll, day2, "C", "valid")}}); err != nil {
		t.Fatal(err)
	}
	before := total(t, s, Query{})
	evs, bs, err := s.Prune(ctx, day2.Add(-time.Hour))
	if err != nil || evs != 3 || bs != 1 {
		t.Fatalf("pruned %d events, %d batches (%v), want 3 and 1", evs, bs, err)
	}
	if after := total(t, s, Query{}); after != before {
		t.Errorf("statistics changed by the prune: %+v, before %+v", after, before)
	}
	tot, err := s.Totals(ctx)
	if err != nil || tot.Events != 1 || tot.Batches != 1 || tot.Documents != 3 {
		t.Errorf("totals after the prune %+v (%v)", tot, err)
	}
	if err := s.Ingest(ctx, Batch{ID: "batch-new-1", Events: []Event{ev(1, ModePoll, day2, "C", "valid")}}); !errors.Is(err, ErrKnownBatch) {
		t.Errorf("a resent batch after the prune: %v", err)
	}
	if err := s.Record(ctx, ev(1, ModeSync, day2, "A", "valid")); err != nil {
		t.Fatal(err)
	}
	if got := total(t, s, Query{}); got.Documents != before.Documents || got.Checks != before.Checks+1 {
		t.Errorf("a key seen before the prune counted again: %+v, before %+v", got, before)
	}
}

// Prune deletes in chunks of pruneChunk rows, each its own transaction,
// until nothing old is left.
func TestPruneInChunks(t *testing.T) {
	defer func(n int) { pruneChunk = n }(pruneChunk)
	pruneChunk = 2
	s := openStore(t)
	ctx := context.Background()
	now := day1
	s.Now = func() time.Time { return now }
	for i := range 5 {
		b := Batch{ID: fmt.Sprintf("batch-old-%d", i), Events: []Event{
			ev(1, ModePoll, day1, fmt.Sprintf("K%d", i), "valid"), ev(1, ModePoll, day1, "", "invalid"), ev(2, ModeSync, day1, "X", "valid")}}
		if err := s.Ingest(ctx, b); err != nil {
			t.Fatal(err)
		}
	}
	now = day2
	if err := s.Ingest(ctx, Batch{ID: "batch-new", Events: []Event{ev(1, ModePoll, day2, "N", "valid")}}); err != nil {
		t.Fatal(err)
	}
	evs, bs, err := s.Prune(ctx, day2.Add(-time.Hour))
	if err != nil || evs != 15 || bs != 5 {
		t.Fatalf("pruned %d events, %d batches (%v), want 15 and 5", evs, bs, err)
	}
	if tot, err := s.Totals(ctx); err != nil || tot.Events != 1 || tot.Batches != 1 {
		t.Errorf("totals after the prune %+v (%v)", tot, err)
	}
}

// An event time outside the years 2000 to 9999 (milliseconds sent as
// seconds, a clock gone wrong) is refused: its day would not be a date
// of four-digit years, and grouping by week or month of the statistics
// would fail for every query that includes it.
func TestEventTimeBounds(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	for _, at := range []int64{day1.UnixMilli(), 253402300800, 946684799} {
		e := ev(1, ModeSync, day1, "A", "valid")
		e.At = at
		if err := s.Record(ctx, e); err == nil {
			t.Errorf("at %d recorded", at)
		}
	}
	for _, at := range []int64{946684800, 253402300799} {
		e := ev(1, ModeSync, day1, "", "valid")
		e.At = at
		if err := s.Record(ctx, e); err != nil {
			t.Errorf("at %d: %v", at, err)
		}
	}
	for _, g := range []string{ByWeek, ByMonth, ByDay} {
		if _, err := s.Stats(ctx, Query{Group: []string{g}}); err != nil {
			t.Errorf("group %s: %v", g, err)
		}
	}
}

// A check reported twice with its id (two workers after a failover, two
// batches) counts once; the same id in another tenant is another check,
// and events without an id are never merged.
func TestSameCheckTwice(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	a := ev(1, ModePoll, day1, "", "invalid")
	a.Check = "aaaaaaaaaaaaaaaaaaaaaaaaaa"
	b := a
	b.Worker = "worker2"
	if err := s.Ingest(ctx, Batch{ID: "batch-0001", Events: []Event{a}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Ingest(ctx, Batch{ID: "batch-0002", Events: []Event{b, b}}); err != nil {
		t.Fatal(err)
	}
	if got, want := total(t, s, Query{}), (Row{Checks: 1, Uncountable: 1}); got != want {
		t.Errorf("total = %+v, want %+v", got, want)
	}
	other := a
	other.TenantID = 2
	plain := ev(1, ModePoll, day1, "", "invalid")
	for _, e := range []Event{other, plain, plain} {
		if err := s.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := total(t, s, Query{}), (Row{Checks: 4, Uncountable: 4}); got != want {
		t.Errorf("total = %+v, want %+v", got, want)
	}
	bad := a
	bad.Check = "no spaces"
	if err := bad.Validate(); err == nil {
		t.Error("a check id with a space validated")
	}
	// Text PostgreSQL cannot hold is refused (so the outbox drops the
	// batch) instead of failing the ingest with a 500 the outbox retries
	// for ever, holding back the later batches.
	for _, e := range []Event{{Worker: "w\x00"}, {Format: "\xff"}, {Verdict: "valid\x00"}} {
		x := a
		x.Check, x.Worker, x.Format = "", e.Worker, e.Format
		if e.Verdict != "" {
			x.Verdict = e.Verdict
		}
		if err := s.Ingest(ctx, Batch{ID: "batch-0003", Events: []Event{x}}); !errors.Is(err, ErrRejected) {
			t.Errorf("%+v: %v", e, err)
		}
	}
	if err := s.Ingest(ctx, Batch{ID: "batch-0003", Source: "gw\x00", Events: []Event{plain}}); !errors.Is(err, ErrRejected) {
		t.Errorf("a source with a NUL: %v", err)
	}
}

// A database of version 1 (without events.check_id) is migrated when it
// is opened, keeping its data.
func TestMigrateVersion1(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "measure.db")
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	v1 := strings.Replace(schema, "\n`", "", 1) + "\nPRAGMA user_version = 1;"
	if _, err := old.ExecContext(ctx, v1); err != nil {
		t.Fatal(err)
	}
	if _, err := old.ExecContext(ctx, `INSERT INTO daily (tenant_id, day, mode, verdict, checks, documents, uncountable)
		VALUES (1, '2026-11-02', 'sync', 'valid', 3, 0, 3)`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	for range 2 { // and opened again, already migrated
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		e := ev(1, ModeSync, day1, "", "valid")
		e.Check = "c1"
		if err := s.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
		if got := total(t, s, Query{}); got.Checks != 4 {
			t.Errorf("checks = %d, want 4", got.Checks)
		}
		var v int
		s.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v)
		if v != version {
			t.Errorf("user_version = %d", v)
		}
		s.Close()
	}
}

// A check that happened before the one that counted its document, but
// arrives later (two workers, one outbox held back), takes the document
// over: it is counted once, on the day and in the mode and verdict of
// the first check. A later check of the key, or one at the same time,
// changes nothing.
func TestFirstCheckArrivesLate(t *testing.T) {
	s := openStore(t)
	ctx := context.Background()
	for _, e := range []Event{
		ev(1, ModeSync, day2, "A", "valid"),   // counted first
		ev(1, ModePoll, day1, "A", "invalid"), // happened first
		ev(1, ModeCallback, day1, "A", "valid"),
		ev(1, ModeSync, day2.Add(time.Hour), "A", "valid"),
	} {
		if err := s.Ingest(ctx, Batch{ID: fmt.Sprintf("batch-%s-%d", e.Mode, e.At), Events: []Event{e}}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.Stats(ctx, Query{Group: []string{ByDay, ByMode, ByVerdict}})
	if err != nil {
		t.Fatal(err)
	}
	want := []Row{
		{Period: "2026-11-02", Mode: ModeCallback, Verdict: "valid", Checks: 1, Countable: 1},
		{Period: "2026-11-02", Mode: ModePoll, Verdict: "invalid", Checks: 1, Countable: 1, Documents: 1},
		{Period: "2026-11-03", Mode: ModeSync, Verdict: "valid", Checks: 1, Countable: 1},
		{Period: "2026-11-04", Mode: ModeSync, Verdict: "valid", Checks: 1, Countable: 1},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("rows = %+v\nwant %+v", rows, want)
	}
	if got := total(t, s, Query{}); got.Documents != 1 || got.Checks != 4 {
		t.Errorf("total = %+v", got)
	}
}

// A database of version 2 gets the group of each document's first check
// from its events; a document whose events are gone keeps its count where
// it is, also when an earlier check of it arrives.
func TestMigrateVersion2(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "measure.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range []Event{ev(1, ModeSync, day2, "A", "valid"), ev(1, ModeSync, day2, "B", "invalid"), ev(1, ModePoll, day2, "A", "valid")} {
		if err := s.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	// Back to version 2: no groups; and the events of B pruned.
	for _, q := range []string{`UPDATE documents SET mode = NULL, verdict = NULL`, `PRAGMA user_version = 2`,
		`DELETE FROM events WHERE key_hash = '` + ev(1, ModeSync, day2, "B", "").KeyHash + `'`} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	if s, err = Open(ctx, path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var mode, verdict sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT mode, verdict FROM documents WHERE key_hash = ?`, ev(1, ModeSync, day2, "A", "").KeyHash).Scan(&mode, &verdict); err != nil {
		t.Fatal(err)
	}
	if mode.String != ModeSync || verdict.String != "valid" {
		t.Errorf("A: mode %v, verdict %v", mode, verdict)
	}
	for _, e := range []Event{ev(1, ModePoll, day1, "A", "valid"), ev(1, ModePoll, day1, "B", "valid")} {
		if err := s.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := s.Stats(ctx, Query{Group: []string{ByDay}})
	if err != nil {
		t.Fatal(err)
	}
	// A moved to day 1; B stays on day 2, its first check unknown.
	if len(rows) != 2 || rows[0].Documents != 1 || rows[1].Documents != 1 {
		t.Errorf("rows = %+v", rows)
	}
}

// Two measurement servers on one database (HA milestone H7; on SQLite two
// stores on one file): each batch is sent to both at once, as a reporter
// retrying through a balancer may; every batch and every document counts
// once.
func TestTwoServersOneDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "measure.db")
	a, err := openAt(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := openAt(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	const n = 40
	var wg sync.WaitGroup
	errs := make(chan error, 2*n)
	for i := range n {
		// Each batch: a document of its own and one of four shared
		// keys, at a time that goes back, so later batches take shared
		// documents over (firstOfDocument under concurrency).
		batch := Batch{ID: fmt.Sprintf("batch-%04d", i), Source: "test", Events: []Event{
			ev(1, ModeSync, day2, fmt.Sprintf("own-%d", i), "valid"),
			ev(1, ModePoll, day2.Add(-time.Duration(i)*time.Hour), fmt.Sprintf("shared-%d", i%4), "invalid"),
		}}
		for _, s := range []*Store{a, b} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := s.Ingest(ctx, batch); err != nil && !errors.Is(err, ErrKnownBatch) {
					errs <- err
				}
			}()
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	tot, err := b.Totals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if tot.Batches != n || tot.Events != 2*n || tot.Documents != n+4 {
		t.Errorf("totals = %+v, want %d batches, %d events, %d documents", tot, n, 2*n, n+4)
	}
	if got := total(t, a, Query{}); got.Checks != 2*n || got.Documents != n+4 {
		t.Errorf("stats = %+v", got)
	}
}

// Batches taken at once whose events change the same rows in another
// order (as the batches of two reporters do) do not deadlock on
// PostgreSQL: each transaction locks the documents and the daily rows in
// one order. Taken in the order of each batch, most of them failed with
// "deadlock detected" and were sent again.
func TestConcurrentBatchesInAnyOrder(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "measure.db")
	a, err := openAt(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := openAt(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	const n = 60
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := range n {
		evs := []Event{
			ev(1, ModeSync, day2, fmt.Sprintf("x-%d", i), "valid"),
			ev(1, ModePoll, day2, fmt.Sprintf("y-%d", i), "invalid"),
			ev(2, ModeSync, day2, fmt.Sprintf("z-%d", i), "valid"),
			// A document of every batch, its first check going back.
			ev(3, ModeSync, day2.Add(-time.Duration(i)*time.Minute), "shared", "valid"),
		}
		if i%2 == 1 {
			slices.Reverse(evs)
		}
		batch := Batch{ID: fmt.Sprintf("batch-%04d", i), Source: "test", Events: evs}
		s := []*Store{a, b}[i%2]
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.Ingest(ctx, batch); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if got := total(t, a, Query{}); got.Checks != 4*n || got.Documents != 3*n+1 {
		t.Errorf("stats = %+v, want %d checks, %d documents", got, 4*n, 3*n+1)
	}
	if got := total(t, a, Query{TenantID: 3}); got.Checks != n || got.Documents != 1 {
		t.Errorf("the shared document: %+v", got)
	}
}

// Checks of one document in the same minute of one batch: the first of
// them in the batch is the document's first check, whatever the order
// the batch's locks are taken in.
func TestSameMinuteKeepsBatchOrder(t *testing.T) {
	ctx := context.Background()
	s := openStore(t)
	b := Batch{ID: "batch-same-minute", Source: "test", Events: []Event{
		ev(1, ModeSync, day2, "doc", "valid"),
		ev(1, ModePoll, day2, "doc", "invalid"),
	}}
	b.Events[0].Check, b.Events[1].Check = "zzzzzzzz", "aaaaaaaa"
	if err := s.Ingest(ctx, b); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Stats(ctx, Query{Group: []string{ByMode}})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, r := range rows {
		got[r.Mode] = r.Documents
	}
	if got[ModeSync] != 1 || got[ModePoll] != 0 {
		t.Errorf("documents by mode %v, want the sync check's", got)
	}
}

// db copy of measure.db (HA milestone H9): the events, documents and
// statistics on PostgreSQL are those of SQLite, and a batch known before
// stays known.
func TestCopyToPostgres(t *testing.T) {
	if !storetest.Postgres() {
		t.Skip("needs " + storetest.Env)
	}
	ctx := context.Background()
	src, err := Open(ctx, filepath.Join(t.TempDir(), "measure.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := openAt(t, "copy")
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	b := Batch{ID: "batch-copy-1", Source: "test", Events: []Event{ev(1, ModeSync, day1, "A", "valid"), ev(2, ModePoll, day2, "", "invalid")}}
	if err := src.Ingest(ctx, b); err != nil {
		t.Fatal(err)
	}
	if err := src.Record(ctx, ev(1, ModeSync, day2, "A", "valid")); err != nil {
		t.Fatal(err)
	}
	counts, err := src.CopyTo(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	if counts["events"] != 3 || counts["batches"] != 1 || counts["documents"] != 1 {
		t.Errorf("counts %v", counts)
	}
	q := Query{Group: []string{ByDay, ByTenant}}
	want, _ := src.Stats(ctx, q)
	got, err := dst.Stats(ctx, q)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("stats on PostgreSQL %+v, %v; want %+v", got, err, want)
	}
	if err := dst.Ingest(ctx, b); !errors.Is(err, ErrKnownBatch) {
		t.Errorf("the copied batch again: %v", err)
	}
	if err := dst.Record(ctx, ev(1, ModeSync, day2, "B", "valid")); err != nil {
		t.Errorf("a new event after the copy: %v", err)
	}
}

// A measurement server starting next to one in the middle of an ingest
// on the same PostgreSQL (H7) opens the schema without waiting for the
// ingest: the schema's statements, if not exists, still locked its
// tables one after another, and with an ingest taking them in its own
// order the start deadlocked (review AV4).
func TestOpenPostgresBesideIngest(t *testing.T) {
	if !storetest.Postgres() {
		t.Skip("needs " + storetest.Env)
	}
	path := filepath.Join(t.TempDir(), "measure.db")
	s, err := openAt(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// An ingest's first write, not committed: a lock on batches.
	if _, err := tx.ExecContext(ctx, `INSERT INTO batches (id, source, received_at, events) VALUES (?, ?, ?, ?)`, "batch-open-beside", "test", 1, 0); err != nil {
		t.Fatal(err)
	}
	octx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	dsn, err := storetest.DSN(t, path)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := OpenPostgres(octx, dsn)
	if err != nil {
		t.Fatalf("opened beside an ingest: %v", err)
	}
	s2.Close()
}
