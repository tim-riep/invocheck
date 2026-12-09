package api

import (
	"net/http"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
)

// HistoryEvent is a step in the history of a job.
type HistoryEvent struct {
	At time.Time `json:"at"`
	// Kind is received, started, finished, failed, corrected,
	// seller_assigned, comment, or the action of the audit log (job.handled,
	// job.reopen, job.assign, job.unassign, report.mail, share.create,
	// share.revoke, callback.redeliver).
	Kind string `json:"kind"`
	// Actor is the user, "api key <name> (id <id>)" or "system"; absent
	// for the job's own steps and for a platform administrator (Admin).
	Actor  string `json:"actor,omitempty"`
	Detail string `json:"detail,omitempty"`
	Admin  bool   `json:"admin,omitempty"`
}

// HistoryResponse is the answer of GET /jobs/{id}/history.
type HistoryResponse struct {
	Events []HistoryEvent `json:"events"`
}

// jobHistory is GET /jobs/{id}/history: what happened to the job, oldest
// first.
func (o Options) jobHistory(w http.ResponseWriter, r *http.Request) {
	j := o.getJob(w, r)
	if j == nil {
		return
	}
	hs, err := o.Handled.JobHistory(r.Context(), j.TenantID, j)
	if err != nil {
		o.internal(w, r, err, "reading a job's history", "the history could not be read", "job_id", j.ID)
		return
	}
	resp := HistoryResponse{Events: []HistoryEvent{}}
	for _, h := range hs {
		resp.Events = append(resp.Events, historyEvent(h))
	}
	httpx.JSON(w, http.StatusOK, resp)
}

func historyEvent(h store.HistoryEntry) HistoryEvent {
	return HistoryEvent{At: h.At, Kind: h.Kind, Actor: h.Actor, Detail: h.Detail, Admin: h.Admin}
}
