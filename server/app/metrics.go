package app

import (
	"context"
	"time"

	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/measure/outbox"
	"github.com/tim-riep/invocheck/server/metrics"
	"github.com/tim-riep/invocheck/server/proxy"
	"github.com/tim-riep/invocheck/server/store"
)

// age is the seconds from t to now, 0 for a zero t.
func age(now, t time.Time) float64 {
	if t.IsZero() {
		return 0
	}
	return max(now.Sub(t).Seconds(), 0)
}

func one(v float64) []metrics.Sample { return []metrics.Sample{{Value: v}} }

// InstrumentJobs registers the gauges of the job queue: the jobs waiting
// in memory (for a runner or a healthy worker), the capacity, and the
// queued jobs of the table with the age of the oldest.
func InstrumentJobs(r *metrics.Registry, db *store.DB, jm *jobs.Manager, capacity int) {
	r.GaugeFunc("invocheck_jobs_queue_depth", "Asynchronous jobs waiting for a runner or a healthy worker.", nil,
		func(context.Context) []metrics.Sample { return one(float64(jm.Depth())) })
	r.GaugeFunc("invocheck_jobs_queue_capacity", "Most asynchronous jobs that may wait (jobs.queue).", nil,
		func(context.Context) []metrics.Sample { return one(float64(capacity)) })
	r.GaugeFunc("invocheck_jobs_oldest_queued_age_seconds", "Age of the oldest job in state queued (0: none).", nil,
		func(ctx context.Context) []metrics.Sample {
			b, err := db.QueuedJobs(ctx)
			if err != nil {
				return nil
			}
			return one(age(db.Now(), b.Oldest))
		})
}

// InstrumentPool registers the state of the gateway's workers, labelled
// by the configured name (the URL of a remote worker, "local").
func InstrumentPool(r *metrics.Registry, p *proxy.Pool) {
	each := func(f func(proxy.WorkerStatus) float64) func(context.Context) []metrics.Sample {
		return func(context.Context) []metrics.Sample {
			var ss []metrics.Sample
			for _, w := range p.Status() {
				ss = append(ss, metrics.Sample{Labels: []string{w.Name}, Value: f(w)})
			}
			return ss
		}
	}
	worker := []string{"worker"}
	r.GaugeFunc("invocheck_worker_up", "1 if the worker passed its last health check, else 0.", worker,
		each(func(w proxy.WorkerStatus) float64 {
			if w.Up {
				return 1
			}
			return 0
		}))
	r.GaugeFunc("invocheck_worker_in_flight", "Checks the gateway has running on the worker.", worker,
		each(func(w proxy.WorkerStatus) float64 { return float64(w.InFlight) }))
	r.CounterFunc("invocheck_worker_checks_total", "Checks the gateway sent to the worker since its start.", worker,
		each(func(w proxy.WorkerStatus) float64 { return float64(w.Checks) }))
	r.CounterFunc("invocheck_worker_failures_total", "Checks sent to the worker that returned an error (unavailable, busy, cut off, or the check failed).", worker,
		each(func(w proxy.WorkerStatus) float64 { return float64(w.Failures) }))
}

// InstrumentOutbox registers the state of the measurement outbox.
func InstrumentOutbox(r *metrics.Registry, ob *outbox.Outbox) {
	status := func(ctx context.Context, f func(outbox.Status) float64) []metrics.Sample {
		st, err := ob.Status(ctx)
		if err != nil {
			return nil
		}
		return one(f(st))
	}
	gauge := func(name, help string, f func(outbox.Status) float64) {
		r.GaugeFunc(name, help, nil, func(ctx context.Context) []metrics.Sample { return status(ctx, f) })
	}
	gauge("invocheck_outbox_events", "Measurement events waiting in the outbox, in a batch or not yet.",
		func(st outbox.Status) float64 { return float64(st.Events) })
	gauge("invocheck_outbox_batches", "Closed measurement batches waiting for delivery.",
		func(st outbox.Status) float64 { return float64(st.Batches) })
	gauge("invocheck_outbox_oldest_age_seconds", "Age of the oldest waiting measurement event, so of the oldest batch (0: none).",
		func(st outbox.Status) float64 { return age(time.Now(), st.Oldest) })
	gauge("invocheck_outbox_last_delivery_timestamp_seconds", "Time of the last batch the measurement sink took (0: none since the start).",
		func(st outbox.Status) float64 {
			if st.LastDelivery.IsZero() {
				return 0
			}
			return float64(st.LastDelivery.Unix())
		})
	r.CounterFunc("invocheck_outbox_delivered_batches_total", "Measurement batches delivered since the start.", nil,
		func(ctx context.Context) []metrics.Sample {
			return status(ctx, func(st outbox.Status) float64 { return float64(st.Delivered) })
		})
	r.CounterFunc("invocheck_outbox_dropped_events_total", "Measurement events given up (too old or over the cap) since the start.", nil,
		func(ctx context.Context) []metrics.Sample {
			return status(ctx, func(st outbox.Status) float64 { return float64(st.Dropped) })
		})
}

// InstrumentRetention registers the archive's usage per storage provider.
func InstrumentRetention(r *metrics.Registry, db *store.DB) {
	usage := func(f func(store.ProviderUsage) int64) func(context.Context) []metrics.Sample {
		return func(ctx context.Context) []metrics.Sample {
			us, err := db.ProviderUsages(ctx)
			if err != nil {
				return nil
			}
			ss := make([]metrics.Sample, len(us))
			for i, u := range us {
				ss[i] = metrics.Sample{Labels: []string{u.Provider}, Value: float64(f(u))}
			}
			return ss
		}
	}
	provider := []string{"provider"}
	r.GaugeFunc("invocheck_archive_bytes", "Bytes the archive holds in the storage provider.", provider,
		usage(func(u store.ProviderUsage) int64 { return u.Bytes }))
	r.GaugeFunc("invocheck_archive_objects", "Objects the archive holds in the storage provider.", provider,
		usage(func(u store.ProviderUsage) int64 { return u.Objects }))
	r.GaugeFunc("invocheck_archive_jobs", "Archived jobs in the storage provider.", provider,
		usage(func(u store.ProviderUsage) int64 { return u.Archives }))
}
