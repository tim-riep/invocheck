package panel

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/auth/oidc"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
)

// OIDCCookie holds the flow of an OIDC login (state, nonce, PKCE verifier)
// between the redirect to the provider and the callback.
const OIDCCookie = "__Host-invocheck_oidc"

// callbackPath is the OIDC redirect path below the tenant's prefix.
const callbackPath = "/panel/oidc/callback"

// redirectURI is the tenant's OIDC redirect URI: the origin the browser
// uses, the tenant's prefix and /panel/oidc/callback.
func (p *Panel) redirectURI(rq *request) string {
	return p.origin(rq) + strings.TrimSuffix(rq.base, "/panel") + callbackPath
}

// origin is the scheme, host and port browsers reach the tenant at.
func (p *Panel) origin(rq *request) string {
	if p.o.Origin != nil {
		return p.o.Origin(rq.r, rq.tenant.Slug)
	}
	scheme := "https"
	if p.o.InsecureCookies {
		scheme = "http"
	}
	return scheme + "://" + rq.r.Host
}

// oidcLogin returns the tenant's OIDC configuration if the OIDC login can
// be used: a client is configured, an administrator allows OIDC for the
// tenant and an owner enabled it.
func (p *Panel) oidcLogin(ctx context.Context, tenantID int64) (*store.OIDCConfig, error) {
	if p.o.OIDC == nil {
		return nil, nil
	}
	t, err := p.o.DB.Tenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if !t.Settings.OIDCAllowed {
		return nil, nil
	}
	c, err := p.o.DB.OIDCConfig(ctx, tenantID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !c.Enabled || c.Issuer == "" || c.ClientID == "" {
		return nil, nil
	}
	return c, nil
}

// setFlowCookie sets (or with "" deletes) the flow cookie. It lives for
// oidc.FlowTTL by Max-Age, independent of the store's clock.
func (p *Panel) setFlowCookie(w http.ResponseWriter, value string) {
	c := &http.Cookie{Name: p.cookieName(OIDCCookie), Value: value, Path: "/",
		Secure: !p.o.InsecureCookies, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: int(oidc.FlowTTL / time.Second)}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

// loginError shows the login page with the error of key.
func (p *Panel) loginError(w http.ResponseWriter, r *http.Request, rq *request, status int, key string) {
	p.loginView(w, r, rq, status, key, "")
}

// oidcStart sends the browser to the tenant's provider.
func (p *Panel) oidcStart(w http.ResponseWriter, r *http.Request, rq *request) {
	cfg, err := p.oidcLogin(r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if cfg == nil {
		p.fail(w, rq, http.StatusNotFound, "oidc.off")
		return
	}
	f := p.o.OIDC.NewFlow(rq.tenant.ID)
	hint := store.NormalizeEmail(r.URL.Query().Get("email"))
	if len(hint) > 254 || !strings.Contains(hint, "@") {
		hint = ""
	}
	u, err := p.o.OIDC.AuthURL(r.Context(), cfg, p.redirectURI(rq), f, hint)
	if err != nil {
		// Discovery failed (logged by the client); the password login
		// stays usable.
		p.loginError(w, r, rq, http.StatusBadGateway, "oidc.unavailable")
		return
	}
	p.setFlowCookie(w, f.Encode())
	http.Redirect(w, r, u, http.StatusSeeOther)
}

// oidcCallback finishes a login at the provider: the identity is mapped to
// a user of the tenant (by subject, then by e-mail address, else created
// as a member with auto provisioning) and a session starts.
func (p *Panel) oidcCallback(w http.ResponseWriter, r *http.Request, rq *request) {
	c, err := r.Cookie(p.cookieName(OIDCCookie))
	// The flow is used once, whatever happens.
	p.setFlowCookie(w, "")
	if err != nil {
		p.loginError(w, r, rq, http.StatusBadRequest, "oidc.flow")
		return
	}
	f, err := oidc.DecodeFlow(c.Value)
	if err != nil {
		p.loginError(w, r, rq, http.StatusBadRequest, "oidc.flow")
		return
	}
	cfg, err := p.oidcLogin(r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if cfg == nil {
		p.fail(w, rq, http.StatusNotFound, "oidc.off")
		return
	}
	if !p.o.IPLimit.Allow(httpx.LimitKey(clientIP(r))) {
		w.Header().Set("Retry-After", "60")
		p.loginError(w, r, rq, http.StatusTooManyRequests, "login.too_many")
		return
	}
	id, err := p.o.OIDC.Callback(r.Context(), cfg, p.redirectURI(rq), f, r.URL.Query())
	switch {
	case errors.Is(err, oidc.ErrFlow):
		p.loginError(w, r, rq, http.StatusBadRequest, "oidc.flow")
		return
	case errors.Is(err, oidc.ErrEmail):
		p.loginError(w, r, rq, http.StatusForbidden, "oidc.email")
		return
	case errors.Is(err, oidc.ErrGroup):
		p.loginError(w, r, rq, http.StatusForbidden, "oidc.group")
		return
	case errors.Is(err, oidc.ErrDiscovery):
		p.loginError(w, r, rq, http.StatusBadGateway, "oidc.unavailable")
		return
	case err != nil:
		p.loginError(w, r, rq, http.StatusBadGateway, "oidc.failed")
		return
	}
	u, key, err := p.oidcUser(r.Context(), cfg, id)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if u == nil {
		p.o.Log.Info("panel oidc login refused", "tenant", rq.tenant.Slug, "reason", key)
		p.record(r, rq.tenant.ID, id.Email, store.AuditLoginFailed, "", "oidc: "+key)
		p.loginError(w, r, rq, http.StatusForbidden, key)
		return
	}
	if err := p.o.DB.TouchLogin(r.Context(), rq.tenant.ID, u.ID); err != nil {
		p.internal(w, rq, err)
		return
	}
	if old, err := r.Cookie(p.cookieName(SessionCookie)); err == nil {
		p.o.DB.DeleteSession(r.Context(), sessionID(old.Value))
	}
	if err := p.startSession(r.Context(), w, r, u); err != nil {
		// The user was unlinked, or its password changed, since it was
		// read (BN5).
		if errors.Is(err, store.ErrNotFound) {
			p.loginError(w, r, rq, http.StatusBadGateway, "oidc.failed")
			return
		}
		p.internal(w, rq, err)
		return
	}
	p.o.Log.Info("panel login", "tenant", rq.tenant.Slug, "user_id", u.ID, "method", "oidc")
	p.record(r, rq.tenant.ID, u.Email, store.AuditLogin, "", "oidc")
	http.Redirect(w, r, rq.base+"/", http.StatusSeeOther)
}

// oidcUser finds or creates the tenant's user of the identity. A nil user
// is a refusal with the text key.
func (p *Panel) oidcUser(ctx context.Context, cfg *store.OIDCConfig, id *oidc.Identity) (*store.User, string, error) {
	return p.findOIDCUser(ctx, cfg, id, 2)
}

// findOIDCUser is oidcUser; again is how many more looks it may take when
// another login of the identity created or linked the user meanwhile (it
// does each once, so two suffice).
func (p *Panel) findOIDCUser(ctx context.Context, cfg *store.OIDCConfig, id *oidc.Identity, again int) (*store.User, string, error) {
	db, tid := p.o.DB, cfg.TenantID
	// Found only under the configuration this login used (BP2).
	u, err := db.UserByOIDCLogin(ctx, tid, id.Subject, cfg.Issuer, cfg.ClientID)
	if err == nil {
		if !u.Enabled {
			return nil, "oidc.no_user", nil
		}
		return u, "", nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, "", err
	}
	u, err = db.UserByEmail(ctx, tid, id.Email)
	switch {
	case err == nil:
		// The address is linked to another subject: someone else at the
		// provider (or another provider) has this address now.
		if u.OIDCSubject != "" && u.OIDCSubject != id.Subject {
			return nil, "oidc.subject", nil
		}
		// Linked to this subject, yet not found by it above: another
		// login of the subject (a second tab) linked it meanwhile, and
		// a look again finds it; or the link is not of the
		// configuration this login used (BP2).
		if u.OIDCSubject != "" {
			if again > 0 {
				return p.findOIDCUser(ctx, cfg, id, again-1)
			}
			return nil, "oidc.failed", nil
		}
		if !u.Enabled {
			return nil, "oidc.no_user", nil
		}
	case errors.Is(err, store.ErrNotFound):
		if !cfg.AutoProvision {
			return nil, "oidc.no_user", nil
		}
		// No password: the user logs in with OIDC only (an owner may
		// set one).
		u, err = db.CreateUser(ctx, tid, id.Email, "", store.RoleMember)
		if errors.Is(err, store.ErrConflict) && again > 0 {
			// Another login of the address (a second tab) created
			// the user meanwhile: found as that one, not an
			// internal error (BP3).
			return p.findOIDCUser(ctx, cfg, id, again-1)
		}
		if err != nil {
			return nil, "", err
		}
		p.o.Log.Info("panel oidc user created", "tenant_id", tid, "user_id", u.ID)
	default:
		return nil, "", err
	}
	if u.OIDCSubject == "" {
		// Linked only under the configuration this login used: an owner
		// who changed the issuer or the client id meanwhile removed the
		// links, and the old issuer's subject must not come back (BP1).
		switch err := db.LinkOIDCSubject(ctx, tid, u.ID, id.Subject, cfg.Issuer, cfg.ClientID); {
		case errors.Is(err, store.ErrConflict):
			return nil, "oidc.subject", nil
		case errors.Is(err, store.ErrNotFound):
			return nil, "oidc.failed", nil
		case err != nil:
			return nil, "", err
		}
		u.OIDCSubject = id.Subject
	}
	return u, "", nil
}

// oidcForm is the data of the OIDC page.
type oidcForm struct {
	Allowed, Configured, Enabled, AutoProvision, SecretSet                      bool
	Issuer, ClientID, Scopes, EmailClaim, NameClaim, GroupsClaim, AllowedGroups string
	RedirectURI                                                                 string
}

func (p *Panel) oidcView(w http.ResponseWriter, rq *request, status int, flash, errText string, f *oidcForm) {
	ctx := rq.r.Context()
	t, err := p.o.DB.Tenant(ctx, rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if f == nil {
		f = &oidcForm{Scopes: oidc.DefaultScopes, EmailClaim: oidc.DefaultEmailClaim, NameClaim: oidc.DefaultNameClaim}
		c, err := p.o.DB.OIDCConfig(ctx, rq.tenant.ID)
		switch {
		case err == nil:
			f = &oidcForm{Enabled: c.Enabled, AutoProvision: c.AutoProvision, SecretSet: c.ClientSecret != "",
				Issuer: c.Issuer, ClientID: c.ClientID, Scopes: strings.Join(c.Scopes, " "), EmailClaim: c.EmailClaim,
				NameClaim: c.NameClaim, GroupsClaim: c.GroupsClaim, AllowedGroups: strings.Join(c.AllowedGroups, " ")}
		case !errors.Is(err, store.ErrNotFound):
			p.internal(w, rq, err)
			return
		}
	}
	f.Allowed, f.Configured = t.Settings.OIDCAllowed, p.o.OIDC != nil
	f.RedirectURI = p.redirectURI(rq)
	v := p.view(rq, "oidc")
	v.Data, v.Flash, v.Error = f, flash, errText
	p.render(w, status, "oidc", v)
}

func (p *Panel) oidcPage(w http.ResponseWriter, r *http.Request, rq *request) {
	p.oidcView(w, rq, http.StatusOK, "", "", nil)
}

// claimName checks a claim name: empty or up to 64 characters without
// spaces.
func claimName(s string) bool {
	return len(s) <= 64 && !strings.ContainsAny(s, " \t\r\n")
}

func (p *Panel) saveOIDC(w http.ResponseWriter, r *http.Request, rq *request) {
	ctx := r.Context()
	t, err := p.o.DB.Tenant(ctx, rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if !t.Settings.OIDCAllowed || p.o.OIDC == nil {
		p.fail(w, rq, http.StatusForbidden, "oidc.not_allowed")
		return
	}
	old, err := p.o.DB.OIDCConfig(ctx, rq.tenant.ID)
	if errors.Is(err, store.ErrNotFound) {
		old, err = &store.OIDCConfig{}, nil
	}
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	trim := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
	f := &oidcForm{Enabled: r.FormValue("enabled") != "", AutoProvision: r.FormValue("auto_provision") != "",
		Issuer: strings.TrimSuffix(trim("issuer"), "/"), ClientID: trim("client_id"), Scopes: trim("scopes"),
		EmailClaim: trim("email_claim"), NameClaim: trim("name_claim"), GroupsClaim: trim("groups_claim"),
		AllowedGroups: trim("allowed_groups")}
	secret := strings.TrimSpace(r.FormValue("client_secret"))
	// The stored secret goes to the provider it was given for only: the
	// token request sends it to the issuer's token endpoint, so a new
	// issuer without a new secret would get it.
	moved := secret == "" && old.ClientSecret != "" && f.Issuer != old.Issuer
	if secret == "" && !moved {
		secret = old.ClientSecret
	}
	cleared := r.FormValue("clear_secret") != ""
	if cleared {
		secret = ""
	}
	f.SecretSet = secret != "" || moved
	bad := func(key string, args ...any) {
		p.oidcView(w, rq, http.StatusBadRequest, "", text(rq.lang, key, args...), f)
	}
	switch {
	case moved && !cleared:
		bad("oidc.secret_again")
		return
	case f.Issuer != "" && p.o.OIDC.CheckIssuer(f.Issuer) != nil:
		bad("oidc.bad_issuer", p.o.OIDC.CheckIssuer(f.Issuer).Error())
		return
	case f.Enabled && (f.Issuer == "" || f.ClientID == ""):
		bad("oidc.incomplete")
		return
	case len(f.ClientID) > 256 || len(secret) > 1024 || len(f.Scopes) > 512 || len(f.AllowedGroups) > 2048:
		bad("oidc.too_long")
		return
	case !claimName(f.EmailClaim) || !claimName(f.NameClaim) || !claimName(f.GroupsClaim):
		bad("oidc.bad_claim")
		return
	case !storable(f.Issuer, f.ClientID, secret, f.Scopes, f.EmailClaim, f.NameClaim, f.GroupsClaim, f.AllowedGroups):
		// A NUL or bytes that are not UTF-8: PostgreSQL refuses them
		// (an internal error there), and no provider uses them. Each
		// value on its own: two halves of a character in two fields
		// are valid together but not apart (review AY1).
		bad("oidc.bad_text")
		return
	case f.AllowedGroups != "" && f.GroupsClaim == "":
		bad("oidc.need_groups_claim")
		return
	}
	c := &store.OIDCConfig{TenantID: rq.tenant.ID, Enabled: f.Enabled, Issuer: f.Issuer, ClientID: f.ClientID,
		ClientSecret: secret, Scopes: strings.Fields(f.Scopes), EmailClaim: f.EmailClaim, NameClaim: f.NameClaim,
		GroupsClaim: f.GroupsClaim, AllowedGroups: strings.Fields(f.AllowedGroups), AutoProvision: f.AutoProvision}
	if err := p.o.DB.SetOIDCConfigBy(ctx, c, actor(rq)); err != nil {
		p.actionFailed(w, rq, err)
		return
	}
	p.o.OIDC.Forget(rq.tenant.ID)
	// A new issuer or client removed the users' links to the old
	// subjects (store.SetOIDCConfig).
	relink := old.Issuer != c.Issuer || old.ClientID != c.ClientID
	p.o.Log.Info("panel oidc config saved", "tenant", rq.tenant.Slug, "user_id", rq.session.User.ID, "enabled", c.Enabled, "unlinked", relink)
	p.audit(rq, store.AuditOIDCChange, c.Issuer, fmt.Sprintf("enabled=%t client=%s unlinked=%t", c.Enabled, c.ClientID, relink))
	flash := text(rq.lang, "oidc.saved")
	if relink && old.Issuer != "" {
		flash += " " + text(rq.lang, "oidc.unlinked")
	}
	errText := ""
	if c.Enabled {
		// Check the provider now, so a wrong issuer shows at once.
		if err := p.o.OIDC.Discover(ctx, c); err != nil {
			errText = text(rq.lang, "oidc.discovery_failed")
		}
	}
	p.oidcView(w, rq, http.StatusOK, flash, errText, nil)
}

// storable reports whether every value is text PostgreSQL can hold.
func storable(values ...string) bool {
	for _, v := range values {
		if !store.Storable(v) {
			return false
		}
	}
	return true
}
