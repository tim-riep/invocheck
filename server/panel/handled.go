package panel

import (
	"errors"
	"net/http"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/httpx"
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
// checks if the form came from there (from=open), or to the user's own
// open checks (from=mine).
func (p *Panel) backToJob(w http.ResponseWriter, rq *request, id string) {
	page := rq.base + "/jobs/" + id
	switch rq.r.PostFormValue("from") {
	case "open":
		page = rq.base + "/jobs?handled=" + store.HandledNone + "&verdict=invalid"
	case "mine":
		page = rq.base + "/jobs?assignee=" + assigneeMe + "&handled=" + store.HandledNone
	}
	http.Redirect(w, rq.r, page, http.StatusSeeOther)
}

// assignable returns the tenant's enabled users, a check can be assigned
// to them.
func (p *Panel) assignable(rq *request) ([]*store.User, error) {
	us, err := p.o.DB.Users(rq.r.Context(), rq.tenant.ID)
	if err != nil {
		return nil, err
	}
	var out []*store.User
	for _, u := range us {
		if u.Enabled {
			out = append(out, u)
		}
	}
	return out, nil
}

// assignJob assigns the job to the user of the form's address (the
// user of the session if none) and goes back to the job's page.
func (p *Panel) assignJob(w http.ResponseWriter, r *http.Request, rq *request) {
	j, ok := p.job(w, r, rq)
	if !ok {
		return
	}
	email := r.PostFormValue("email")
	if email == "" {
		email = rq.session.User.Email
	}
	a, err := p.o.DB.AssignJob(r.Context(), rq.tenant.ID, j.ID, email, rq.session.User.Email)
	switch {
	case err == nil:
	case errors.Is(err, store.ErrBadAssignee):
		p.jobViewAt(w, rq, j, http.StatusBadRequest, "", p.view(rq, "jobs").T("job.assign_no_user"), "")
		return
	default:
		p.notFoundOr(w, rq, err)
		return
	}
	p.audit(rq, store.AuditJobAssign, j.ID, a.Email)
	api.MailAssignee(r.Context(), p.notify, p.o.Log, rq.tenant, j, a)
	p.backToJob(w, rq, j.ID)
}

// unassignJob makes the job nobody's.
func (p *Panel) unassignJob(w http.ResponseWriter, r *http.Request, rq *request) {
	j, ok := p.job(w, r, rq)
	if !ok {
		return
	}
	done, err := p.o.DB.UnassignJob(r.Context(), rq.tenant.ID, j.ID)
	if err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	if done {
		var was string
		if j.Assignee != nil {
			was = j.Assignee.Email
		}
		p.audit(rq, store.AuditJobUnassign, j.ID, was)
	}
	p.backToJob(w, rq, j.ID)
}

// addComment adds the form's comment to the job and goes back to its
// page; the user the job is assigned to hears of it by mail.
func (p *Panel) addComment(w http.ResponseWriter, r *http.Request, rq *request) {
	j, ok := p.job(w, r, rq)
	if !ok {
		return
	}
	c, err := p.o.DB.AddComment(r.Context(), rq.tenant.ID, j.ID, httpx.NewID(), rq.session.User.Email, r.PostFormValue("body"))
	switch {
	case err == nil:
	case errors.Is(err, store.ErrBadComment):
		p.jobViewAt(w, rq, j, http.StatusBadRequest, "", p.view(rq, "jobs").T("job.comment_bad", store.MaxCommentBody), "")
		return
	case errors.Is(err, store.ErrTooManyComments):
		p.jobViewAt(w, rq, j, http.StatusConflict, "", p.view(rq, "jobs").T("job.comment_many", store.MaxJobComments), "")
		return
	default:
		p.notFoundOr(w, rq, err)
		return
	}
	p.audit(rq, store.AuditJobComment, j.ID, c.ID)
	api.MailCommented(r.Context(), p.o.DB, p.notify, p.o.Log, rq.tenant, j, c)
	http.Redirect(w, r, rq.base+"/jobs/"+j.ID+"#comment", http.StatusSeeOther)
}

// deleteComment deletes a comment on the check: its author deletes its
// own, an owner every one (also those of API keys and of users who left).
func (p *Panel) deleteComment(w http.ResponseWriter, r *http.Request, rq *request) {
	j, ok := p.job(w, r, rq)
	if !ok {
		return
	}
	id := r.PathValue("comment")
	c, err := p.o.DB.Comment(r.Context(), rq.tenant.ID, j.ID, id)
	if err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	if c.Author != rq.session.User.Email && rq.session.User.Role != store.RoleOwner {
		p.fail(w, rq, http.StatusForbidden, "error.forbidden")
		return
	}
	if _, err := p.o.DB.DeleteComment(r.Context(), rq.tenant.ID, j.ID, id); err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	p.audit(rq, store.AuditJobCommentDelete, j.ID, id)
	http.Redirect(w, r, rq.base+"/jobs/"+j.ID+"#comment", http.StatusSeeOther)
}
