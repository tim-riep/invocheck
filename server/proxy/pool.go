// Package proxy is the gateway side of the internal protocol: a pool of
// workers, remote (RemoteWorker, over HTTP) and optionally one in this
// process, with health polling, least-in-flight balancing and failover.
// The Pool is itself a checker.Worker.
package proxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
)

// Member is a worker of the pool.
type Member interface {
	checker.Worker
	// Name identifies the worker in logs and the admin panel.
	Name() string
	// Health returns nil if the worker can take checks.
	Health(ctx context.Context) error
}

// Local makes a worker of this process a member: always healthy.
type Local struct{ checker.Worker }

// Name is "local".
func (Local) Name() string { return "local" }

// Health is always nil.
func (Local) Health(context.Context) error { return nil }

// ErrNoWorker is returned when no healthy worker is left to try.
var ErrNoWorker = checker.ErrNoWorker

// DownAfter is the number of failures in a row that mark a worker down;
// one success marks it up.
const DownAfter = 3

// Options configure a pool.
type Options struct {
	Members []Member
	// Interval of the health polling (default 5s).
	Interval time.Duration
	// Attempts is the most workers one check is tried on (default 3).
	Attempts int
	// Timeout bounds one check across its attempts (0: none). A check
	// that runs out of it is not retried (D17).
	Timeout time.Duration
	Log     *slog.Logger
}

// Pool balances checks over its members.
type Pool struct {
	o  Options
	ms []*member
	rr atomic.Uint64
}

type member struct {
	w        Member
	local    bool
	inFlight atomic.Int64
	checks   atomic.Int64
	failures atomic.Int64

	mu        sync.Mutex
	up        bool
	fails     int
	lastErr   string
	lastCheck time.Time
}

// New returns a pool. Local members are up from the start, remote ones
// after their first successful health check.
func New(o Options) *Pool {
	if o.Interval <= 0 {
		o.Interval = 5 * time.Second
	}
	if o.Attempts < 1 {
		o.Attempts = 3
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	p := &Pool{o: o}
	for _, w := range o.Members {
		_, local := w.(Local)
		p.ms = append(p.ms, &member{w: w, local: local, up: local})
	}
	return p
}

// Start polls the health of the members now and every interval until ctx
// is done.
func (p *Pool) Start(ctx context.Context) {
	go func() {
		t := time.NewTicker(p.o.Interval)
		defer t.Stop()
		for {
			p.Poll(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// Poll checks the health of every remote member once, at the same time.
func (p *Pool) Poll(ctx context.Context) {
	var wg sync.WaitGroup
	for _, m := range p.ms {
		if m.local {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			hctx, cancel := context.WithTimeout(ctx, min(p.o.Interval, 5*time.Second))
			err := m.w.Health(hctx)
			cancel()
			if ctx.Err() != nil {
				return
			}
			p.report(m, err)
		}()
	}
	wg.Wait()
}

// report records a health result of m: DownAfter failures in a row mark it
// down, one success up.
func (p *Pool) report(m *member, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastCheck = time.Now()
	if err == nil {
		if !m.up {
			p.o.Log.Info("worker up", "worker", m.w.Name())
		}
		m.up, m.fails, m.lastErr = true, 0, ""
		return
	}
	m.fails++
	m.lastErr = err.Error()
	if m.up && m.fails >= DownAfter {
		m.up = false
		p.o.Log.Warn("worker down", "worker", m.w.Name(), "error", m.lastErr)
	}
}

func (m *member) isUp() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.up
}

// pick returns the healthy member not in tried with the fewest checks in
// flight; ties go round robin.
func (p *Pool) pick(tried map[*member]bool) *member {
	n := len(p.ms)
	start := int(p.rr.Add(1) % uint64(max(n, 1)))
	var best *member
	for i := range n {
		m := p.ms[(start+i)%n]
		if tried[m] || !m.isUp() {
			continue
		}
		if best == nil || m.inFlight.Load() < best.inFlight.Load() {
			best = m
		}
	}
	return best
}

// Check runs req on a healthy worker. A worker that cannot be reached,
// whose answer breaks off, or that refuses with 502 or 503 counts as a health failure (unless it is only
// busy, ErrBusy) and the next one is
// tried, up to Attempts; any other error, and the end of the timeout, is
// returned at once.
func (p *Pool) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	if p.o.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, p.o.Timeout)
		defer cancel()
	}
	tried := map[*member]bool{}
	var last error
	failed := false
	for range p.o.Attempts {
		m := p.pick(tried)
		if m == nil {
			break
		}
		tried[m] = true
		m.inFlight.Add(1)
		m.checks.Add(1)
		rep, err := m.w.Check(ctx, req)
		m.inFlight.Add(-1)
		if err == nil {
			return rep, nil
		}
		m.failures.Add(1)
		if !errors.Is(err, ErrUnavailable) || ctx.Err() != nil {
			return nil, err
		}
		p.o.Log.Warn("worker failed, trying another", "worker", m.w.Name(), "error", err.Error())
		if !errors.Is(err, ErrBusy) {
			p.report(m, err)
		}
		failed = failed || errors.Is(err, errBroken)
		last = err
	}
	if failed {
		// The connection to a worker broke after the check was sent: a
		// job counts it as an attempt, so an invoice that kills its
		// workers is not tried on them again and again for
		// jobs.no_worker_wait.
		return nil, fmt.Errorf("%w: %w: %v", ErrNoWorker, checker.ErrWorkersFailed, last)
	}
	if last != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoWorker, last)
	}
	return nil, ErrNoWorker
}

// Ready returns nil if at least one member is up.
func (p *Pool) Ready() error {
	for _, m := range p.ms {
		if m.isUp() {
			return nil
		}
	}
	return ErrNoWorker
}

// InFlight is the number of checks running on all members.
func (p *Pool) InFlight() int {
	var n int64
	for _, m := range p.ms {
		n += m.inFlight.Load()
	}
	return int(n)
}

// WorkerStatus is the state of one member.
type WorkerStatus struct {
	Name      string    `json:"name"`
	Local     bool      `json:"local"`
	Up        bool      `json:"up"`
	InFlight  int64     `json:"in_flight"`
	Checks    int64     `json:"checks"`
	Failures  int64     `json:"failures"`
	LastCheck time.Time `json:"last_check"`
	LastError string    `json:"last_error,omitempty"`
}

// Status returns the state of every member, in configuration order.
func (p *Pool) Status() []WorkerStatus {
	out := make([]WorkerStatus, 0, len(p.ms))
	for _, m := range p.ms {
		m.mu.Lock()
		s := WorkerStatus{Name: m.w.Name(), Local: m.local, Up: m.up, LastCheck: m.lastCheck, LastError: m.lastErr}
		m.mu.Unlock()
		s.InFlight, s.Checks, s.Failures = m.inFlight.Load(), m.checks.Load(), m.failures.Load()
		out = append(out, s)
	}
	return out
}
