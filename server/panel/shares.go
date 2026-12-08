package panel

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/store"
)

// sharesView is the share links of the job of a page.
type sharesView struct {
	// Can: the job's report can be shared (done, with HTML, in the
	// buffer).
	Can    bool
	List   []*store.Share
	Action string
	Days   int
	Max    int
}

// shares returns the share links of the job for its page (nil: share
// links are off).
func (p *Panel) shares(rq *request, j *store.Job) (*sharesView, error) {
	if p.o.ShareURL == nil {
		return nil, nil
	}
	ss, err := p.o.DB.Shares(rq.r.Context(), rq.tenant.ID, j.ID)
	if err != nil {
		return nil, err
	}
	if !api.Shareable(j, p.now()) && len(ss) == 0 {
		return nil, nil
	}
	return &sharesView{Can: api.Shareable(j, p.now()), List: ss, Action: rq.base + "/jobs/" + j.ID + "/shares",
		Days: api.ShareDays, Max: api.MaxShareDays}, nil
}

// createShare makes a share link of the job's report and shows it once
// on the job's page.
func (p *Panel) createShare(w http.ResponseWriter, r *http.Request, rq *request) {
	j, ok := p.job(w, r, rq)
	if !ok {
		return
	}
	days := api.ShareDays
	if d := strings.TrimSpace(r.PostFormValue("days")); d != "" {
		n, err := strconv.Atoi(d)
		if err != nil || n < 1 || n > api.MaxShareDays {
			p.fail(w, rq, http.StatusBadRequest, "share.bad_days")
			return
		}
		days = n
	}
	if !api.Shareable(j, p.now()) {
		p.fail(w, rq, http.StatusConflict, "share.not_shareable")
		return
	}
	s, token, err := api.CreateShare(r.Context(), p.o.DB, j, days, rq.session.User.Email, p.now())
	switch {
	case errors.Is(err, store.ErrTooManyShares):
		p.fail(w, rq, http.StatusConflict, "share.too_many")
		return
	case err != nil:
		p.notFoundOr(w, rq, err)
		return
	}
	p.audit(rq, store.AuditShareCreate, j.ID, "share="+s.ID+" expires="+s.ExpiresAt.Format(time.RFC3339))
	p.jobView(w, rq, j, text(rq.lang, "share.created", s.ExpiresAt.UTC().Format("2006-01-02 15:04")+" UTC"),
		p.o.ShareURL(r, rq.tenant.Slug, token))
}

// revokeShare ends a share link of the job.
func (p *Panel) revokeShare(w http.ResponseWriter, r *http.Request, rq *request) {
	id, share := r.PathValue("id"), r.PathValue("share")
	if err := p.o.DB.DeleteShare(r.Context(), rq.tenant.ID, id, share); err != nil {
		p.notFoundOr(w, rq, err)
		return
	}
	p.audit(rq, store.AuditShareRevoke, id, fmt.Sprintf("share=%s", share))
	http.Redirect(w, r, rq.base+"/jobs/"+id, http.StatusSeeOther)
}
