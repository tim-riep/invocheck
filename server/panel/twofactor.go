package panel

import (
	"errors"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/qr"
	"github.com/tim-riep/invocheck/server/store"
)

// MFACookie holds the pending login of a user whose password was right
// and whose code (TOTP or a recovery code) is awaited.
const MFACookie = "__Host-invocheck_mfa"

// ChallengeTimeout is how long a pending login waits for the code.
const ChallengeTimeout = 5 * time.Minute

// side is what the login and the account page differ in between the
// tenant panel and the admin panel.
type side struct {
	tenantID int64
	userKey  string // prefix of the login rate limit's key per user
	target   string // target of the audit entries ("admin" or "")
	view     func(rq *request, nav string) *view
	render   func(w http.ResponseWriter, status int, page string, v *view)
	internal func(w http.ResponseWriter, rq *request, err error)
	fail     func(w http.ResponseWriter, rq *request, status int, key string)
}

func (p *Panel) side(rq *request) side {
	return side{tenantID: rq.tenant.ID, userKey: rq.tenant.Slug, view: p.view, render: p.render, internal: p.internal, fail: p.fail}
}

func (a *Admin) side() side {
	return side{tenantID: store.Platform, userKey: "admin", target: "admin", view: a.view, render: a.render, internal: a.internal, fail: a.fail}
}

// challenge starts the second step of a login whose password was right:
// the pending login is recorded, its cookie set and the code asked for.
// The user's login attempts are not reset until the code is right, so a
// password does not buy new tries at the code.
func (p *Panel) challenge(w http.ResponseWriter, r *http.Request, rq *request, s side, u *store.User, csrf string, again func(int, string)) {
	value := token()
	until := p.now().Add(ChallengeTimeout)
	err := p.o.DB.StartChallenge(r.Context(), s.tenantID, u.ID, u.PasswordHash, sessionID(value), until)
	if errors.Is(err, store.ErrNotFound) {
		// The password or the second factor changed since the login
		// read them.
		p.record(r, s.tenantID, u.Email, store.AuditLoginFailed, s.target, "password")
		again(http.StatusUnauthorized, "login.failed")
		return
	}
	if err != nil {
		s.internal(w, rq, err)
		return
	}
	p.setCookie(w, MFACookie, value, until)
	p.codeView(w, rq, s, csrf, http.StatusOK, "")
}

func (p *Panel) codeView(w http.ResponseWriter, rq *request, s side, csrf string, status int, errKey string) {
	v := s.view(rq, "login")
	v.CSRF = csrf
	v.Data = map[string]string{"Code": "1"}
	if errKey != "" {
		v.Error = v.T(errKey)
	}
	s.render(w, status, "login", v)
}

// loginCode is the second step of a login: the code of the user's
// authenticator app, or one of its recovery codes.
func (p *Panel) loginCode(w http.ResponseWriter, r *http.Request, rq *request, s side) {
	c, err := r.Cookie(p.cookieName(LoginCookie))
	if err != nil || !sameToken(r.FormValue("csrf"), c.Value) {
		s.fail(w, rq, http.StatusForbidden, "error.csrf")
		return
	}
	start := func(key string) {
		p.setCookie(w, MFACookie, "", time.Time{})
		v := s.view(rq, "login")
		v.CSRF = c.Value
		v.Error = v.T(key)
		v.Data = map[string]string{"Email": ""}
		if rq.tenant != nil {
			if off, err := p.passwordOff(r.Context(), rq); err == nil && off {
				v.Data = map[string]string{"PasswordOff": "1"}
			}
		}
		s.render(w, http.StatusUnauthorized, "login", v)
	}
	// An administrator who turned the tenant's password login off while
	// the login waited for its code ends it too (review BS2).
	if rq.tenant != nil {
		off, err := p.passwordOff(r.Context(), rq)
		if err != nil {
			s.internal(w, rq, err)
			return
		}
		if off {
			p.setCookie(w, MFACookie, "", time.Time{})
			s.fail(w, rq, http.StatusForbidden, "login.password_off")
			return
		}
	}
	m, err := r.Cookie(p.cookieName(MFACookie))
	if err != nil || len(m.Value) > 100 {
		start("login.code_expired")
		return
	}
	id := sessionID(m.Value)
	u, f, err := p.o.DB.ChallengeUser(r.Context(), s.tenantID, id)
	if errors.Is(err, store.ErrNotFound) {
		start("login.code_expired")
		return
	}
	if err != nil {
		s.internal(w, rq, err)
		return
	}
	userKey := s.userKey + "\x00" + u.Email
	if !p.allowLogin(r, userKey) {
		w.Header().Set("Retry-After", "60")
		p.codeView(w, rq, s, c.Value, http.StatusTooManyRequests, "login.too_many")
		return
	}
	code := auth.NormalizeCode(r.FormValue("code"))
	how := "password+totp"
	step, ok := auth.VerifyTOTP(f.Secret, code, p.now(), f.Step)
	var hash string
	if !ok && len(code) == 10 {
		step, hash, how = 0, auth.HashRecoveryCode(code), "password+recovery code"
		ok = true
	}
	if ok {
		err = p.o.DB.PassChallenge(r.Context(), s.tenantID, u.ID, id, step, hash)
		if errors.Is(err, store.ErrNotFound) {
			ok = false
		} else if err != nil {
			s.internal(w, rq, err)
			return
		}
	}
	if !ok {
		p.record(r, s.tenantID, u.Email, store.AuditLoginFailed, s.target, "totp")
		p.codeView(w, rq, s, c.Value, http.StatusUnauthorized, "login.code_wrong")
		return
	}
	p.o.UserLimit.Reset(userKey)
	p.setCookie(w, MFACookie, "", time.Time{})
	if old, err := r.Cookie(p.cookieName(SessionCookie)); err == nil {
		p.o.DB.DeleteSession(r.Context(), sessionID(old.Value))
	}
	if err := p.startSession(r.Context(), w, r, u); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			p.record(r, s.tenantID, u.Email, store.AuditLoginFailed, s.target, "password")
			start("login.failed")
			return
		}
		s.internal(w, rq, err)
		return
	}
	p.o.Log.Info("panel login", "tenant", s.userKey, "user_id", u.ID, "second_factor", how)
	p.record(r, s.tenantID, u.Email, store.AuditLogin, s.target, how)
	http.Redirect(w, r, rq.base+"/", http.StatusSeeOther)
}

// account is what the account page shows.
type account struct {
	Password bool // the user has a password (not single sign-on only)
	// Reminders: the server mails reminders (a tenant's user, with
	// notify.*); Reminder: what the user wants (store.ReminderOff,
	// ReminderMine or ReminderUnassigned).
	Reminders bool
	Reminder  int
	TwoFactor bool
	Codes     int // recovery codes left
	// While a second factor is set up: the secret, grouped, and its
	// otpauth URI.
	Secret string
	URI    template.URL // otpauth:, which html/template would not let through
	// QR is the URI as a QR code (inline SVG); empty when it is too long.
	QR template.HTML
	// NewCodes are recovery codes, shown once.
	NewCodes []string
}

// accountPatterns are the routes a user who must set up a second factor
// may use before it has.
var accountPatterns = map[string]bool{
	"GET /panel/account": true, "POST /panel/account/totp": true, "POST /panel/account/password": true, "POST /panel/logout": true,
}

// mustSetUpTOTP reports whether the session's user must set up a second
// factor first: its tenant requires one and it has a password but none.
func mustSetUpTOTP(s *store.Session) bool {
	return s != nil && s.RequireTwoFactor && !s.User.TwoFactor && hasPassword(&s.User)
}

func hasPassword(u *store.User) bool { return strings.HasPrefix(u.PasswordHash, "$") }

func (p *Panel) accountView(w http.ResponseWriter, rq *request, s side, status int, flash, errKey string, codes []string) {
	ctx := rq.r.Context()
	u, err := p.o.DB.User(ctx, s.tenantID, rq.session.User.ID)
	if err != nil {
		s.internal(w, rq, err)
		return
	}
	f, err := p.o.DB.TwoFactorOf(ctx, s.tenantID, u.ID)
	if err != nil {
		s.internal(w, rq, err)
		return
	}
	a := account{Password: hasPassword(u), TwoFactor: f.Secret != "", Codes: len(f.Codes), NewCodes: codes}
	if rq.tenant != nil && p.notify != nil {
		a.Reminders = true
		if a.Reminder, err = p.o.DB.UserReminder(ctx, s.tenantID, u.ID); err != nil {
			s.internal(w, rq, err)
			return
		}
	}
	if f.Secret == "" && f.New != "" {
		issuer := "invocheck"
		if rq.tenant != nil {
			issuer += " " + rq.tenant.Slug
		} else {
			issuer += " admin"
		}
		uri := auth.TOTPURI(issuer, u.Email, f.New)
		a.Secret, a.URI = auth.GroupSecret(f.New), template.URL(uri)
	}
	v := s.view(rq, "account")
	v.Title = v.T("nav.account")
	if a.URI != "" {
		if c, err := qr.Encode(string(a.URI)); err == nil {
			a.QR = template.HTML(c.SVG(v.T("account.totp_qr"))) // drawn by qr, the title escaped
		}
	}
	v.Flash = flash
	if errKey == "" && rq.session.RequireTwoFactor && a.Password && !a.TwoFactor {
		errKey = "account.totp_required"
	}
	if errKey != "" {
		v.Error = v.T(errKey)
	}
	v.Data = a
	s.render(w, status, "account", v)
}

func (p *Panel) accountPage(w http.ResponseWriter, r *http.Request, rq *request, s side) {
	p.accountView(w, rq, s, http.StatusOK, "", "", nil)
}

// setReminder sets the user's own reminder: off, of its open checks
// ("on" or "mine"), or of those and the open invalid checks assigned to
// nobody ("unassigned"); a user of a tenant, with notify.*.
func (p *Panel) setReminder(w http.ResponseWriter, r *http.Request, rq *request, s side) {
	if p.notify == nil {
		s.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	level, detail, flash := store.ReminderOff, "reminder off", "account.reminder_off"
	switch r.FormValue("reminder") {
	case "on", "mine":
		level, detail, flash = store.ReminderMine, "reminder on", "account.reminder_on"
	case "unassigned":
		level, detail, flash = store.ReminderUnassigned, "reminder on with the checks assigned to nobody", "account.reminder_unassigned_on"
	}
	err := p.o.DB.SetUserReminder(r.Context(), s.tenantID, rq.session.User.ID, level)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.fail(w, rq, http.StatusForbidden, "error.logged_out")
			return
		}
		s.internal(w, rq, err)
		return
	}
	p.record(r, s.tenantID, rq.session.User.Email, store.AuditUserChange, rq.session.User.Email, detail)
	p.accountView(w, rq, s, http.StatusOK, text(rq.lang, flash), "", nil)
}

// changePassword sets the user's own password after checking the
// current one; the user's other sessions end.
func (p *Panel) changePassword(w http.ResponseWriter, r *http.Request, rq *request, s side) {
	ctx := r.Context()
	u, err := p.o.DB.User(ctx, s.tenantID, rq.session.User.ID)
	if err != nil {
		s.internal(w, rq, err)
		return
	}
	if !hasPassword(u) {
		p.accountView(w, rq, s, http.StatusBadRequest, "", "account.no_password", nil)
		return
	}
	userKey := s.userKey + "\x00" + u.Email
	if !p.allowLogin(r, userKey) {
		w.Header().Set("Retry-After", "60")
		p.accountView(w, rq, s, http.StatusTooManyRequests, "", "login.too_many", nil)
		return
	}
	ok, _, err := auth.VerifyPassword(r.FormValue("current"), u.PasswordHash, p.o.Password)
	if err != nil && !errors.Is(err, auth.ErrBadHash) {
		s.internal(w, rq, err)
		return
	}
	if !ok {
		p.record(r, s.tenantID, u.Email, store.AuditUserChange, s.target, "password change refused")
		p.accountView(w, rq, s, http.StatusBadRequest, "", "account.wrong_password", nil)
		return
	}
	pw := r.FormValue("new")
	if len(pw) < MinPassword {
		p.accountView(w, rq, s, http.StatusBadRequest, "", "users.short_password", nil)
		return
	}
	if pw != r.FormValue("confirm") {
		p.accountView(w, rq, s, http.StatusBadRequest, "", "account.mismatch", nil)
		return
	}
	err = p.o.DB.ResetPasswordBy(ctx, s.tenantID, u.ID, auth.HashPassword(pw, p.o.Password), actor(rq))
	if err != nil {
		if errors.Is(err, store.ErrActorGone) {
			s.fail(w, rq, http.StatusForbidden, "error.logged_out")
			return
		}
		s.internal(w, rq, err)
		return
	}
	p.o.UserLimit.Reset(userKey)
	p.record(r, s.tenantID, u.Email, store.AuditUserChange, u.Email, "own password")
	p.accountView(w, rq, s, http.StatusOK, text(rq.lang, "account.password_changed"), "", nil)
}

// twoFactor sets the user's own second factor up, confirms it, makes new
// recovery codes or turns it off (action).
func (p *Panel) twoFactor(w http.ResponseWriter, r *http.Request, rq *request, s side) {
	ctx := r.Context()
	u, err := p.o.DB.User(ctx, s.tenantID, rq.session.User.ID)
	if err != nil {
		s.internal(w, rq, err)
		return
	}
	if !hasPassword(u) {
		p.accountView(w, rq, s, http.StatusBadRequest, "", "account.no_password", nil)
		return
	}
	f, err := p.o.DB.TwoFactorOf(ctx, s.tenantID, u.ID)
	if err != nil {
		s.internal(w, rq, err)
		return
	}
	userKey := s.userKey + "\x00" + u.Email
	// verify checks a code of the active or the new secret, charged to
	// the user's login attempts.
	verify := func(secret string) (int64, bool) {
		if !p.allowLogin(r, userKey) {
			return 0, false
		}
		return auth.VerifyTOTP(secret, r.FormValue("code"), p.now(), f.Step)
	}
	switch r.FormValue("action") {
	case "start":
		if f.Secret != "" {
			p.accountView(w, rq, s, http.StatusOK, "", "", nil)
			return
		}
		if err := p.o.DB.SetTOTPNew(ctx, s.tenantID, u.ID, auth.NewTOTPSecret()); err != nil {
			s.internal(w, rq, err)
			return
		}
		p.accountView(w, rq, s, http.StatusOK, "", "", nil)
	case "confirm":
		if f.Secret != "" || f.New == "" {
			p.accountView(w, rq, s, http.StatusOK, "", "", nil)
			return
		}
		step, ok := verify(f.New)
		if !ok {
			p.accountView(w, rq, s, http.StatusBadRequest, "", "login.code_wrong", nil)
			return
		}
		codes, hashes := auth.NewRecoveryCodes()
		err := p.o.DB.EnableTOTP(ctx, s.tenantID, u.ID, f.New, step, hashes, rq.session.ID)
		if errors.Is(err, store.ErrNotFound) {
			p.accountView(w, rq, s, http.StatusConflict, "", "account.changed", nil)
			return
		}
		if err != nil {
			s.internal(w, rq, err)
			return
		}
		p.o.UserLimit.Reset(userKey)
		p.record(r, s.tenantID, u.Email, store.AuditUserChange, u.Email, "two-factor on")
		p.accountView(w, rq, s, http.StatusOK, text(rq.lang, "account.totp_on"), "", codes)
	case "codes", "disable":
		if f.Secret == "" {
			p.accountView(w, rq, s, http.StatusOK, "", "", nil)
			return
		}
		step, ok := verify(f.Secret)
		if ok {
			if err := p.o.DB.UseTOTPStep(ctx, s.tenantID, u.ID, step); errors.Is(err, store.ErrNotFound) {
				ok = false
			} else if err != nil {
				s.internal(w, rq, err)
				return
			}
		}
		if !ok {
			p.accountView(w, rq, s, http.StatusBadRequest, "", "login.code_wrong", nil)
			return
		}
		p.o.UserLimit.Reset(userKey)
		if r.FormValue("action") == "disable" && rq.session.RequireTwoFactor {
			p.accountView(w, rq, s, http.StatusBadRequest, "", "account.totp_required", nil)
			return
		}
		if r.FormValue("action") == "disable" {
			if err := p.o.DB.DisableTOTP(ctx, s.tenantID, u.ID); err != nil {
				s.internal(w, rq, err)
				return
			}
			p.record(r, s.tenantID, u.Email, store.AuditUserChange, u.Email, "two-factor off")
			p.accountView(w, rq, s, http.StatusOK, text(rq.lang, "account.totp_off"), "", nil)
			return
		}
		codes, hashes := auth.NewRecoveryCodes()
		if err := p.o.DB.SetRecoveryCodes(ctx, s.tenantID, u.ID, hashes); err != nil {
			s.internal(w, rq, err)
			return
		}
		p.record(r, s.tenantID, u.Email, store.AuditUserChange, u.Email, "new recovery codes")
		p.accountView(w, rq, s, http.StatusOK, text(rq.lang, "account.codes_new"), "", codes)
	default:
		s.fail(w, rq, http.StatusNotFound, "error.not_found")
	}
}
