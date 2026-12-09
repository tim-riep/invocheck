package panel

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/store"
)

// The bulk_error values of the job list after a bulk change.
const (
	bulkErrNone = "none" // no check ticked
	bulkErrNote = "note" // the note is too long
	bulkErrUser = "user" // no enabled user has the address
	bulkErrMany = "many" // more than api.MaxBulk checks match the filters
	// bulkErrConfirm: delete without its confirmation ticked.
	bulkErrConfirm = "confirm"
	// bulkErrComment: a comment empty or too long.
	bulkErrComment = "comment"
)

// bulkJobs applies the form's action to the ticked checks (fields id),
// or with all=1 to all the checks of the list's filters (at most
// api.MaxBulk), and goes back to the job list with its filters (field back) and the
// count of the changed checks.
func (p *Panel) bulkJobs(w http.ResponseWriter, r *http.Request, rq *request) {
	if err := r.ParseForm(); err != nil {
		p.fail(w, rq, http.StatusBadRequest, "jobs.bulk_bad")
		return
	}
	back, _ := url.ParseQuery(r.PostFormValue("back"))
	page := filterQuery(jobFilter(back))
	if b := back.Get("before"); b != "" && len(b) <= maxQuery {
		page.Set("before", b)
	}
	ids := r.PostForm["id"]
	if r.PostFormValue("all") == "1" {
		// All the checks of the list's filters, from the newest, rather
		// than the ticked ones of its page.
		f := listFilter(rq, jobFilter(back))
		f.Limit = api.MaxBulk + 1
		js, err := p.o.Jobs.List(r.Context(), rq.tenant.ID, f)
		if err != nil {
			p.notFoundOr(w, rq, err)
			return
		}
		if len(js) > api.MaxBulk {
			page.Set("bulk_error", bulkErrMany)
			http.Redirect(w, r, rq.base+"/jobs?"+page.Encode(), http.StatusSeeOther)
			return
		}
		ids = make([]string, 0, len(js))
		for _, j := range js {
			ids = append(ids, j.ID)
		}
	}
	action := r.PostFormValue("action")
	if action == api.BulkDelete && r.PostFormValue("confirm") != "delete" {
		// Deleting cannot be undone: the box must be ticked as well.
		page.Set("bulk_error", bulkErrConfirm)
		http.Redirect(w, r, rq.base+"/jobs?"+page.Encode(), http.StatusSeeOther)
		return
	}
	email := r.PostFormValue("email")
	if email == "" {
		email = rq.session.User.Email
	}
	by := rq.session.User.Email
	b := api.Bulk{Jobs: p.o.Jobs, Store: p.o.DB, Notify: p.notify, Log: p.o.Log,
		Audit: func(action, target, detail string) { p.audit(rq, action, target, detail) }}
	res, err := b.Run(r.Context(), rq.tenant, by, action, ids, r.PostFormValue("note"), email)
	switch {
	case err == nil:
		page.Set("done", strconv.Itoa(res.Done))
		page.Set("of", strconv.Itoa(len(res.Results)))
		if action == api.BulkDelete {
			page.Set("deleted", "1")
		}
	case errors.Is(err, api.ErrBadBulk) && len(ids) == 0:
		page.Set("bulk_error", bulkErrNone)
	case errors.Is(err, api.ErrBadBulk):
		p.fail(w, rq, http.StatusBadRequest, "jobs.bulk_bad")
		return
	case errors.Is(err, store.ErrBadNote):
		page.Set("bulk_error", bulkErrNote)
	case errors.Is(err, store.ErrBadComment):
		page.Set("bulk_error", bulkErrComment)
	case errors.Is(err, store.ErrBadAssignee):
		page.Set("bulk_error", bulkErrUser)
	default:
		p.internal(w, rq, err)
		return
	}
	http.Redirect(w, r, rq.base+"/jobs?"+page.Encode(), http.StatusSeeOther)
}

// bulkMessage sets the flash or the error of the job list after a bulk
// change (query done and of, or bulk_error).
func bulkMessage(v *view, q url.Values) {
	switch q.Get("bulk_error") {
	case bulkErrNone:
		v.Error = v.T("jobs.bulk_none")
		return
	case bulkErrNote:
		v.Error = v.T("job.handled_note_long", store.MaxHandledNote)
		return
	case bulkErrUser:
		v.Error = v.T("job.assign_no_user")
		return
	case bulkErrMany:
		v.Error = v.T("jobs.bulk_many", api.MaxBulk)
		return
	case bulkErrConfirm:
		v.Error = v.T("jobs.bulk_confirm_missing")
		return
	case bulkErrComment:
		v.Error = v.T("job.comment_bad", store.MaxCommentBody)
		return
	}
	done, err1 := strconv.Atoi(q.Get("done"))
	of, err2 := strconv.Atoi(q.Get("of"))
	if err1 == nil && err2 == nil && done >= 0 && of >= done && of <= api.MaxBulk {
		v.Flash = v.T("jobs.bulk_done", done, of)
		if q.Get("deleted") == "1" {
			v.Flash = v.T("jobs.bulk_deleted", done, of)
		}
	}
}
