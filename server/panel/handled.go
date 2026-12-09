package panel

import (
	"errors"
	"net/http"

	"github.com/tim-riep/invocheck/server/store"
)

// markHandled marks the job as handled by the user, with the form's
// note, and goes back to the job's page (or the list it came from).
func (p *Panel) markHandled(w http.ResponseWriter, r *http.Request, rq *request) {
	j, ok := p.job(w, r, rq)
	if !ok {
		return
	}
	h, err := p.o.DB.SetHandled(r.Context(), rq.tenant.ID, j.ID, rq.session.User.Email, r.PostFormValue("note"))
	switch {
	case err == nil:
	case errors.Is(err, store.ErrBadNote):
		p.jobViewAt(w, rq, j, http.StatusBadRequest, "", p.view(rq, "jobs").T("job.handled_note_long", store.MaxHandledNote), "")
		return
	case errors.Is(err, store.ErrNotFinished):
		p.jobViewAt(w, rq, j, http.StatusConflict, "", p.view(rq, "jobs").T("job.handled_not_done"), "")
		return
	default:
		p.notFoundOr(w, rq, err)
		return
	}
	p.audit(rq, store.AuditJobHandled, j.ID, h.Note)
	p.backToJob(w, rq, j.ID)
}

// reopenJob opens the job again.
func (p *Panel) reopenJob(w http.ResponseWriter, r *http.Request, rq *request) {
	j, ok := p.job(w, r, rq)
	if !ok {
		return
	}
	done, err := p.o.DB.ClearHandled(r.Context(), rq.tenant.ID, j.ID)
	if err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	if done {
		p.audit(rq, store.AuditJobReopen, j.ID, "")
	}
	p.backToJob(w, rq, j.ID)
}

// backToJob sends the browser to the job's page, or to the list of open
// checks if the form came from there (from=open).
func (p *Panel) backToJob(w http.ResponseWriter, rq *request, id string) {
	page := rq.base + "/jobs/" + id
	if rq.r.PostFormValue("from") == "open" {
		page = rq.base + "/jobs?handled=" + store.HandledNone + "&verdict=invalid"
	}
	http.Redirect(w, rq.r, page, http.StatusSeeOther)
}
