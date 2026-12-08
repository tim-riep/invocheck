package panel

import (
	"bytes"
	"errors"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// SharedOptions configure the shared entry point.
type SharedOptions struct {
	// TenantURL returns where a tenant's address starts, without a
	// trailing slash: "/acme" in path mode, "https://acme.example.com" in
	// subdomain mode (nil: "/"+slug).
	TenantURL func(r *http.Request, slug string) string
	// Delay is the time every answer to a submitted e-mail address takes
	// at least, whether its domain is known or not (0: DefaultSharedDelay;
	// negative: none).
	Delay time.Duration
}

// DefaultSharedDelay is the default of SharedOptions.Delay: longer than
// the lookup takes, so the time of the answer does not tell a known domain
// from an unknown one.
const DefaultSharedDelay = 300 * time.Millisecond

// Shared serves the shared entry point at /shared (path mode) or on the
// bare base domain (subdomain mode): a login page that asks for the
// e-mail address and sends the browser on to the login of the tenant its
// domain is mapped to (tenant_domains, managed in the admin panel).
type Shared struct {
	p     *Panel
	o     SharedOptions
	pages map[string]*template.Template
	mux   *http.ServeMux
}

// Shared returns the shared entry point, sharing the panel's store,
// cookies and login limits. The handler expects the path below the shared
// prefix and the prefix in tenancy.Base.
func (p *Panel) Shared(o SharedOptions) *Shared {
	if o.TenantURL == nil {
		o.TenantURL = func(_ *http.Request, slug string) string { return "/" + slug }
	}
	if o.Delay == 0 {
		o.Delay = DefaultSharedDelay
	}
	s := &Shared{p: p, o: o, pages: map[string]*template.Template{}}
	names, err := fs.Glob(assets, "templates/shared/*.html")
	if err != nil {
		panic(err)
	}
	for _, n := range names {
		name := strings.TrimSuffix(n[strings.LastIndex(n, "/")+1:], ".html")
		if name == "layout" {
			continue
		}
		s.pages[name] = template.Must(template.New(name).Funcs(funcs).ParseFS(assets, "templates/shared/layout.html", n))
	}
	m := http.NewServeMux()
	static, _ := fs.Sub(assets, "static")
	m.Handle("GET /static/", http.StripPrefix("/static/", staticHandler(http.FileServerFS(static))))
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, tenancy.Base(r.Context())+"/login", http.StatusSeeOther)
	})
	m.HandleFunc("GET /login", s.loginPage)
	m.HandleFunc("POST /login", s.login)
	m.HandleFunc("GET /mail/oauth", s.mailOAuth)
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.fail(w, r, http.StatusNotFound, "error.not_found")
	})
	s.mux = m
	return s
}

// ServeHTTP implements http.Handler.
func (s *Shared) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", panelCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Shared) view(r *http.Request, nav string) *view {
	v := &view{Lang: language(r.Header.Get("Accept-Language"), ""), Base: tenancy.Base(r.Context()), Nav: nav}
	v.Title = v.T("shared.nav." + nav)
	return v
}

func (s *Shared) render(w http.ResponseWriter, status int, page string, v *view) {
	var b bytes.Buffer
	if err := s.pages[page].ExecuteTemplate(&b, "layout", v); err != nil {
		s.p.o.Log.Error("shared template", "page", page, "error", err.Error())
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(b.Bytes())
}

func (s *Shared) fail(w http.ResponseWriter, r *http.Request, status int, key string) {
	v := s.view(r, "error")
	v.Error = v.T(key)
	s.render(w, status, "error", v)
}

func (s *Shared) loginView(w http.ResponseWriter, r *http.Request, status int, csrf, errKey, email string) {
	v := s.view(r, "login")
	v.CSRF = csrf
	if errKey != "" {
		v.Error = v.T(errKey)
	}
	v.Data = map[string]string{"Email": email}
	s.render(w, status, "login", v)
}

func (s *Shared) loginPage(w http.ResponseWriter, r *http.Request) {
	email := store.NormalizeEmail(r.URL.Query().Get("email"))
	if len(email) > 254 {
		email = ""
	}
	s.loginView(w, r, http.StatusOK, s.p.loginToken(w, r), "", email)
}

// login looks the domain of the e-mail address up and redirects to the
// tenant's OIDC start (if the tenant's OIDC login is on) or password form,
// with the address prefilled. An unknown domain, a disabled tenant and an
// address without a valid domain get the message of a wrong password.
// Every answer takes at least the configured delay.
func (s *Shared) login(w http.ResponseWriter, r *http.Request) {
	capAnonymous(w, r)
	p := s.p
	c, err := r.Cookie(p.cookieName(LoginCookie))
	if err != nil || !sameToken(r.FormValue("csrf"), c.Value) {
		s.fail(w, r, http.StatusForbidden, "error.csrf")
		return
	}
	if s.o.Delay > 0 {
		done := time.Now().Add(s.o.Delay)
		defer func() {
			if d := time.Until(done); d > 0 {
				time.Sleep(d)
			}
		}()
	}
	email := store.NormalizeEmail(r.FormValue("email"))
	if len(email) > 254 {
		email = ""
	}
	if !p.o.IPLimit.Allow(httpx.LimitKey(clientIP(r))) {
		w.Header().Set("Retry-After", "60")
		s.loginView(w, r, http.StatusTooManyRequests, c.Value, "login.too_many", email)
		return
	}
	neutral := func() {
		s.loginView(w, r, http.StatusUnauthorized, c.Value, "login.failed", email)
	}
	at := strings.LastIndexByte(email, '@')
	if at <= 0 {
		neutral()
		return
	}
	domain := NormalizeDomain(email[at+1:])
	if domain == "" {
		neutral()
		return
	}
	t, err := p.o.DB.TenantByDomain(r.Context(), domain)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !t.Enabled) {
		neutral()
		return
	}
	if err != nil {
		if p.clientGone(w, r, err) {
			return
		}
		p.o.Log.Error("shared login", "error", err.Error())
		s.fail(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	target := s.o.TenantURL(r, t.Slug) + "/panel/login"
	cfg, err := p.oidcLogin(r.Context(), t.ID)
	if err != nil {
		if p.clientGone(w, r, err) {
			return
		}
		p.o.Log.Error("shared login", "tenant", t.Slug, "error", err.Error())
		s.fail(w, r, http.StatusInternalServerError, "error.internal")
		return
	}
	if cfg != nil {
		target = s.o.TenantURL(r, t.Slug) + "/panel/oidc/start"
	}
	p.o.Log.Info("shared login redirect", "tenant", t.Slug, "oidc", cfg != nil)
	http.Redirect(w, r, target+"?"+url.Values{"email": {email}}.Encode(), http.StatusSeeOther)
}

// mailOAuth is the redirect URI of the mailbox sign-ins at the providers
// (mail.oauth), one for all tenants: the state starts with the tenant's
// slug, and the browser is sent on to the tenant's panel with the
// provider's answer, where the flow cookie and the session are checked.
func (s *Shared) mailOAuth(w http.ResponseWriter, r *http.Request) {
	slug, _, ok := strings.Cut(r.URL.Query().Get("state"), ".")
	if !ok || config.ValidSlug(slug) != nil || len(r.URL.RawQuery) > 8192 {
		s.fail(w, r, http.StatusBadRequest, "mail.oauth.flow")
		return
	}
	http.Redirect(w, r, s.o.TenantURL(r, slug)+"/panel/mail/oauth?"+r.URL.RawQuery, http.StatusSeeOther)
}
