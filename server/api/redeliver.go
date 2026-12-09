package api

import (
	"errors"
	"net/http"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
)

// redeliverJob is POST /jobs/{id}/callback: the ended delivery of a
// callback job is made again, with a full schedule of attempts; the
// answer (202) is the delivery's new state.
func (o Options) redeliverJob(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	if j.Mode != store.ModeCallback {
		httpx.Error(w, http.StatusConflict, "no_callback", "the job is not a callback job")
		return
	}
	err := o.Callbacks.Redeliver(r.Context(), j.TenantID, j.ID)
	if !o.redeliverError(w, r, err) {
		return
	}
	o.auditRedelivery(r, j.TenantID, j.ID)
	x, err := o.Callbacks.Delivery(r.Context(), j.TenantID, j.ID)
	o.answerRedelivery(w, r, j.CallbackURL, x, err)
}

// redeliverBatch is POST /batches/{id}/callback, redeliverJob for a batch.
func (o Options) redeliverBatch(w http.ResponseWriter, r *http.Request) {
	b, _ := o.getBatch(w, r)
	if b == nil {
		return
	}
	if b.CallbackURL == "" {
		httpx.Error(w, http.StatusConflict, "no_callback", "the batch has no callback URL")
		return
	}
	err := o.Callbacks.RedeliverBatch(r.Context(), b.TenantID, b.ID)
	if !o.redeliverError(w, r, err) {
		return
	}
	o.auditRedelivery(r, b.TenantID, "batch "+b.ID)
	x, err := o.Callbacks.BatchDelivery(r.Context(), b.TenantID, b.ID)
	o.answerRedelivery(w, r, b.CallbackURL, x, err)
}

// redeliverError answers the error of a redelivery and reports whether
// there was none.
func (o Options) redeliverError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return true
	case errors.Is(err, store.ErrNotFound):
		// The job has not ended (or was deleted meanwhile).
		w.Header().Set("Retry-After", "5")
		httpx.Error(w, http.StatusConflict, "not_done", "the job has not ended yet")
	case errors.Is(err, store.ErrDeliveryPending):
		httpx.Error(w, http.StatusConflict, "delivery_pending", "the callback is still being delivered")
	case errors.Is(err, store.ErrDeliveryGone):
		httpx.Error(w, http.StatusGone, "expired", "the job has expired; it cannot be delivered again")
	default:
		o.internal(w, r, err, "redelivering a callback", "the callback could not be delivered again")
	}
	return false
}

func (o Options) answerRedelivery(w http.ResponseWriter, r *http.Request, url string, x *store.Delivery, err error) {
	if err != nil {
		o.internal(w, r, err, "reading a callback delivery", "the callback delivery could not be read")
		return
	}
	httpx.JSON(w, http.StatusAccepted, o.callbackState(url, x))
}

// callbackState is the state of a callback; x nil: the job or batch has
// not ended (waiting).
func (o Options) callbackState(url string, x *store.Delivery) *CallbackState {
	c := &CallbackState{URL: url, State: "waiting", MaxAttempts: o.Callbacks.Attempts()}
	if x != nil {
		c.State, c.Attempts, c.LastAt, c.LastStatus, c.LastError, c.DoneAt = x.State, x.Attempts, x.LastAt, x.LastStatus, x.LastError, x.DoneAt
		if x.State == store.DeliveryPending {
			c.NextAt = &x.NextAt
		}
	}
	return c
}

// auditRedelivery records a redelivery in the tenant's audit log, as the
// panel does (target: the job's id or "batch <id>"), so the job's
// history shows it too.
func (o Options) auditRedelivery(r *http.Request, tenantID int64, target string) {
	if o.Handled != nil {
		o.auditHandled(r, tenantID, shareActor(r), store.AuditCallbackRedeliver, target, "")
	}
}
