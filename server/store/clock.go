package store

import (
	"context"
	"database/sql"
	"sync"
	"sync/atomic"
	"time"
)

// The clock of a database shared by several gateways. Leases (of jobs,
// of sweepers, of callback deliveries and check slots) are times written
// by one process and compared by another, so the processes must agree on
// the time: a gateway whose clock ran ahead would take the leases of the
// others before they ran out. On PostgreSQL the DB's default clock is
// this process's clock corrected by its offset from the database
// server's, measured at the open and every ClockEvery, so every gateway
// on one database keeps the server's time (to about half a round trip).

// ClockEvery is how often the offset from the database server's clock is
// measured again.
const ClockEvery = time.Minute

// dbClock is a process clock corrected by an offset.
type dbClock struct {
	db   *sql.DB
	off  atomic.Int64 // nanoseconds to add to time.Now
	stop chan struct{}
	once sync.Once
}

func (c *dbClock) now() time.Time { return time.Now().Add(time.Duration(c.off.Load())) }

// measure measures the offset from the server's clock. A measurement
// whose round trip took longer than a second is not taken (too coarse).
func (c *dbClock) measure(ctx context.Context) error {
	t0 := time.Now()
	var us int64
	err := c.db.QueryRowContext(ctx, `SELECT (extract(epoch FROM clock_timestamp()) * 1000000)::bigint`).Scan(&us)
	t1 := time.Now()
	if err != nil {
		return err
	}
	rtt := t1.Sub(t0)
	if rtt > time.Second {
		return nil
	}
	c.off.Store(int64(time.UnixMicro(us).Sub(t0.Add(rtt / 2))))
	return nil
}

// run measures the offset every ClockEvery until close.
func (c *dbClock) run() {
	t := time.NewTicker(ClockEvery)
	defer t.Stop()
	for {
		select {
		case <-c.stop:
			return
		case <-t.C:
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		c.measure(ctx) // a failure keeps the last offset
		cancel()
	}
}

func (c *dbClock) close() { c.once.Do(func() { close(c.stop) }) }

// ClockOffset is how far the database server's clock is ahead of this
// process's (zero on SQLite, whose clock is this process's).
func (d *DB) ClockOffset() time.Duration {
	if d.clock == nil {
		return 0
	}
	return time.Duration(d.clock.off.Load())
}
