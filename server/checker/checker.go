// Package checker runs the checks of the server. A Worker checks one
// invoice; LocalWorker does it in this process with the library.
package checker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/measure"
	"github.com/tim-riep/invocheck/server/metrics"
)

// Request is one invoice to check.
type Request struct {
	Data []byte
	// Language of the report, "de" or "en"; empty is the worker's default.
	Language string
	// HTML builds the HTML report too.
	HTML bool
	// TenantID and Mode (sync, poll or callback) are what the check is
	// measured by; a check without them is not measured.
	TenantID int64
	Mode     string
	// ID is the id of the check (the job id), recorded with its event so
	// a check reported twice counts once; empty if there is none.
	ID string
	// Profile is the tenant's rule profile; nil for none.
	Profile *Profile
}

// ErrNoWorker is returned by a Worker that has no healthy worker to run a
// check on (a gateway whose workers are all down).
var ErrNoWorker = errors.New("no healthy worker")

// ErrWorkersFailed is wrapped, next to ErrNoWorker, by the error of a
// check whose connection to a worker broke after it was sent: unlike a
// check that found no healthy worker, could not connect, or met only busy
// ones, it may have begun and may be what made the worker fail, so a job
// counts it as an attempt (jobs.max_attempts) when it waits for another
// worker.
var ErrWorkersFailed = errors.New("the workers tried failed")

// Worker checks invoices. Check returns an error only if the check could
// not be done (ctx was done, no capacity); a bad invoice is a report.
type Worker interface {
	Check(ctx context.Context, req Request) (*invocheck.Report, error)
}

// LocalWorker checks with one compiled invocheck.Checker in this process,
// with at most a fixed number of checks at once. Further checks wait for a
// slot until their context is done.
type LocalWorker struct {
	c     *invocheck.Checker
	slots *slots
	// checkWith is c.CheckWith (a test's stand-in otherwise).
	checkWith func(context.Context, []byte, invocheck.Options) (*invocheck.Report, error)

	rules ruleCache

	rec  measure.Recorder
	name string
	log  *slog.Logger

	duration *metrics.Histogram
}

// Measure makes the worker record an event of every check of a request
// with a tenant and a mode in rec, under the worker name name. A failure
// to record is logged and does not fail the check. Call it before the
// first check.
func (w *LocalWorker) Measure(rec measure.Recorder, name string, log *slog.Logger) {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	w.rec, w.name, w.log = rec, name, log
}

// Instrument registers the metrics of the worker in r: the duration of
// every check by mode and verdict, the checks in flight and the slots.
// Call it before the first check.
func (w *LocalWorker) Instrument(r *metrics.Registry) {
	w.duration = r.Histogram("invocheck_check_duration_seconds",
		"Duration of a check in this process (waiting for a slot excluded), by mode and verdict (error: no report).",
		metrics.DurationBuckets, "mode", "verdict")
	r.GaugeFunc("invocheck_checks_in_flight", "Checks running in this process.", nil, func(context.Context) []metrics.Sample {
		return []metrics.Sample{{Value: float64(w.InFlight())}}
	})
	r.GaugeFunc("invocheck_check_slots", "Checks this process runs at once at most.", nil, func(context.Context) []metrics.Sample {
		return []metrics.Sample{{Value: float64(w.slots.n)}}
	})
}

// NewLocal compiles a Checker with opts and allows slots checks at once.
func NewLocal(opts invocheck.Options, slots int) (*LocalWorker, error) {
	if slots < 1 {
		slots = 1
	}
	c, err := invocheck.New(opts)
	if err != nil {
		return nil, err
	}
	return &LocalWorker{c: c, slots: newSlots(slots), checkWith: c.CheckWith}, nil
}

// Check waits for a slot (the tenants in turn while all are taken) and
// checks req.
func (w *LocalWorker) Check(ctx context.Context, req Request) (*invocheck.Report, error) {
	if err := w.slots.acquire(ctx, req.TenantID); err != nil {
		return nil, err
	}
	defer w.slots.release()
	lang := req.Language
	if lang == "" {
		lang = w.c.Options().Language
	}
	start := time.Now()
	prof, err := req.Profile.library(&w.rules)
	if err != nil {
		return nil, err
	}
	rep, err := w.check(ctx, req.Data, invocheck.Options{Language: lang, SkipHTML: !req.HTML, Profile: prof})
	if w.duration != nil {
		verdict := "error"
		if err == nil {
			verdict = rep.Verdict.String()
		}
		w.duration.ObserveDuration(time.Since(start), metricMode(req.Mode), verdict)
	}
	if err == nil && w.rec != nil && req.TenantID > 0 && req.Mode != "" {
		ev := measure.FromReport(req.TenantID, req.Mode, rep)
		ev.At, ev.Worker = measure.Minute(time.Now()), w.name
		if measure.ValidCheckID(req.ID) {
			ev.Check = req.ID
		}
		// The check is done: its event is recorded even if the client
		// has gone meanwhile (D11).
		if err := w.rec.Record(context.WithoutCancel(ctx), ev); err != nil {
			w.log.Error("recording a measurement", "tenant_id", req.TenantID, "mode", req.Mode, "error", err.Error())
		}
	}
	return rep, err
}

// ErrPanic is the error of a check that panicked.
var ErrPanic = errors.New("checker: the check panicked")

// check runs the library's check and turns a panic of it (a bug,
// perhaps triggered by the invoice) into ErrPanic. The slot and the
// caller's own bookkeeping are released as for any failed check: a
// panic recovered further up, by the HTTP server, skipped the caller's
// release of the tenant's check slot (limits.Guard), so a few such
// invoices blocked the tenant's checks until a restart; in a job's
// runner nothing recovered it, and the process ended.
func (w *LocalWorker) check(ctx context.Context, data []byte, opts invocheck.Options) (rep *invocheck.Report, err error) {
	defer func() {
		if p := recover(); p != nil {
			log := w.log
			if log == nil {
				log = slog.Default()
			}
			log.Error("check panicked", "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
			rep, err = nil, fmt.Errorf("%w: %v", ErrPanic, p)
		}
	}()
	return w.checkWith(ctx, data, opts)
}

// metricMode bounds the mode label: the modes of the store, else "other"
// (a check without a job, as the panel's).
func metricMode(m string) string {
	switch m {
	case "sync", "poll", "callback", "mail":
		return m
	}
	return "other"
}

// InFlight is the number of checks running now.
func (w *LocalWorker) InFlight() int { return w.slots.inFlight() }

// Close removes the files of the Checker.
func (w *LocalWorker) Close() error { return w.c.Close() }
