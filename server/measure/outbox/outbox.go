// Package outbox is the durable queue of measurement events of a process
// that checks invoices (a worker, or the local worker of all-in-one and
// gateway).
//
// Record appends an event to outbox.db in its own transaction, so the
// event is on disk before the check's response is sent (decision D11).
// A background loop closes batches (by size or by age), gives each a
// UUID v4 as its id and sends them in order to a Sink: the measurement
// server's client, or the measurement store of this process. A batch is
// deleted when the sink took it or knew it already; otherwise it is
// retried with exponential backoff and jitter until it is older than
// MaxAge, when it is dropped with a warning. A batch the sink rejects for
// its content (measure.ErrRejected: 400, 413, 422) is dropped at once
// with an error, so it does not hold the later batches back. The outbox holds at most
// MaxEvents events; beyond, the oldest batches are dropped first. That is
// the best effort of requirement 10: nothing about delivery blocks a
// check, and what cannot be delivered within MaxAge is given up.
package outbox

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	mrand "math/rand/v2"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/tim-riep/invocheck/server/internal/sqliteuri"
	"github.com/tim-riep/invocheck/server/measure"

	_ "modernc.org/sqlite" // the database/sql driver "sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS outbox_batches (
	id         TEXT PRIMARY KEY,
	created_at INTEGER NOT NULL,
	attempts   INTEGER NOT NULL DEFAULT 0,
	next_at    INTEGER NOT NULL,
	last_error TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS outbox_events (
	id           INTEGER PRIMARY KEY,
	batch_id     TEXT REFERENCES outbox_batches(id) ON DELETE CASCADE,
	created_at   INTEGER NOT NULL,
	payload_json TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS outbox_events_batch ON outbox_events (batch_id, id);
PRAGMA user_version = 1;
`

// Sink takes a batch: nil or measure.ErrKnownBatch mean delivered.
// *measure.Client and *measure.Store (with SinkFunc(store.Ingest)) are
// sinks.
type Sink interface {
	Send(ctx context.Context, b measure.Batch) error
}

// SinkFunc adapts a function to a Sink.
type SinkFunc func(ctx context.Context, b measure.Batch) error

// Send calls f.
func (f SinkFunc) Send(ctx context.Context, b measure.Batch) error { return f(ctx, b) }

// Options tune the outbox; zero values take the defaults.
type Options struct {
	// Source names this process in the batches (the worker id).
	Source string
	// BatchSize closes a batch at this many events (500).
	BatchSize int
	// Interval closes a batch this long after its first event (10 s).
	Interval time.Duration
	// MaxAge drops batches older than this (7 days).
	MaxAge time.Duration
	// MaxEvents caps the outbox; the oldest batches go first (1 000 000).
	MaxEvents int
	// MinBackoff and MaxBackoff bound the retry delay (5 s, 10 min).
	MinBackoff, MaxBackoff time.Duration
	// SendTimeout bounds one send (30 s).
	SendTimeout time.Duration
	// Tick is how often the loop looks for work without a wake-up (1 s,
	// or Interval if that is shorter).
	Tick time.Duration
	Log  *slog.Logger
	// Now is the clock; tests replace it.
	Now func() time.Time
}

func (o *Options) defaults() {
	if o.BatchSize <= 0 {
		o.BatchSize = 500
	}
	if o.BatchSize > measure.MaxBatchEvents {
		o.BatchSize = measure.MaxBatchEvents
	}
	if o.Interval <= 0 {
		o.Interval = 10 * time.Second
	}
	if o.MaxAge <= 0 {
		o.MaxAge = 7 * 24 * time.Hour
	}
	if o.MaxEvents <= 0 {
		o.MaxEvents = 1_000_000
	}
	if o.MinBackoff <= 0 {
		o.MinBackoff = 5 * time.Second
	}
	if o.MaxBackoff < o.MinBackoff {
		o.MaxBackoff = max(10*time.Minute, o.MinBackoff)
	}
	if o.SendTimeout <= 0 {
		o.SendTimeout = 30 * time.Second
	}
	if o.Tick <= 0 {
		o.Tick = min(time.Second, o.Interval)
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
}

// Outbox is the queue in outbox.db.
type Outbox struct {
	db   *sql.DB
	sink Sink
	o    Options
	wake chan struct{}

	mu   sync.Mutex
	st   Status
	stop context.CancelFunc
	done chan struct{}
}

// Status is what the admin page shows of the outbox.
type Status struct {
	// Events waiting, in a batch or not yet; Batches closed and waiting.
	Events  int64 `json:"events"`
	Batches int64 `json:"batches"`
	// Oldest is the creation of the oldest waiting event (zero: none).
	Oldest time.Time `json:"oldest,omitzero"`
	// LastDelivery is the last batch the sink took.
	LastDelivery time.Time `json:"last_delivery,omitzero"`
	Delivered    int64     `json:"delivered_batches"`
	// LastError is the last failed send, cleared by a delivery.
	LastError   string    `json:"last_error,omitempty"`
	LastErrorAt time.Time `json:"last_error_at,omitzero"`
	// Dropped counts the events given up (too old, or over the cap)
	// since the start of the process.
	Dropped int64 `json:"dropped_events"`
	// Remote is true when the sink is a measurement server.
	Remote bool `json:"remote"`
}

// Open opens (and creates) the outbox at path. Start runs the delivery.
func Open(ctx context.Context, path string, sink Sink, opts Options) (*Outbox, error) {
	opts.defaults()
	q := url.Values{}
	// synchronous FULL: an appended event survives a power loss, not
	// only a crash of the process (D11).
	for _, p := range []string{"busy_timeout(10000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(FULL)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	db, err := sql.Open("sqlite", sqliteuri.DSN(path, q))
	if err != nil {
		return nil, fmt.Errorf("outbox: %w", err)
	}
	db.SetMaxOpenConns(4)
	if _, err := db.ExecContext(ctx, schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("outbox: schema: %w", err)
	}
	_, remote := sink.(*measure.Client)
	return &Outbox{db: db, sink: sink, o: opts, wake: make(chan struct{}, 1), st: Status{Remote: remote}}, nil
}

// Record appends e (measure.Recorder). It does not wait for any send.
func (o *Outbox) Record(ctx context.Context, e measure.Event) error {
	if err := e.Validate(); err != nil {
		return fmt.Errorf("outbox: event: %w", err)
	}
	b, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("outbox: %w", err)
	}
	if _, err := o.db.ExecContext(ctx, `INSERT INTO outbox_events (created_at, payload_json) VALUES (?, ?)`,
		o.o.Now().UnixMilli(), string(b)); err != nil {
		return fmt.Errorf("outbox: append: %w", err)
	}
	select {
	case o.wake <- struct{}{}:
	default:
	}
	return nil
}

// Start runs the batcher and sender until Close.
func (o *Outbox) Start(ctx context.Context) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.done != nil {
		return
	}
	ctx, o.stop = context.WithCancel(context.WithoutCancel(ctx))
	o.done = make(chan struct{})
	go o.loop(ctx)
}

func (o *Outbox) loop(ctx context.Context) {
	defer close(o.done)
	t := time.NewTicker(o.o.Tick)
	defer t.Stop()
	var pruned time.Time
	for {
		// A wake-up comes with every recorded event; the cap is checked
		// at most once a tick, since counting a large backlog is not
		// free.
		prune := time.Since(pruned) >= o.o.Tick
		if prune {
			pruned = time.Now()
		}
		if err := o.step(ctx, false, prune); err != nil && ctx.Err() == nil {
			o.o.Log.Error("measurement outbox", "error", err.Error())
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-o.wake:
		}
	}
}

// Close stops the loop, closes the open events into a batch and tries
// once to send what is due (bounded by timeout), then closes the
// database. What is not sent stays for the next start.
func (o *Outbox) Close(timeout time.Duration) error {
	o.mu.Lock()
	stop, done := o.stop, o.done
	o.mu.Unlock()
	if stop != nil {
		stop()
		<-done
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := o.Step(ctx, true); err != nil {
		o.o.Log.Warn("measurement outbox: final send", "error", err.Error())
	}
	return o.db.Close()
}

// Step does one round of work: close batches (all open events if force),
// drop what is too old or over the cap, and send the due batches in
// order until one fails. The loop calls it; tests may call it directly
// instead of Start.
func (o *Outbox) Step(ctx context.Context, force bool) error { return o.step(ctx, force, true) }

func (o *Outbox) step(ctx context.Context, force, prune bool) error {
	if err := o.batch(ctx, force); err != nil {
		return err
	}
	if prune {
		if err := o.prune(ctx); err != nil {
			return err
		}
	}
	return o.send(ctx)
}

// batch closes batches of BatchSize events, and the rest when force or
// when its first event is older than Interval.
func (o *Outbox) batch(ctx context.Context, force bool) error {
	for {
		var n int
		var first sql.NullInt64
		if err := o.db.QueryRowContext(ctx, `SELECT count(*), min(created_at) FROM outbox_events WHERE batch_id IS NULL`).Scan(&n, &first); err != nil {
			return fmt.Errorf("outbox: %w", err)
		}
		now := o.o.Now()
		if n == 0 || (n < o.o.BatchSize && !force && now.Sub(time.UnixMilli(first.Int64)) < o.o.Interval) {
			return nil
		}
		id := uuid4()
		err := o.tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, `INSERT INTO outbox_batches (id, created_at, next_at) VALUES (?, ?, 0)`, id, now.UnixMilli()); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `UPDATE outbox_events SET batch_id = ? WHERE id IN
				(SELECT id FROM outbox_events WHERE batch_id IS NULL ORDER BY id LIMIT ?)`, id, o.o.BatchSize)
			return err
		})
		if err != nil {
			return err
		}
		if n <= o.o.BatchSize {
			return nil
		}
	}
}

// prune drops batches older than MaxAge and, over MaxEvents, the oldest
// batches (and at last the oldest open events).
func (o *Outbox) prune(ctx context.Context) error {
	limit := o.o.Now().Add(-o.o.MaxAge).UnixMilli()
	rows, err := o.db.QueryContext(ctx, `SELECT b.id, b.created_at, b.attempts, b.last_error, count(e.id) FROM outbox_batches b
		LEFT JOIN outbox_events e ON e.batch_id = b.id WHERE b.created_at < ? GROUP BY b.id ORDER BY b.rowid`, limit)
	if err != nil {
		return fmt.Errorf("outbox: %w", err)
	}
	type old struct {
		id, lastErr  string
		created      int64
		attempts, ev int64
	}
	var olds []old
	for rows.Next() {
		var x old
		if err := rows.Scan(&x.id, &x.created, &x.attempts, &x.lastErr, &x.ev); err != nil {
			rows.Close()
			return fmt.Errorf("outbox: %w", err)
		}
		olds = append(olds, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("outbox: %w", err)
	}
	for _, x := range olds {
		if err := o.dropBatch(ctx, x.id); err != nil {
			return err
		}
		o.o.Log.Warn("measurement batch dropped: older than measurement.max_age", "batch", x.id, "events", x.ev,
			"created", time.UnixMilli(x.created).UTC(), "attempts", x.attempts, "last_error", x.lastErr)
		o.dropped(x.ev)
	}
	for {
		var total int64
		if err := o.db.QueryRowContext(ctx, `SELECT count(*) FROM outbox_events`).Scan(&total); err != nil {
			return fmt.Errorf("outbox: %w", err)
		}
		over := total - int64(o.o.MaxEvents)
		if over <= 0 {
			return nil
		}
		var id string
		var n int64
		err := o.db.QueryRowContext(ctx, `SELECT b.id, count(e.id) FROM outbox_batches b LEFT JOIN outbox_events e ON e.batch_id = b.id
			GROUP BY b.id ORDER BY b.rowid LIMIT 1`).Scan(&id, &n)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			// No batch left: the oldest open events go.
			if _, err := o.db.ExecContext(ctx, `DELETE FROM outbox_events WHERE id IN
				(SELECT id FROM outbox_events WHERE batch_id IS NULL ORDER BY id LIMIT ?)`, over); err != nil {
				return fmt.Errorf("outbox: %w", err)
			}
			o.o.Log.Warn("measurement events dropped: outbox over measurement.max_events", "events", over)
			o.dropped(over)
			return nil
		case err != nil:
			return fmt.Errorf("outbox: %w", err)
		}
		if err := o.dropBatch(ctx, id); err != nil {
			return err
		}
		o.o.Log.Warn("measurement batch dropped: outbox over measurement.max_events", "batch", id, "events", n)
		o.dropped(n)
	}
}

func (o *Outbox) dropped(n int64) {
	o.mu.Lock()
	o.st.Dropped += n
	o.mu.Unlock()
}

func (o *Outbox) dropBatch(ctx context.Context, id string) error {
	return o.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM outbox_events WHERE batch_id = ?`, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM outbox_batches WHERE id = ?`, id)
		return err
	})
}

// send posts the closed batches in order. A batch that is not due yet,
// or fails, stops the round: later batches wait behind it.
func (o *Outbox) send(ctx context.Context) error {
	for ctx.Err() == nil {
		var id string
		var attempts, nextAt int64
		err := o.db.QueryRowContext(ctx, `SELECT id, attempts, next_at FROM outbox_batches ORDER BY rowid LIMIT 1`).Scan(&id, &attempts, &nextAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("outbox: %w", err)
		}
		now := o.o.Now()
		if nextAt > now.UnixMilli() {
			return nil
		}
		evs, err := o.events(ctx, id)
		if err != nil {
			return err
		}
		if len(evs) == 0 {
			// Nothing readable left in it: nothing to send.
			if err := o.dropBatch(ctx, id); err != nil {
				return err
			}
			continue
		}
		sctx, cancel := context.WithTimeout(ctx, o.o.SendTimeout)
		err = o.sink.Send(sctx, measure.Batch{ID: id, Source: o.o.Source, Events: evs})
		cancel()
		if err == nil || errors.Is(err, measure.ErrKnownBatch) {
			if err := o.dropBatch(ctx, id); err != nil {
				return err
			}
			o.mu.Lock()
			o.st.LastDelivery, o.st.LastError, o.st.LastErrorAt = o.o.Now(), "", time.Time{}
			o.st.Delivered++
			o.mu.Unlock()
			continue
		}
		if ctx.Err() != nil {
			// Stopping: the attempt does not count.
			return nil
		}
		if errors.Is(err, measure.ErrRejected) {
			// The server refused the content: a retry cannot succeed,
			// and keeping it would hold every later batch back until
			// MaxAge. It is given up like a batch that is too old.
			if err := o.dropBatch(ctx, id); err != nil {
				return err
			}
			o.o.Log.Error("measurement batch dropped: rejected by the measurement server", "batch", id,
				"events", len(evs), "attempts", attempts+1, "error", err.Error())
			o.dropped(int64(len(evs)))
			o.mu.Lock()
			o.st.LastError, o.st.LastErrorAt = err.Error(), now
			o.mu.Unlock()
			continue
		}
		attempts++
		delay := o.backoff(attempts)
		msg := err.Error()
		if len(msg) > 500 {
			msg = msg[:500]
		}
		if _, err := o.db.ExecContext(ctx, `UPDATE outbox_batches SET attempts = ?, next_at = ?, last_error = ? WHERE id = ?`,
			attempts, now.Add(delay).UnixMilli(), msg, id); err != nil {
			return fmt.Errorf("outbox: %w", err)
		}
		o.mu.Lock()
		o.st.LastError, o.st.LastErrorAt = msg, now
		o.mu.Unlock()
		o.o.Log.Warn("measurement batch not delivered, will retry", "batch", id, "events", len(evs),
			"attempts", attempts, "retry_in", delay.Round(time.Second).String(), "error", msg)
		return nil
	}
	return nil
}

// backoff is MinBackoff·2^(attempts-1), at most MaxBackoff, with ±20 %
// jitter so many workers do not knock at once.
func (o *Outbox) backoff(attempts int64) time.Duration {
	d := o.o.MinBackoff
	for i := int64(1); i < attempts && d < o.o.MaxBackoff; i++ {
		d *= 2
	}
	d = min(d, o.o.MaxBackoff)
	j := time.Duration(float64(d) * (0.8 + 0.4*mrand.Float64()))
	return max(j, time.Millisecond)
}

func (o *Outbox) events(ctx context.Context, batch string) ([]measure.Event, error) {
	rows, err := o.db.QueryContext(ctx, `SELECT payload_json FROM outbox_events WHERE batch_id = ? ORDER BY id`, batch)
	if err != nil {
		return nil, fmt.Errorf("outbox: %w", err)
	}
	defer rows.Close()
	var evs []measure.Event
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, fmt.Errorf("outbox: %w", err)
		}
		var e measure.Event
		if err := json.Unmarshal([]byte(s), &e); err != nil {
			// Cannot happen for what Record wrote; skip rather than
			// block the queue.
			o.o.Log.Warn("measurement outbox: unreadable event skipped", "batch", batch, "error", err.Error())
			continue
		}
		evs = append(evs, e)
	}
	return evs, rows.Err()
}

// Status reports the depth of the queue and the last delivery.
func (o *Outbox) Status(ctx context.Context) (Status, error) {
	o.mu.Lock()
	st := o.st
	o.mu.Unlock()
	var oldest sql.NullInt64
	err := o.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM outbox_events), (SELECT count(*) FROM outbox_batches), (SELECT min(created_at) FROM outbox_events)`).
		Scan(&st.Events, &st.Batches, &oldest)
	if err != nil {
		return st, fmt.Errorf("outbox: %w", err)
	}
	if oldest.Valid {
		st.Oldest = time.UnixMilli(oldest.Int64).UTC()
	}
	return st, nil
}

func (o *Outbox) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := o.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("outbox: %w", err)
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return fmt.Errorf("outbox: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("outbox: %w", err)
	}
	return nil
}

// uuid4 is a random UUID (version 4, RFC 9562).
func uuid4() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return strings.Join([]string{h[0:8], h[8:12], h[12:16], h[16:20], h[20:32]}, "-")
}
