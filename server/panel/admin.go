package panel

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"maps"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/measure"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// Status is what the admin panel's status page shows about the server.
type Status struct {
	Role string
	// QueueDepth jobs wait in a queue of QueueCap places.
	QueueDepth, QueueCap int
	// InFlight checks run in Slots places of the local worker.
	InFlight, Slots int
	// Workers describes the remote workers ("" none: local only).
	Workers string
}

// AdminOptions configure the admin panel.
type AdminOptions struct {
	// Status reports the server's state (nil: not shown).
	Status func(ctx context.Context) Status
	// Providers are the storage providers an administrator may choose
	// for a tenant's archive.
	Providers []string
	// Address returns where a tenant's panel and API are, for display
	// (nil: not shown).
	Address func(slug string) string
	// Stats answers the statistics page (nil: not shown); see SetStats.
	Stats measure.Source
}

// Admin serves the platform administrators' panel: tenants, their
// addressing and auth settings, domain mappings and the server's state.
// It is served at /admin/ (path mode) or on admin.{base domain}.
type Admin struct {
	p     *Panel
	o     AdminOptions
	pages map[string]*template.Template
	mux   *http.ServeMux
	// outbox is the measurement outbox of this process (nil: none).
	outbox OutboxStatus
	// patterns are the routes of the pages, for Routes.
	patterns []string
	// workers is the worker pool of a gateway (nil: none).
	workers WorkersStatus
}

// Routes returns the patterns of the admin panel's pages ("GET
// /tenants/{slug}"), without the static files and the fallback.
func (a *Admin) Routes() []string { return append([]string(nil), a.patterns...) }

// DefaultProviders are the storage providers of the admin panel.
var DefaultProviders = []string{"fs", "sftp", "s3"}

// Admin returns the admin panel, sharing the panel's store, cookies and
// login limits. The handler expects the path below the admin prefix and
// the prefix in tenancy.Base.
func (p *Panel) Admin(o AdminOptions) *Admin {
	if o.Providers == nil && p.o.Retention != nil {
		o.Providers = p.o.Retention.Providers()
	}
	if o.Providers == nil {
		o.Providers = DefaultProviders
	}
	a := &Admin{p: p, o: o, pages: parseAdminPages()}
	a.routes()
	return a
}

func parseAdminPages() map[string]*template.Template {
	names, err := fs.Glob(assets, "templates/admin/*.html")
	if err != nil {
		panic(err)
	}
	// The login and error pages are the tenant panel's, in the admin
	// layout.
	names = append(names, "templates/login.html", "templates/error.html", "templates/account.html")
	pages := map[string]*template.Template{}
	for _, n := range names {
		name := strings.TrimSuffix(n[strings.LastIndex(n, "/")+1:], ".html")
		if name == "layout" {
			continue
		}
		pages[name] = template.Must(template.New(name).Funcs(funcs).ParseFS(assets, "templates/admin/layout.html", "templates/_usage.html", "templates/_stats.html", "templates/_audit.html", n))
	}
	return pages
}

// ServeHTTP implements http.Handler.
func (a *Admin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", panelCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	a.mux.ServeHTTP(w, r)
}

func (a *Admin) routes() {
	m := http.NewServeMux()
	handle := func(pattern string, need role, fn func(http.ResponseWriter, *http.Request, *request)) {
		m.Handle(pattern, a.wrap(need, fn))
		a.patterns = append(a.patterns, pattern)
	}
	static, _ := fs.Sub(assets, "static")
	m.Handle("GET /static/", http.StripPrefix("/static/", staticHandler(http.FileServerFS(static))))
	handle("GET /login", anyone, a.loginPage)
	handle("POST /login", anyone, a.login)
	handle("POST /login/code", anyone, func(w http.ResponseWriter, r *http.Request, rq *request) { a.p.loginCode(w, r, rq, a.side()) })
	handle("POST /logout", owner, a.logout)
	handle("GET /account", owner, func(w http.ResponseWriter, r *http.Request, rq *request) { a.p.accountPage(w, r, rq, a.side()) })
	handle("POST /account/password", owner, func(w http.ResponseWriter, r *http.Request, rq *request) { a.p.changePassword(w, r, rq, a.side()) })
	handle("POST /account/totp", owner, func(w http.ResponseWriter, r *http.Request, rq *request) { a.p.twoFactor(w, r, rq, a.side()) })
	handle("GET /{$}", owner, a.statusPage)
	handle("GET /tenants", owner, a.tenantsPage)
	handle("POST /tenants", owner, a.createTenant)
	handle("GET /tenants/{slug}", owner, a.tenantPage)
	handle("POST /tenants/{slug}", owner, a.saveTenant)
	handle("POST /tenants/{slug}/owners", owner, a.createOwner)
	handle("POST /tenants/{slug}/export", owner, a.exportTenant)
	handle("POST /tenants/{slug}/delete", owner, a.deleteTenant)
	handle("POST /tenants/{slug}/{action}", owner, a.tenantAction)
	handle("GET /stats", owner, a.statsPage)
	handle("GET /measurement", owner, a.measurementPage)
	handle("GET /workers", owner, a.workersPage)
	handle("GET /usage", owner, a.usagePage)
	handle("POST /usage/recount", owner, a.recount)
	handle("GET /domains", owner, a.domainsPage)
	handle("POST /domains", owner, a.addDomain)
	handle("POST /domains/{domain}/delete", owner, a.deleteDomain)
	handle("GET /audit", owner, a.auditPage)
	m.Handle("/", a.wrap(anyone, func(w http.ResponseWriter, r *http.Request, rq *request) {
		a.fail(w, rq, http.StatusNotFound, "error.not_found")
	}))
	a.mux = m
}

// wrap resolves the session of a platform administrator and the
// language; every route but the login needs the session (role owner
// stands for "administrator" here), and every state-changing request the
// CSRF token.
func (a *Admin) wrap(need role, fn func(http.ResponseWriter, *http.Request, *request)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rq := &request{r: r, base: tenancy.Base(r.Context())}
		var err error
		rq.session, err = a.p.session(r, store.Platform)
		if rq.session != nil && rq.session.User.Role != store.RoleAdmin {
			rq.session = nil
		}
		rq.lang = language(r.Header.Get("Accept-Language"), "")
		if err != nil {
			if a.p.clientGone(w, r, err) {
				return
			}
			unavailable(w)
			a.fail(w, rq, http.StatusServiceUnavailable, "error.unavailable")
			return
		}
		if need >= member && rq.session == nil {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				http.Redirect(w, r, rq.base+"/login", http.StatusSeeOther)
				return
			}
			a.fail(w, rq, http.StatusForbidden, "error.logged_out")
			return
		}
		if need < member {
			capAnonymous(w, r)
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && need >= member {
			if !sameToken(r.FormValue("csrf"), rq.session.CSRFToken) {
				a.fail(w, rq, http.StatusForbidden, "error.csrf")
				return
			}
		}
		fn(w, r, rq)
	})
}

func (a *Admin) view(rq *request, nav string) *view {
	v := &view{Lang: rq.lang, Base: rq.base, User: rq.user(), Nav: nav}
	if rq.session != nil {
		v.CSRF = rq.session.CSRFToken
	}
	v.Title = v.T("admin.nav." + nav)
	return v
}

func (a *Admin) render(w http.ResponseWriter, status int, page string, v *view) {
	var b bytes.Buffer
	if err := a.pages[page].ExecuteTemplate(&b, "layout", v); err != nil {
		a.p.o.Log.Error("admin template", "page", page, "error", err.Error())
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(b.Bytes())
}

func (a *Admin) fail(w http.ResponseWriter, rq *request, status int, key string) {
	v := a.view(rq, "error")
	v.Error = v.T(key)
	a.render(w, status, "error", v)
}

func (a *Admin) internal(w http.ResponseWriter, rq *request, err error) {
	if a.p.clientGone(w, rq.r, err) {
		return
	}
	a.p.o.Log.Error("admin panel", "path", rq.r.URL.Path, "error", err.Error())
	a.fail(w, rq, http.StatusInternalServerError, "error.internal")
}

func (a *Admin) notFoundOr(w http.ResponseWriter, rq *request, err error) {
	if errors.Is(err, store.ErrNotFound) {
		a.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	a.internal(w, rq, err)
}

func (a *Admin) loginPage(w http.ResponseWriter, r *http.Request, rq *request) {
	if rq.session != nil {
		http.Redirect(w, r, rq.base+"/", http.StatusSeeOther)
		return
	}
	v := a.view(rq, "login")
	v.CSRF = a.p.loginToken(w, r)
	v.Data = map[string]string{"Email": ""}
	a.render(w, http.StatusOK, "login", v)
}

func (a *Admin) login(w http.ResponseWriter, r *http.Request, rq *request) {
	p := a.p
	c, err := r.Cookie(p.cookieName(LoginCookie))
	if err != nil || !sameToken(r.FormValue("csrf"), c.Value) {
		a.fail(w, rq, http.StatusForbidden, "error.csrf")
		return
	}
	email := loginEmail(r)
	again := func(status int, key string) {
		v := a.view(rq, "login")
		v.CSRF = c.Value
		v.Error = v.T(key)
		v.Data = map[string]string{"Email": email}
		a.render(w, status, "login", v)
	}
	// "admin" is reserved, so no tenant shares these buckets.
	userKey := "admin\x00" + email
	if !p.allowLogin(r, userKey) {
		w.Header().Set("Retry-After", "60")
		again(http.StatusTooManyRequests, "login.too_many")
		return
	}
	u, err := auth.PasswordLogin(r.Context(), p.o.DB, store.Platform, email, r.FormValue("password"), p.o.Password)
	if errors.Is(err, auth.ErrBadCredentials) || (err == nil && u.Role != store.RoleAdmin) {
		p.record(r, store.Platform, email, store.AuditLoginFailed, "admin", "password")
		again(http.StatusUnauthorized, "login.failed")
		return
	}
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	if u.TwoFactor {
		p.challenge(w, r, rq, a.side(), u, c.Value, again)
		return
	}
	p.o.UserLimit.Reset(userKey)
	if old, err := r.Cookie(p.cookieName(SessionCookie)); err == nil {
		p.o.DB.DeleteSession(r.Context(), sessionID(old.Value))
	}
	if err := p.startSession(r.Context(), w, r, u); err != nil {
		// The password changed since it was verified (BN5).
		if errors.Is(err, store.ErrNotFound) {
			p.record(r, store.Platform, email, store.AuditLoginFailed, "admin", "password")
			again(http.StatusUnauthorized, "login.failed")
			return
		}
		a.internal(w, rq, err)
		return
	}
	p.o.Log.Info("admin login", "user_id", u.ID)
	p.record(r, store.Platform, u.Email, store.AuditLogin, "admin", "password")
	http.Redirect(w, r, rq.base+"/", http.StatusSeeOther)
}

func (a *Admin) logout(w http.ResponseWriter, r *http.Request, rq *request) {
	if err := a.p.o.DB.DeleteSession(r.Context(), rq.session.ID); err != nil {
		a.internal(w, rq, err)
		return
	}
	a.audit(rq, store.Platform, store.AuditLogout, "admin", "")
	a.p.setCookie(w, SessionCookie, "", time.Time{})
	http.Redirect(w, r, rq.base+"/login", http.StatusSeeOther)
}

func (a *Admin) statusPage(w http.ResponseWriter, r *http.Request, rq *request) {
	ts, err := a.p.o.DB.Tenants(r.Context())
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	enabled := 0
	for _, t := range ts {
		if t.Enabled {
			enabled++
		}
	}
	v := a.view(rq, "status")
	leases, err := a.p.o.DB.Leases(r.Context())
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	data := map[string]any{"Tenants": len(ts), "Enabled": enabled, "HasStatus": a.o.Status != nil,
		"Driver": a.p.o.DB.Driver(), "Leases": leases, "Holder": store.ProcessHolder()}
	if a.o.Status != nil {
		data["Status"] = a.o.Status(r.Context())
	}
	v.Data = data
	a.render(w, http.StatusOK, "status", v)
}

func (a *Admin) tenantsView(w http.ResponseWriter, rq *request, status int, flash, errText string, form map[string]string) {
	ts, err := a.p.o.DB.Tenants(rq.r.Context())
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	v := a.view(rq, "tenants")
	v.Flash, v.Error = flash, errText
	if form == nil {
		form = map[string]string{}
	}
	v.Data = map[string]any{"Tenants": ts, "Form": form}
	a.render(w, status, "tenants", v)
}

func (a *Admin) tenantsPage(w http.ResponseWriter, r *http.Request, rq *request) {
	a.tenantsView(w, rq, http.StatusOK, "", "", nil)
}

func (a *Admin) createTenant(w http.ResponseWriter, r *http.Request, rq *request) {
	slug := strings.TrimSpace(r.FormValue("slug"))
	name := strings.TrimSpace(r.FormValue("name"))
	form := map[string]string{"Slug": slug, "Name": name}
	if err := config.ValidSlug(slug); err != nil {
		key := "admin.bad_slug"
		if strings.Contains(err.Error(), "reserved") {
			key = "admin.reserved_slug"
		}
		a.tenantsView(w, rq, http.StatusBadRequest, "", text(rq.lang, key), form)
		return
	}
	if len(name) > 100 || !store.Storable(name) {
		a.tenantsView(w, rq, http.StatusBadRequest, "", text(rq.lang, "admin.bad_name"), form)
		return
	}
	t, err := a.p.o.DB.CreateTenant(r.Context(), slug, name)
	if errors.Is(err, store.ErrConflict) {
		a.tenantsView(w, rq, http.StatusConflict, "", text(rq.lang, "admin.slug_taken"), form)
		return
	}
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	a.p.o.Log.Info("admin tenant created", "tenant", t.Slug, "user_id", rq.session.User.ID)
	a.audit(rq, t.ID, store.AuditTenantCreate, t.Slug, "")
	http.Redirect(w, r, rq.base+"/tenants/"+t.Slug, http.StatusSeeOther)
}

// tenantForm is the edit form of a tenant as entered.
type tenantForm struct {
	Name, TTLMax, Retention, Provider   string
	Enabled, PasswordLogin, OIDCAllowed bool
	// The tenant's limits as entered; "" is no limit.
	Concurrent, PerMinute, MaxUpload, DailyQuota string
}

// limitsForm writes the limits into the form.
func limitsForm(f *tenantForm, l store.Limits) {
	num := func(n int) string {
		if n <= 0 {
			return ""
		}
		return strconv.Itoa(n)
	}
	f.Concurrent, f.PerMinute, f.DailyQuota = num(l.Concurrent), num(l.PerMinute), num(l.DailyQuota)
	f.MaxUpload = ""
	if l.MaxUpload > 0 {
		f.MaxUpload = config.Size(l.MaxUpload).String()
	}
}

// defaultsText describes the server's default limits ("" if none).
func defaultsText(lang string, d store.Limits) string {
	var parts []string
	add := func(key string, v string) { parts = append(parts, text(lang, key)+": "+v) }
	if d.Concurrent > 0 {
		add("limits.concurrent", strconv.Itoa(d.Concurrent))
	}
	if d.PerMinute > 0 {
		add("limits.per_minute", strconv.Itoa(d.PerMinute))
	}
	if d.MaxUpload > 0 {
		add("limits.max_upload", config.Size(d.MaxUpload).String())
	}
	if d.DailyQuota > 0 {
		add("limits.daily_quota", strconv.Itoa(d.DailyQuota))
	}
	return strings.Join(parts, " · ")
}

// parseLimits reads the limits of the form; key is the message of the
// first bad field.
func parseLimits(f tenantForm) (l store.Limits, key string) {
	num := func(s string, max int) (int, bool) {
		if s == "" {
			return 0, true
		}
		n, err := strconv.Atoi(s)
		return n, err == nil && n >= 0 && n <= max
	}
	var ok bool
	if l.Concurrent, ok = num(f.Concurrent, 10000); !ok {
		return l, "admin.bad_concurrent"
	}
	if l.PerMinute, ok = num(f.PerMinute, 1000000); !ok {
		return l, "admin.bad_per_minute"
	}
	if l.DailyQuota, ok = num(f.DailyQuota, 1000000000); !ok {
		return l, "admin.bad_daily_quota"
	}
	if f.MaxUpload != "" {
		var s config.Size
		// 0 is no limit, as empty (and as in tenant set-limits and
		// tenant_limits).
		if err := s.UnmarshalText([]byte(f.MaxUpload)); err != nil || (s != 0 && s < 1024) {
			return l, "admin.bad_max_upload"
		}
		l.MaxUpload = int64(s)
	}
	return l, ""
}

// formOf is the form of the tenant as stored. A cap set while
// buffer.max_ttl was longer is shown as it applies (buffer.max_ttl caps
// it), so saving the form unchanged, say to disable the tenant, is not
// refused as too long.
func (a *Admin) formOf(t *store.Tenant) tenantForm {
	f := tenantForm{Name: t.Name, Provider: t.BlobProvider, Enabled: t.Enabled,
		PasswordLogin: !t.Settings.PasswordLoginOff, OIDCAllowed: t.Settings.OIDCAllowed}
	if d := t.Settings.BufferTTLMax; d > 0 {
		if m := a.p.o.BufferMaxTTL; m > 0 && d > m {
			d = m
		}
		f.TTLMax = formatTTL(d)
	}
	if t.RetentionDays > 0 {
		f.Retention = strconv.Itoa(t.RetentionDays)
	}
	limitsForm(&f, t.Settings.Limits)
	return f
}

func (a *Admin) tenantView(w http.ResponseWriter, rq *request, status int, t *store.Tenant, f tenantForm, flash, errText string) {
	a.tenantViewSecret(w, rq, status, t, f, flash, errText, "")
}

func (a *Admin) tenantViewSecret(w http.ResponseWriter, rq *request, status int, t *store.Tenant, f tenantForm, flash, errText, secret string) {
	ctx := rq.r.Context()
	counts, err := a.p.o.DB.JobCounts(ctx, t.ID)
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	// The page counts the jobs by state; JobCounts also holds the done
	// ones by verdict ("verdict:valid"), which are no state.
	maps.DeleteFunc(counts, func(k string, _ int) bool { return strings.HasPrefix(k, "verdict:") })
	users, err := a.p.o.DB.Users(ctx, t.ID)
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	all, err := a.p.o.DB.TenantDomains(ctx)
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	var domains []string
	for _, m := range all {
		if m.TenantID == t.ID {
			domains = append(domains, m.Domain)
		}
	}
	// The OIDC login as the owners set it up (the issuer only; the
	// client secret never leaves the tenant's page).
	oidcState := "admin.oidc_none"
	if oc, err := a.p.o.DB.OIDCConfig(ctx, t.ID); err == nil && oc.Issuer != "" {
		oidcState = "admin.oidc_off"
		if oc.Enabled {
			oidcState = "admin.oidc_on"
		}
		oidcState = text(rq.lang, oidcState) + " · " + oc.Issuer
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		a.internal(w, rq, err)
		return
	} else {
		oidcState = text(rq.lang, oidcState)
	}
	buffered := 0
	for _, n := range counts {
		buffered += n
	}
	v := a.view(rq, "tenant")
	v.Title = v.T("admin.nav.tenant", t.Slug)
	v.Flash, v.Error, v.Secret = flash, errText, secret
	address := ""
	if a.o.Address != nil {
		address = a.o.Address(t.Slug)
	}
	kinds := map[string]string{}
	if a.p.o.Retention != nil {
		for _, n := range a.o.Providers {
			kinds[n] = a.p.o.Retention.ProviderKind(n)
		}
	}
	usage, err := a.p.usage(ctx, t.ID)
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	v.Data = map[string]any{
		"Tenant": t, "Address": address, "Form": f, "Providers": a.o.Providers, "ProviderKinds": kinds, "MaxTTL": formatTTL(a.p.o.BufferMaxTTL),
		"Counts": counts, "Buffered": buffered, "Users": len(users), "Domains": domains,
		"OIDC": oidcState, "Usage": usage, "LimitDefaults": defaultsText(rq.lang, a.p.o.Limits.Defaults()),
	}
	a.render(w, status, "tenant", v)
}

func (a *Admin) tenant(w http.ResponseWriter, rq *request) *store.Tenant {
	t, err := a.p.o.DB.TenantBySlug(rq.r.Context(), rq.r.PathValue("slug"))
	if err != nil {
		a.notFoundOr(w, rq, err)
		return nil
	}
	return t
}

func (a *Admin) tenantPage(w http.ResponseWriter, r *http.Request, rq *request) {
	if t := a.tenant(w, rq); t != nil {
		a.tenantView(w, rq, http.StatusOK, t, a.formOf(t), "", "")
	}
}

func (a *Admin) saveTenant(w http.ResponseWriter, r *http.Request, rq *request) {
	t := a.tenant(w, rq)
	if t == nil {
		return
	}
	f := tenantForm{
		Name: strings.TrimSpace(r.FormValue("name")), TTLMax: strings.TrimSpace(r.FormValue("buffer_ttl_max")),
		Retention: strings.TrimSpace(r.FormValue("retention_days")), Provider: r.FormValue("blob_provider"),
		Enabled: r.FormValue("enabled") == "on", PasswordLogin: r.FormValue("password_login") == "on",
		OIDCAllowed: r.FormValue("oidc_allowed") == "on",
		Concurrent:  strings.TrimSpace(r.FormValue("concurrent")), PerMinute: strings.TrimSpace(r.FormValue("per_minute")),
		MaxUpload: strings.TrimSpace(r.FormValue("max_upload")), DailyQuota: strings.TrimSpace(r.FormValue("daily_quota")),
	}
	bad := func(key string, args ...any) {
		a.tenantView(w, rq, http.StatusBadRequest, t, f, "", text(rq.lang, key, args...))
	}
	set := store.TenantAdmin{Name: f.Name, Enabled: f.Enabled, PasswordLoginOff: !f.PasswordLogin, OIDCAllowed: f.OIDCAllowed, BlobProvider: f.Provider}
	if f.Name == "" || len(f.Name) > 100 || !store.Storable(f.Name) {
		bad("admin.bad_name")
		return
	}
	if f.TTLMax != "" {
		d, err := parseTTL(f.TTLMax)
		if err != nil || d < time.Minute {
			bad("settings.bad_ttl")
			return
		}
		if m := a.p.o.BufferMaxTTL; m > 0 && d > m {
			bad("settings.ttl_too_long", formatTTL(m))
			return
		}
		set.BufferTTLMax = d
	}
	if f.Retention != "" {
		n, err := strconv.Atoi(f.Retention)
		if err != nil || n < 0 || n > 3650 {
			bad("admin.bad_retention")
			return
		}
		set.RetentionDays = n
	}
	if f.Provider != "" && !contains(a.o.Providers, f.Provider) {
		bad("admin.bad_provider")
		return
	}
	lim, key := parseLimits(f)
	if key != "" {
		bad(key)
		return
	}
	if err := a.p.o.DB.UpdateTenantAdmin(r.Context(), t.ID, set); err != nil {
		a.internal(w, rq, err)
		return
	}
	if err := a.p.o.DB.SetTenantLimits(r.Context(), t.ID, lim); err != nil {
		a.internal(w, rq, err)
		return
	}
	a.p.o.Limits.Set(t.ID, lim) // at once, not after the cache time
	a.p.o.Log.Info("admin tenant saved", "tenant", t.Slug, "enabled", set.Enabled, "user_id", rq.session.User.ID)
	a.audit(rq, t.ID, store.AuditTenantChange, t.Slug, fmt.Sprintf("name=%q enabled=%t password_login=%t oidc_allowed=%t buffer_ttl_max=%s limits=%+v",
		set.Name, set.Enabled, !set.PasswordLoginOff, set.OIDCAllowed, set.BufferTTLMax, lim))
	if set.RetentionDays != t.RetentionDays || (set.BlobProvider != "" && set.BlobProvider != t.BlobProvider) {
		a.audit(rq, t.ID, store.AuditRetention, t.Slug, fmt.Sprintf("days %d -> %d, provider %q -> %q",
			t.RetentionDays, set.RetentionDays, t.BlobProvider, set.BlobProvider))
	}
	t, err := a.p.o.DB.Tenant(r.Context(), t.ID)
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	a.tenantView(w, rq, http.StatusOK, t, a.formOf(t), text(rq.lang, "settings.saved"), "")
}

// createOwner adds an owner to the tenant with a random password, shown
// once: the first owner of a new tenant, or a new one if the owners are
// locked out.
func (a *Admin) createOwner(w http.ResponseWriter, r *http.Request, rq *request) {
	t := a.tenant(w, rq)
	if t == nil {
		return
	}
	email := store.NormalizeEmail(r.FormValue("email"))
	if !store.ValidEmail(email) {
		a.tenantView(w, rq, http.StatusBadRequest, t, a.formOf(t), "", text(rq.lang, "users.bad_email"))
		return
	}
	password := newPassword()
	u, err := a.p.o.DB.CreateUser(r.Context(), t.ID, email, auth.HashPassword(password, a.p.o.Password), store.RoleOwner)
	if errors.Is(err, store.ErrConflict) {
		a.tenantView(w, rq, http.StatusConflict, t, a.formOf(t), "", text(rq.lang, "users.exists"))
		return
	}
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	a.p.o.Log.Info("admin owner created", "tenant", t.Slug, "new_user_id", u.ID, "user_id", rq.session.User.ID)
	a.audit(rq, t.ID, store.AuditUserCreate, email, "role=owner")
	a.tenantViewSecret(w, rq, http.StatusOK, t, a.formOf(t), text(rq.lang, "users.created", email), "", password)
}

func (a *Admin) tenantAction(w http.ResponseWriter, r *http.Request, rq *request) {
	t := a.tenant(w, rq)
	if t == nil {
		return
	}
	var enable bool
	switch r.PathValue("action") {
	case "enable":
		enable = true
	case "disable":
	default:
		a.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	if err := a.p.o.DB.SetTenantEnabled(r.Context(), t.ID, enable); err != nil {
		a.internal(w, rq, err)
		return
	}
	a.p.o.Log.Info("admin tenant enabled", "tenant", t.Slug, "enabled", enable, "user_id", rq.session.User.ID)
	a.audit(rq, t.ID, store.AuditTenantChange, t.Slug, r.PathValue("action"))
	http.Redirect(w, r, rq.base+"/tenants", http.StatusSeeOther)
}

// domainPattern is a host name of at least two DNS labels.
var domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

// NormalizeDomain returns the e-mail domain s in lower case without a
// leading @ or trailing dot, or "" if it is no valid domain.
func NormalizeDomain(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimSuffix(strings.TrimPrefix(s, "@"), ".")
	if len(s) > 253 || !domainPattern.MatchString(s) {
		return ""
	}
	return s
}

func (a *Admin) domainsView(w http.ResponseWriter, rq *request, status int, flash, errText string, form map[string]string) {
	ctx := rq.r.Context()
	ms, err := a.p.o.DB.TenantDomains(ctx)
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	ts, err := a.p.o.DB.Tenants(ctx)
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	if form == nil {
		form = map[string]string{}
	}
	v := a.view(rq, "domains")
	v.Flash, v.Error = flash, errText
	v.Data = map[string]any{"Domains": ms, "Tenants": ts, "Form": form}
	a.render(w, status, "domains", v)
}

func (a *Admin) domainsPage(w http.ResponseWriter, r *http.Request, rq *request) {
	a.domainsView(w, rq, http.StatusOK, "", "", nil)
}

func (a *Admin) addDomain(w http.ResponseWriter, r *http.Request, rq *request) {
	in, slug := r.FormValue("domain"), r.FormValue("tenant")
	form := map[string]string{"Domain": in, "Tenant": slug}
	d := NormalizeDomain(in)
	if d == "" {
		a.domainsView(w, rq, http.StatusBadRequest, "", text(rq.lang, "admin.bad_domain"), form)
		return
	}
	t, err := a.p.o.DB.TenantBySlug(r.Context(), slug)
	if errors.Is(err, store.ErrNotFound) {
		a.domainsView(w, rq, http.StatusBadRequest, "", text(rq.lang, "admin.no_tenant"), form)
		return
	}
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	err = a.p.o.DB.AddTenantDomain(r.Context(), d, t.ID)
	if errors.Is(err, store.ErrConflict) {
		a.domainsView(w, rq, http.StatusConflict, "", text(rq.lang, "admin.domain_taken", d), form)
		return
	}
	if err != nil {
		a.internal(w, rq, err)
		return
	}
	a.p.o.Log.Info("admin domain mapped", "domain", d, "tenant", t.Slug, "user_id", rq.session.User.ID)
	a.audit(rq, t.ID, store.AuditDomainChange, d, "mapped to "+t.Slug)
	a.domainsView(w, rq, http.StatusOK, text(rq.lang, "admin.domain_added", d, t.Slug), "", nil)
}

func (a *Admin) deleteDomain(w http.ResponseWriter, r *http.Request, rq *request) {
	d := r.PathValue("domain")
	tenantID, err := a.p.o.DB.DeleteTenantDomain(r.Context(), d)
	if err != nil {
		a.notFoundOr(w, rq, err)
		return
	}
	a.p.o.Log.Info("admin domain removed", "domain", d, "user_id", rq.session.User.ID)
	// In the log of the tenant it was mapped to, as its mapping was.
	a.audit(rq, tenantID, store.AuditDomainChange, d, "removed")
	http.Redirect(w, r, rq.base+"/domains", http.StatusSeeOther)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
