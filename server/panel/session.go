package panel

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
)

// Cookie names: with the __Host- prefix the browser only takes the
// cookie from a secure origin, for the whole host, without Domain.
const (
	SessionCookie = "__Host-invocheck_session"
	LoginCookie   = "__Host-invocheck_login"
)

func (p *Panel) cookieName(name string) string {
	if p.o.InsecureCookies {
		return strings.TrimPrefix(name, "__Host-")
	}
	return name
}

func (p *Panel) setCookie(w http.ResponseWriter, name, value string, expires time.Time) {
	c := &http.Cookie{
		Name: p.cookieName(name), Value: value, Path: "/",
		Secure: !p.o.InsecureCookies, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	}
	if value == "" {
		c.MaxAge = -1
	} else if !expires.IsZero() {
		c.Expires = expires
	}
	http.SetCookie(w, c)
}

// token returns 32 random bytes, base64url.
func token() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// sessionID is the stored id of a cookie value: its SHA-256, so that a
// copy of the database does not hold usable sessions.
func sessionID(value string) string {
	h := sha256.Sum256([]byte(value))
	return hex.EncodeToString(h[:])
}

func (p *Panel) now() time.Time { return p.o.DB.Now() }

// session returns the valid session of the request for the tenant
// (store.Platform: the admin panel), or nil. A session of another tenant,
// of a disabled user, or past its idle or absolute timeout is no session.
// An error means the session could not be read (the database is out of
// reach): the request is answered 503, not as one logged out (BA2).
func (p *Panel) session(r *http.Request, tenantID int64) (*store.Session, error) {
	c, err := r.Cookie(p.cookieName(SessionCookie))
	if err != nil || c.Value == "" || len(c.Value) > 100 {
		return nil, nil
	}
	s, err := p.o.DB.SessionByID(r.Context(), sessionID(c.Value))
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		if r.Context().Err() == nil {
			p.o.Log.Error("panel session", "error", err.Error())
		}
		return nil, err
	}
	now := p.now()
	switch {
	case s.TenantID != tenantID || s.User.TenantID != tenantID, !s.User.Enabled:
		return nil, nil
	case !now.Before(s.ExpiresAt), now.Sub(s.LastSeenAt) > IdleTimeout:
		p.o.DB.DeleteSession(r.Context(), s.ID)
		return nil, nil
	}
	if now.Sub(s.LastSeenAt) > time.Minute {
		if err := p.o.DB.TouchSession(r.Context(), s.ID); err != nil {
			p.o.Log.Error("panel session touch", "error", err.Error())
		}
	}
	return s, nil
}

// unavailable answers a request whose session could not be read: 503
// with Retry-After, so a form sent is not taken for one of a user logged
// out, nor a page sent to the login, while the database fails over.
func unavailable(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
}

// startSession creates a session of u and sets its cookie.
func (p *Panel) startSession(ctx context.Context, w http.ResponseWriter, r *http.Request, u *store.User) error {
	value := token()
	s := &store.Session{ID: sessionID(value), TenantID: u.TenantID, CSRFToken: token(),
		ExpiresAt: p.now().Add(AbsoluteTimeout), User: *u}
	if err := p.o.DB.CreateSession(ctx, s, clientIP(r), r.UserAgent()); err != nil {
		return err
	}
	p.setCookie(w, SessionCookie, value, s.ExpiresAt)
	return nil
}

// loginToken returns the token of the login form: the value of the login
// cookie (double submit, the form has no session yet), set if missing.
func (p *Panel) loginToken(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(p.cookieName(LoginCookie)); err == nil && len(c.Value) == 43 {
		return c.Value
	}
	v := token()
	p.setCookie(w, LoginCookie, v, time.Time{})
	return v
}

func (p *Panel) loginPage(w http.ResponseWriter, r *http.Request, rq *request) {
	if rq.session != nil {
		http.Redirect(w, r, rq.base+"/", http.StatusSeeOther)
		return
	}
	p.loginView(w, r, rq, http.StatusOK, "", r.URL.Query().Get("email"))
}

// loginView renders the login page with the error of errKey (if not
// empty): the password form unless an administrator turned it off, and
// the OIDC button if the tenant's OIDC login is on.
func (p *Panel) loginView(w http.ResponseWriter, r *http.Request, rq *request, status int, errKey, email string) {
	v := p.view(rq, "login")
	v.CSRF = p.loginToken(w, r)
	data := map[string]string{"Email": email}
	off, err := p.passwordOff(r.Context(), rq)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	cfg, err := p.oidcLogin(r.Context(), rq.tenant.ID)
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if cfg != nil {
		data["OIDC"] = rq.base + "/oidc/start"
		if email != "" {
			data["OIDC"] += "?" + url.Values{"email": {email}}.Encode()
		}
	}
	if off {
		data["PasswordOff"] = "1"
		if cfg == nil {
			v.Error = v.T("login.password_off")
		}
	}
	if errKey != "" {
		v.Error = v.T(errKey)
	}
	v.Data = data
	p.render(w, status, "login", v)
}

func (p *Panel) login(w http.ResponseWriter, r *http.Request, rq *request) {
	c, err := r.Cookie(p.cookieName(LoginCookie))
	if err != nil || !sameToken(r.FormValue("csrf"), c.Value) {
		p.fail(w, rq, http.StatusForbidden, "error.csrf")
		return
	}
	if off, err := p.passwordOff(r.Context(), rq); err != nil || off {
		if err != nil {
			p.internal(w, rq, err)
			return
		}
		p.fail(w, rq, http.StatusForbidden, "login.password_off")
		return
	}
	email := loginEmail(r)
	again := func(status int, key string) {
		v := p.view(rq, "login")
		v.CSRF = c.Value
		v.Error = v.T(key)
		v.Data = map[string]string{"Email": email}
		p.render(w, status, "login", v)
	}
	userKey := rq.tenant.Slug + "\x00" + email
	if !p.allowLogin(r, userKey) {
		w.Header().Set("Retry-After", "60")
		again(http.StatusTooManyRequests, "login.too_many")
		return
	}
	u, err := auth.PasswordLogin(r.Context(), p.o.DB, rq.tenant.ID, email, r.FormValue("password"), p.o.Password)
	if errors.Is(err, auth.ErrBadCredentials) {
		p.record(r, rq.tenant.ID, email, store.AuditLoginFailed, "", "password")
		again(http.StatusUnauthorized, "login.failed")
		return
	}
	if err != nil {
		p.internal(w, rq, err)
		return
	}
	if u.TwoFactor {
		p.challenge(w, r, rq, p.side(rq), u, c.Value, again)
		return
	}
	p.o.UserLimit.Reset(userKey)
	// A session the browser had before is ended: a new login gets a
	// new id (no fixation).
	if old, err := r.Cookie(p.cookieName(SessionCookie)); err == nil {
		p.o.DB.DeleteSession(r.Context(), sessionID(old.Value))
	}
	if err := p.startSession(r.Context(), w, r, u); err != nil {
		// The password changed since it was verified (BN5).
		if errors.Is(err, store.ErrNotFound) {
			p.record(r, rq.tenant.ID, email, store.AuditLoginFailed, "", "password")
			again(http.StatusUnauthorized, "login.failed")
			return
		}
		p.internal(w, rq, err)
		return
	}
	p.o.Log.Info("panel login", "tenant", rq.tenant.Slug, "user_id", u.ID)
	p.record(r, rq.tenant.ID, u.Email, store.AuditLogin, "", "password")
	http.Redirect(w, r, rq.base+"/", http.StatusSeeOther)
}

// MaxEmail is the longest e-mail address a user can have.
const MaxEmail = store.MaxEmail

// loginEmail is the normalised e-mail address of a login form; a longer
// one than MaxEmail, which no user has, is "" (a failed login).
func loginEmail(r *http.Request) string {
	email := store.NormalizeEmail(r.FormValue("email"))
	if len(email) > MaxEmail {
		return ""
	}
	return email
}

// allowLogin charges a password login to the client's address and, if
// the address has attempts left, to userKey: neither a user nor an
// address can be tried faster than its limit. The user's bucket is not
// touched for an attempt refused by the address's limit, so a client
// over its limit makes no new buckets (and none of up to the body's size
// with long addresses) and does not use up the attempts of other users.
func (p *Panel) allowLogin(r *http.Request, userKey string) bool {
	if !p.o.IPLimit.Allow(httpx.LimitKey(clientIP(r))) {
		return false
	}
	return p.o.UserLimit.Allow(userKey)
}

// passwordOff reports whether an administrator turned the tenant's
// password login off.
func (p *Panel) passwordOff(ctx context.Context, rq *request) (bool, error) {
	t, err := p.o.DB.Tenant(ctx, rq.tenant.ID)
	if err != nil {
		return false, err
	}
	return t.Settings.PasswordLoginOff, nil
}

func (p *Panel) logout(w http.ResponseWriter, r *http.Request, rq *request) {
	if err := p.o.DB.DeleteSession(r.Context(), rq.session.ID); err != nil {
		p.internal(w, rq, err)
		return
	}
	p.audit(rq, store.AuditLogout, "", "")
	p.setCookie(w, SessionCookie, "", time.Time{})
	http.Redirect(w, r, rq.base+"/login", http.StatusSeeOther)
}

// SessionID is the stored id of the session cookie's value.
func SessionID(value string) string { return sessionID(value) }

// Sweep removes the sessions past their timeouts, and the entries of the
// audit log past Options.AuditRetention, every interval until ctx is done.
func (p *Panel) Sweep(ctx context.Context, interval time.Duration) {
	// At the end another gateway takes the sweep at its next tick.
	defer func() {
		rctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		p.o.DB.ReleaseLease(rctx, "panel.sweep", store.ProcessHolder())
	}()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			// Of several gateways on one database, one purges (H6).
			if lead, err := p.o.DB.Lead(ctx, "panel.sweep", 3*interval); err != nil || !lead {
				if err != nil && ctx.Err() == nil {
					p.o.Log.Error("leader lease of the panel sweep", "error", err.Error())
				}
				continue
			}
			if _, err := p.o.DB.PurgeSessions(ctx, p.now().Add(-IdleTimeout)); err != nil && ctx.Err() == nil {
				p.o.Log.Error("purging sessions", "error", err.Error())
			}
			// Shared rate counters (H4) of windows over an hour ago.
			if _, err := p.o.DB.PurgeRateCounters(ctx, p.now().Add(-time.Hour)); err != nil && ctx.Err() == nil {
				p.o.Log.Error("purging the rate counters", "error", err.Error())
			}
			if p.o.AuditRetention > 0 {
				if _, err := p.o.DB.PurgeAudit(ctx, p.now().Add(-p.o.AuditRetention)); err != nil && ctx.Err() == nil {
					p.o.Log.Error("purging the audit log", "error", err.Error())
				}
			}
		}
	}
}
