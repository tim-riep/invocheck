package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// AutoMailSetting is the body of GET and PUT /auto-mail: the tenant's
// automatic report mails (the sweep is the panel's, panel.AutoMails).
type AutoMailSetting struct {
	Enabled bool `json:"enabled"`
	// SubmitLink adds a new submission link for the corrected invoice.
	SubmitLink bool `json:"submit_link"`
	// ReplyTo is where the suppliers' answers go ("" none).
	ReplyTo string `json:"reply_to"`
	// Since is when they were turned on (absent while off).
	Since *time.Time `json:"since,omitempty"`
}

func autoMailSetting(a *store.AutoMail) AutoMailSetting {
	if a == nil {
		return AutoMailSetting{}
	}
	since := time.Unix(a.Since, 0).UTC()
	return AutoMailSetting{Enabled: true, SubmitLink: a.SubmitLink, ReplyTo: a.ReplyTo, Since: &since}
}

// getAutoMail is GET /auto-mail.
func (o Options) getAutoMail(w http.ResponseWriter, r *http.Request) {
	t := tenancy.FromContext(r.Context())
	st, err := o.ReportMails.Tenant(r.Context(), t.ID)
	if err != nil {
		o.internal(w, r, err, "reading the tenant", "the setting could not be read")
		return
	}
	httpx.JSON(w, http.StatusOK, autoMailSetting(st.Settings.AutoMail))
}

// putAutoMail is PUT /auto-mail.
func (o Options) putAutoMail(w http.ResponseWriter, r *http.Request) {
	var req AutoMailSetting
	dec := json.NewDecoder(io.LimitReader(r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "the body must be a JSON object with enabled, and optionally submit_link and reply_to")
		return
	}
	t := tenancy.FromContext(r.Context())
	st, err := o.ReportMails.Tenant(r.Context(), t.ID)
	if err != nil {
		o.internal(w, r, err, "reading the tenant", "the setting could not be read")
		return
	}
	var a *store.AutoMail
	if req.Enabled {
		a = &store.AutoMail{Since: o.ReportMails.CurrentTime().Unix(), SubmitLink: req.SubmitLink,
			ReplyTo: store.NormalizeEmail(strings.TrimSpace(req.ReplyTo))}
		if a.ReplyTo != "" && !ValidMailAddress(a.ReplyTo) {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "reply_to: one e-mail address")
			return
		}
		if a.SubmitLink && (o.SubmitLinks == nil || o.ShareURL == nil) {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "submit_link: this server has no submission links")
			return
		}
		// Changing the setting does not mail the checks made before.
		if old := st.Settings.AutoMail; old != nil {
			a.Since = old.Since
		}
	}
	if err := o.ReportMails.SetTenantAutoMail(r.Context(), t.ID, a); err != nil {
		o.internal(w, r, err, "storing the setting", "the setting could not be stored")
		return
	}
	detail := "auto_mail=off"
	if a != nil {
		detail = fmt.Sprintf("auto_mail=on link=%v reply_to=%s", a.SubmitLink, a.ReplyTo)
	}
	e := &store.AuditEvent{TenantID: t.ID, Actor: shareActor(r), Action: store.AuditSettings, Detail: detail, IP: httpx.ClientAddr(r)}
	if err := o.ReportMails.AddAudit(context.WithoutCancel(r.Context()), e); err != nil {
		o.Log.Error("audit log", "action", store.AuditSettings, "error", err.Error())
	}
	httpx.JSON(w, http.StatusOK, autoMailSetting(a))
}
