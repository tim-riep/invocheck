package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
)

// CallbackAttempt is an attempt in the history of a callback delivery.
type CallbackAttempt struct {
	// Attempt is its number, from 1 again after a redelivery.
	Attempt int       `json:"attempt"`
	At      time.Time `json:"at"`
	// Status is the HTTP status of the answer; left out if there was none.
	Status     int    `json:"status,omitempty"`
	Error      string `json:"error,omitempty"`
	DurationMS int64  `json:"duration_ms"`
	// State is the delivery's state after it: pending (another attempt
	// follows), delivered or failed.
	State string `json:"state"`
}

// CallbackHistory is the state of a callback with the history of its
// attempts, newest first (at most 50).
type CallbackHistory struct {
	CallbackState
	History []CallbackAttempt `json:"history"`
}

// jobCallback is GET /jobs/{id}/callback: the state of the job's callback
// with the history of its attempts, newest first.
func (o Options) jobCallback(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	if j.Mode != store.ModeCallback {
		httpx.Error(w, http.StatusConflict, "no_callback", "the job is not a callback job")
		return
	}
	x, err := o.Callbacks.Delivery(r.Context(), j.TenantID, j.ID)
	o.answerCallback(w, r, j.CallbackURL, x, err)
}

// batchCallback is GET /batches/{id}/callback, jobCallback for a batch.
func (o Options) batchCallback(w http.ResponseWriter, r *http.Request) {
	b, _ := o.getBatch(w, r)
	if b == nil {
		return
	}
	if b.CallbackURL == "" {
		httpx.Error(w, http.StatusConflict, "no_callback", "the batch has no callback URL")
		return
	}
	x, err := o.Callbacks.BatchDelivery(r.Context(), b.TenantID, b.ID)
	o.answerCallback(w, r, b.CallbackURL, x, err)
}

// answerCallback answers the state of the delivery x (waiting if it has
// none yet) with its history.
func (o Options) answerCallback(w http.ResponseWriter, r *http.Request, url string, x *store.Delivery, err error) {
	if errors.Is(err, store.ErrNotFound) {
		x, err = nil, nil
	}
	if err != nil {
		o.internal(w, r, err, "reading a callback delivery", "the callback delivery could not be read")
		return
	}
	c := CallbackHistory{CallbackState: *o.callbackState(url, x), History: []CallbackAttempt{}}
	if x != nil {
		h, err := o.Callbacks.History(r.Context(), x.TenantID, x)
		if err != nil {
			o.internal(w, r, err, "reading a callback history", "the callback history could not be read")
			return
		}
		for _, a := range h {
			c.History = append(c.History, CallbackAttempt{Attempt: a.Attempt, At: a.At, Status: a.Status, Error: a.Error,
				DurationMS: a.Duration.Milliseconds(), State: a.State})
		}
	}
	httpx.JSON(w, http.StatusOK, c)
}
