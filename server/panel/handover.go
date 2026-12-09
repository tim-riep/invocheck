package panel

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

// handOverMailTimeout bounds the mail to the user who got the work.
const handOverMailTimeout = 15 * time.Second

// handOver gives the open checks of the tenant's user u and the sellers
// it is responsible for to the enabled user of the field to ("" nobody),
// as on the users page: each check is in the audit log as assigned (or
// unassigned), the hand-over as a change of u, and the new user gets one
// mail of its new checks (the first api.MaxBulk listed). With the field
// disable set, an enabled u is then disabled in the same step (someone
// who leaves), and what reached it meanwhile is handed over as well.
func (p *Panel) handOver(w http.ResponseWriter, r *http.Request, rq *request, u *store.User) {
	by := rq.session.User.Email
	disable := r.FormValue("disable") != "" && u.Enabled
	if disable && u.ID == rq.session.User.ID {
		p.usersView(w, rq, http.StatusBadRequest, "", "users.not_self", "")
		return
	}
	h, err := p.o.DB.HandOverWork(r.Context(), rq.tenant.ID, u.ID, r.FormValue("to"), by)
	switch {
	case errors.Is(err, store.ErrBadAssignee):
		p.usersView(w, rq, http.StatusBadRequest, "", "users.handover_no_user", "")
		return
	case err != nil:
		p.notFoundOr(w, rq, err)
		return
	}
	if disable {
		if err := p.o.DB.DisableUserBy(r.Context(), rq.tenant.ID, u.ID, actor(rq)); err != nil {
			p.actionFailed(w, rq, err)
			return
		}
		p.audit(rq, store.AuditUserChange, u.Email, "disable")
		// A check or seller assigned to u between the hand-over and the
		// disable goes the same way.
		if more, err := p.o.DB.HandOverWork(r.Context(), rq.tenant.ID, u.ID, r.FormValue("to"), by); err == nil {
			h.Jobs = append(h.Jobs, more.Jobs...)
			h.Sellers += more.Sellers
		}
	}
	to := ""
	if h.To != nil {
		to = h.To.Email
	}
	for _, id := range h.Jobs {
		if to != "" {
			p.audit(rq, store.AuditJobAssign, id, to)
		} else {
			p.audit(rq, store.AuditJobUnassign, id, u.Email)
		}
	}
	p.audit(rq, store.AuditUserChange, u.Email, fmt.Sprintf("handed over to %s: %d checks, %d sellers",
		cmp.Or(to, "nobody"), len(h.Jobs), h.Sellers))
	if to != "" && to != by && len(h.Jobs) > 0 && p.notify != nil {
		p.mailHandOver(r.Context(), rq, h)
	}
	flash := text(rq.lang, "users.handed_over", u.Email, len(h.Jobs), h.Sellers, to)
	if to == "" {
		flash = text(rq.lang, "users.released", u.Email, len(h.Jobs), h.Sellers)
	}
	if disable {
		flash += " " + text(rq.lang, "users.handover_disabled", u.Email)
	}
	p.usersView(w, rq, http.StatusOK, flash, "", "")
}

// mailHandOver tells the user who got the checks of a hand-over about
// them, in one mail; a failed mail is only logged.
func (p *Panel) mailHandOver(ctx context.Context, rq *request, h *store.HandOver) {
	var js []*store.Job
	for _, id := range h.Jobs {
		if len(js) == api.MaxBulk {
			break
		}
		// A check deleted or expired meanwhile is left out.
		if j, err := p.o.Jobs.Get(ctx, rq.tenant.ID, id); err == nil {
			js = append(js, j)
		}
	}
	if len(js) == 0 {
		return
	}
	t := rq.tenant
	sender := cmp.Or(t.Name, t.Slug)
	mctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), handOverMailTimeout)
	defer cancel()
	m := notify.AssignedMany(api.MailLanguage(t.Language), sender, h.To.Email, rq.session.User.Email, js,
		p.notify.MyChecksLink(t.Slug), p.notify.JobLink(t.Slug, js[0].ID))
	if err := p.notify.SendReport(mctx, m); err != nil && p.o.Log != nil {
		p.o.Log.Warn("mail of a hand-over", "tenant", t.Slug, "checks", len(js), "error", err.Error())
	}
}
