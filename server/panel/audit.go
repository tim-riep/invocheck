package panel

import (
	"context"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/tim-riep/invocheck/server/store"
)

// AuditPage is the number of events of a page of the audit log.
const AuditPage = 100

// record writes an event to the audit log. A failure is logged and does
// not fail the request: the action is done by then.
func (p *Panel) record(r *http.Request, tenantID int64, actor, action, target, detail string) {
	e := &store.AuditEvent{TenantID: tenantID, Actor: actor, Action: action, Target: target, Detail: detail, IP: clientIP(r)}
	// The request may be cancelled once the action is done; the entry is
	// still written.
	if err := p.o.DB.AddAudit(context.WithoutCancel(r.Context()), e); err != nil {
		p.o.Log.Error("audit log", "action", action, "error", err.Error())
	}
}

// audit records an action of the logged-in user of the tenant panel.
func (p *Panel) audit(rq *request, action, target, detail string) {
	p.record(rq.r, rq.tenant.ID, rq.session.User.Email, action, target, detail)
}

// audit records an action of the logged-in administrator; tenantID is
// the tenant it changed (store.Platform: none), whose owners see it in
// their audit log.
func (a *Admin) audit(rq *request, tenantID int64, action, target, detail string) {
	a.p.record(rq.r, tenantID, rq.session.User.Email, action, target, detail)
}

// auditQuery reads the filter and the page of an audit page.
func auditQuery(r *http.Request) (action string, before int64) {
	action = strings.TrimSpace(r.URL.Query().Get("action"))
	if len(action) > 50 {
		action = ""
	}
	before, _ = strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	return action, before
}

// auditView is the data of an audit page.
type auditView struct {
	Events []*store.AuditEvent
	Action string
	Tenant string
	// Next is the id to page on from ("" if this is the last page).
	Next string
	// All shows the tenant column (admin).
	All bool
}

func pageOf(es []*store.AuditEvent) string {
	if len(es) < AuditPage {
		return ""
	}
	return strconv.FormatInt(es[len(es)-1].ID, 10)
}

func (p *Panel) auditPage(w http.ResponseWriter, r *http.Request, rq *request) {
	action, before := auditQuery(r)
	es, err := p.o.DB.AuditEvents(r.Context(), store.AuditFilter{Tenant: rq.tenant.ID, Action: action, Before: before, Limit: AuditPage})
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	v := p.view(rq, "audit")
	v.Data = auditView{Events: es, Action: action, Next: pageOf(es)}
	p.render(w, http.StatusOK, "audit", v)
}

func (a *Admin) auditPage(w http.ResponseWriter, r *http.Request, rq *request) {
	action, before := auditQuery(r)
	f := store.AuditFilter{AllTenants: true, Action: action, Before: before, Limit: AuditPage}
	slug := strings.TrimSpace(r.URL.Query().Get("tenant"))
	switch slug {
	case "":
	case "-":
		f.AllTenants, f.Tenant = false, store.Platform
	default:
		t, err := a.p.o.DB.TenantBySlug(r.Context(), slug)
		if err != nil {
			a.notFoundOr(w, rq, err)
			return
		}
		f.AllTenants, f.Tenant = false, t.ID
	}
	es, err := a.p.o.DB.AuditEvents(r.Context(), f)
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	v := a.view(rq, "audit")
	v.Data = auditView{Events: es, Action: action, Tenant: slug, Next: pageOf(es), All: true}
	a.render(w, http.StatusOK, "audit", v)
}

// keyName is the name of the tenant's API key id, for the audit log ("" if
// unknown).
func keyName(ctx context.Context, db *store.DB, tenantID, id int64) string {
	ks, err := db.APIKeys(ctx, tenantID)
	if err != nil {
		return ""
	}
	for _, k := range ks {
		if k.ID == id {
			return k.Name
		}
	}
	return ""
}

// exportTenant hands out all data of the tenant as a ZIP file
// (retention.Manager.Export), written to a temporary file first so that a
// failure is an error page, not a broken download.
func (a *Admin) exportTenant(w http.ResponseWriter, r *http.Request, rq *request) {
	t := a.tenant(w, rq)
	if t == nil {
		return
	}
	if a.p.o.Retention == nil {
		a.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	f, err := os.CreateTemp("", "invocheck-export-*.zip")
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := a.p.o.Retention.Export(r.Context(), t, f); err != nil {
		a.internal(w, rq, err)
		return
	}
	size, err := f.Seek(0, io.SeekCurrent)
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	a.audit(rq, t.ID, store.AuditTenantExport, t.Slug, "")
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Security-Policy", downloadCSP)
	h.Set("Content-Disposition", `attachment; filename="invocheck-`+t.Slug+`-`+a.p.now().UTC().Format("20060102")+`.zip"`)
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	io.Copy(w, f)
}

// deleteTenant removes the tenant and all its data
// (retention.Manager.DeleteTenant) once the administrator typed its slug.
func (a *Admin) deleteTenant(w http.ResponseWriter, r *http.Request, rq *request) {
	t := a.tenant(w, rq)
	if t == nil {
		return
	}
	if a.p.o.Retention == nil {
		a.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	if r.FormValue("confirm") != t.Slug {
		a.tenantView(w, rq, http.StatusBadRequest, t, a.formOf(t), "", text(rq.lang, "admin.delete_confirm", t.Slug))
		return
	}
	if err := a.p.o.Retention.DeleteTenant(r.Context(), t); err != nil {
		a.internal(w, rq, err)
		return
	}
	a.p.o.Log.Info("admin tenant deleted", "tenant", t.Slug, "user_id", rq.session.User.ID)
	a.audit(rq, store.Platform, store.AuditTenantDelete, t.Slug, "id "+strconv.FormatInt(t.ID, 10))
	a.tenantsView(w, rq, http.StatusOK, text(rq.lang, "admin.deleted", t.Slug), "", nil)
}
