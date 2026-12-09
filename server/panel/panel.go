// Package panel is the tenant's web panel: server-rendered html/template
// pages with embedded templates and one stylesheet, sessions in secure
// cookies, a synchroniser CSRF token in every form, and German and English
// texts. It is served below the tenant's prefix at /panel/.
package panel

import (
	"bytes"
	"context"
	"crypto/subtle"
	"embed"
	"errors"
	imail "github.com/tim-riep/invocheck/server/mail"
	"github.com/tim-riep/invocheck/server/notify"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/auth/oidc"
	"github.com/tim-riep/invocheck/server/batches"
	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/limits"
	"github.com/tim-riep/invocheck/server/measure"
	"github.com/tim-riep/invocheck/server/retention"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

//go:embed templates/*.html templates/admin/*.html templates/shared/*.html static/*
var assets embed.FS

// Options configure the panel.
type Options struct {
	DB     *store.DB
	Worker checker.Worker
	Jobs   *jobs.Manager
	// InsecureCookies drops Secure and the __Host- prefix (development
	// over plain HTTP only).
	InsecureCookies bool
	// SyncTimeout bounds a check of the upload page.
	SyncTimeout time.Duration
	// BufferTTL is the configured buffer TTL, BufferMaxTTL the cap of a
	// tenant's own choice (an administrator may set a lower one).
	BufferTTL, BufferMaxTTL time.Duration
	// Password are the parameters of new password hashes (zero:
	// auth.DefaultParams).
	Password auth.Params
	// UserLimit and IPLimit limit login attempts per user and per client
	// address (nil: 5 at once and one more per minute per user, 20 and
	// one per 6 seconds per address).
	UserLimit, IPLimit *auth.Limiter
	// OIDC logs users in with their tenant's OIDC provider (nil: no OIDC
	// login).
	OIDC *oidc.Client
	// Origin returns the scheme, host and port browsers reach the tenant
	// at, for the OIDC redirect URI (nil: https, or http with
	// InsecureCookies, and the request's host).
	Origin func(r *http.Request, slug string) string
	// ShareURL, if set, turns on share links of the jobs' reports: it
	// returns the address of a link with the token (app.ShareURL).
	ShareURL func(r *http.Request, slug, token string) string
	// Retention serves the archive page and its downloads, and the
	// admin's storage page (nil: retention is not available).
	Retention *retention.Manager
	// Limits enforces and shows the tenants' limits (nil: none).
	Limits *limits.Guard
	// Stats answers the page of the tenant's own statistics (nil: not
	// shown); Admin.SetStats sets it.
	Stats measure.Source
	Log   *slog.Logger
	// Uploads, if set, wraps the requests of logged-in users that carry
	// a body (httpx.LimitUploads): taken after the session check, so a
	// client without a session cannot hold the upload slots.
	Uploads func(http.Handler) http.Handler
	// Batch are the limits of a batch upload; without MaxFiles there are
	// no batch pages.
	Batch batches.Limits
	// AuditRetention is how long Sweep keeps the entries of the audit
	// log (0: for ever).
	AuditRetention time.Duration
}

// SetLimits sets Options.Limits; call it before the panel serves.
func (p *Panel) SetLimits(g *limits.Guard) { p.o.Limits = g }

// SetUploads sets Options.Uploads; call it before the panel serves.
func (p *Panel) SetUploads(f func(http.Handler) http.Handler) { p.o.Uploads = f }

// MaxAnonymousBody bounds the body of a request without a session (the
// login forms): they are small, and their body is read before any
// credential is checked.
const MaxAnonymousBody = 64 << 10

// capAnonymous bounds the body of r for a handler that reads it before a
// session is known.
func capAnonymous(w http.ResponseWriter, r *http.Request) {
	if r.Body != nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
		r.Body = http.MaxBytesReader(w, r.Body, MaxAnonymousBody)
	}
}

// Session lifetimes.
const (
	IdleTimeout     = 12 * time.Hour
	AbsoluteTimeout = 7 * 24 * time.Hour
)

// Panel serves the tenant panel.
type Panel struct {
	o     Options
	pages map[string]*template.Template
	mux   *http.ServeMux
	// patterns are the routes of the pages, for Routes.
	patterns []string
	// mail is the e-mail ingestion (nil: no mail page).
	mail *imail.Poller
	// callbacks sends the test deliveries of the callbacks page (nil:
	// none).
	callbacks *callback.Deliverer
	// notify sends the tenants' e-mail notifications (nil: none).
	notify *notify.Notifier
	// notifyTests bounds the test mails of a tenant (review BW3).
	notifyTests *auth.Limiter
	// mailRedirectURI is the redirect URI of the mailbox sign-ins.
	mailRedirectURI func(*http.Request) string
}

// SetNotify gives the settings page the e-mail notifications.
func (p *Panel) SetNotify(n *notify.Notifier) {
	p.notify, p.notifyTests = n, auth.NewLimiter(NotifyTestBurst, NotifyTestEvery)
}

// A tenant's owners send NotifyTestBurst test mails at once and one
// every NotifyTestEvery after them: the addresses are theirs to choose,
// the server is the platform's.
const (
	NotifyTestBurst = 3
	NotifyTestEvery = 10 * time.Minute
)

// Routes returns the patterns of the panel's pages ("GET /panel/jobs/{id}"),
// without the static files and the fallback; the tenant isolation test
// walks them.
func (p *Panel) Routes() []string { return append([]string(nil), p.patterns...) }

// New returns the panel. The handler expects the tenant in the request's
// context (tenancy.WithTenant) and the path below the tenant's prefix.
func New(o Options) *Panel {
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Password == (auth.Params{}) {
		o.Password = auth.DefaultParams
	}
	if o.UserLimit == nil {
		o.UserLimit = auth.NewLimiter(5, time.Minute)
	}
	if o.IPLimit == nil {
		o.IPLimit = auth.NewLimiter(20, 6*time.Second)
	}
	if o.SyncTimeout <= 0 {
		o.SyncTimeout = time.Minute
	}
	p := &Panel{o: o, pages: parsePages()}
	p.routes()
	return p
}

func parsePages() map[string]*template.Template {
	names, err := fs.Glob(assets, "templates/*.html")
	if err != nil {
		panic(err)
	}
	pages := map[string]*template.Template{}
	for _, n := range names {
		name := strings.TrimSuffix(strings.TrimPrefix(n, "templates/"), ".html")
		if name == "layout" || strings.HasPrefix(name, "_") {
			continue
		}
		// Every page gets the layout and the partials (_*.html).
		pages[name] = template.Must(template.New(name).Funcs(funcs).ParseFS(assets, "templates/layout.html", "templates/_*.html", n))
	}
	return pages
}

var funcs = template.FuncMap{
	"deref": func(b *bool) bool { return b != nil && *b },
	// paras splits a text into its paragraphs (at blank lines).
	"paras": func(s string) []string {
		var ps []string
		for _, p := range strings.Split(s, "\n\n") {
			if p = strings.TrimSpace(p); p != "" {
				ps = append(ps, p)
			}
		}
		return ps
	},
	"date": func(t any) string {
		switch v := t.(type) {
		case time.Time:
			return v.UTC().Format("2006-01-02 15:04:05")
		case *time.Time:
			if v != nil {
				return v.UTC().Format("2006-01-02 15:04:05")
			}
		}
		return ""
	},
}

// ServeHTTP implements http.Handler.
func (p *Panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", panelCSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	if tenancy.FromContext(r.Context()) == nil {
		http.NotFound(w, r)
		return
	}
	p.mux.ServeHTTP(w, r)
}

// panelCSP is the policy of the panel's pages: nothing but the panel's own
// files, no inline scripts or styles, no framing.
const panelCSP = "default-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'"

// reportCSP is the policy of an HTML report shown in the panel: the report
// is self-contained with inline styles, sandboxed, and may only be framed
// by the panel.
const reportCSP = "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"

// downloadCSP is the policy of the files the panels hand out as downloads
// (the input, the JSON report): the client's own data, never rendered as
// a page of the panel's origin even by a browser that shows it instead
// of saving it.
const downloadCSP = "default-src 'none'; sandbox"

// role names who may use a route.
type role int

const (
	anyone role = iota // logged out too
	member             // any user of the tenant
	owner              // owners only
)

func (p *Panel) routes() {
	m := http.NewServeMux()
	handle := func(pattern string, need role, fn func(http.ResponseWriter, *http.Request, *request)) {
		m.Handle(pattern, p.wrap(need, fn))
		p.patterns = append(p.patterns, pattern)
	}
	m.HandleFunc("GET /panel", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, tenancy.Base(r.Context())+"/panel/", http.StatusSeeOther)
	})
	static, _ := fs.Sub(assets, "static")
	m.Handle("GET /panel/static/", http.StripPrefix("/panel/static/", staticHandler(http.FileServerFS(static))))
	handle("GET /panel/login", anyone, p.loginPage)
	handle("POST /panel/login", anyone, p.login)
	handle("POST /panel/login/code", anyone, func(w http.ResponseWriter, r *http.Request, rq *request) { p.loginCode(w, r, rq, p.side(rq)) })
	handle("POST /panel/logout", member, p.logout)
	handle("GET /panel/account", member, func(w http.ResponseWriter, r *http.Request, rq *request) { p.accountPage(w, r, rq, p.side(rq)) })
	handle("POST /panel/account/password", member, func(w http.ResponseWriter, r *http.Request, rq *request) { p.changePassword(w, r, rq, p.side(rq)) })
	handle("POST /panel/account/reminder", member, func(w http.ResponseWriter, r *http.Request, rq *request) { p.setReminder(w, r, rq, p.side(rq)) })
	handle("POST /panel/account/totp", member, func(w http.ResponseWriter, r *http.Request, rq *request) { p.twoFactor(w, r, rq, p.side(rq)) })
	handle("GET /panel/{$}", member, p.dashboard)
	handle("GET /panel/upload", member, p.uploadPage)
	handle("POST /panel/upload", member, p.upload)
	handle("GET /panel/jobs", member, p.jobsPage)
	handle("GET /panel/jobs.csv", member, p.jobsCSV)
	handle("GET /panel/jobs/{id}", member, p.jobPage)
	handle("GET /panel/jobs/{id}/{file}", member, p.jobFile)
	handle("POST /panel/jobs/{id}/delete", member, p.deleteJob)
	handle("POST /panel/jobs/{id}/callback", member, p.redeliverJob)
	handle("POST /panel/jobs/{id}/mail", member, p.sendReportMail)
	handle("POST /panel/jobs/{id}/handled", member, p.markHandled)
	handle("POST /panel/jobs/{id}/reopen", member, p.reopenJob)
	handle("POST /panel/jobs/{id}/assign", member, p.assignJob)
	handle("POST /panel/jobs/{id}/unassign", member, p.unassignJob)
	handle("POST /panel/jobs/{id}/comment", member, p.addComment)
	handle("POST /panel/jobs/{id}/comments/{comment}/delete", member, p.deleteComment)
	handle("POST /panel/jobs/bulk", member, p.bulkJobs)
	if p.o.ShareURL != nil {
		handle("POST /panel/jobs/{id}/shares", member, p.createShare)
		handle("POST /panel/jobs/{id}/shares/{share}/revoke", member, p.revokeShare)
	}
	handle("GET /panel/callbacks", member, p.callbacksPage)
	handle("POST /panel/callbacks/test", member, p.testCallback)
	handle("GET /panel/sellers", member, p.sellersPage)
	handle("GET /panel/sellers.csv", member, p.sellersCSV)
	handle("GET /panel/sellers/contact", member, p.sellerContactPage)
	handle("POST /panel/sellers/contacts", member, p.saveSellerContact)
	handle("POST /panel/sellers/contacts/{id}/delete", member, p.deleteSellerContact)
	handle("GET /panel/sellers/contacts.csv", member, p.sellerContactsCSV)
	handle("GET /panel/sellers/contacts/import", member, p.contactImportPage)
	handle("POST /panel/sellers/contacts/import", member, p.importSellerContacts)
	if p.o.Batch.MaxFiles > 0 {
		handle("GET /panel/batches", member, p.batchesPage)
		handle("POST /panel/batches", member, p.uploadBatch)
		handle("GET /panel/batches/{id}", member, p.batchPage)
		handle("GET /panel/batches/{id}/{file}", member, p.batchFile)
		handle("POST /panel/batches/{id}/delete", member, p.deleteBatch)
		handle("POST /panel/batches/{id}/callback", member, p.redeliverBatch)
	}
	handle("GET /panel/retention", member, p.retentionPage)
	handle("GET /panel/retention/{id}/{file}", member, p.retentionFile)
	handle("GET /panel/api", member, p.apiPage)
	handle("GET /panel/stats", member, p.statsPage)
	handle("GET /panel/users", owner, p.usersPage)
	handle("POST /panel/users", owner, p.createUser)
	handle("POST /panel/users/{id}/{action}", owner, p.userAction)
	handle("GET /panel/keys", owner, p.keysPage)
	handle("POST /panel/keys", owner, p.createKey)
	handle("POST /panel/keys/{id}/revoke", owner, p.revokeKey)
	handle("GET /panel/secret", owner, p.secretPage)
	handle("POST /panel/secret", owner, p.newSecret)
	handle("GET /panel/oidc/start", anyone, p.oidcStart)
	handle("GET /panel/oidc/callback", anyone, p.oidcCallback)
	handle("GET /panel/oidc", owner, p.oidcPage)
	handle("POST /panel/oidc", owner, p.saveOIDC)
	handle("GET /panel/mail", owner, p.mailPage)
	handle("POST /panel/mail", owner, p.saveMail)
	handle("GET /panel/mail/oauth/start", owner, p.mailOAuthStart)
	handle("GET /panel/mail/oauth", owner, p.mailOAuthReturn)
	handle("GET /panel/profile", owner, p.profilePage)
	handle("POST /panel/profile", owner, p.saveProfile)
	handle("GET /panel/profile/rules", owner, p.rulesFile)
	handle("POST /panel/profile/rules", owner, p.uploadRules)
	handle("POST /panel/profile/rules/delete", owner, p.deleteRules)
	if p.o.ShareURL != nil {
		handle("GET /panel/links", owner, p.linksPage)
		handle("POST /panel/links", owner, p.createLink)
		handle("POST /panel/links/{id}/delete", owner, p.deleteLink)
		handle("POST /panel/links/{id}/forward", owner, p.setLinkForward)
	}
	handle("GET /panel/settings", owner, p.settingsPage)
	handle("POST /panel/settings", owner, p.saveSettings)
	handle("POST /panel/settings/notify-test", owner, p.notifyTest)
	handle("GET /panel/audit", owner, p.auditPage)
	handle("GET /panel/export", owner, p.exportPage)
	handle("POST /panel/export", owner, p.export)
	m.Handle("/panel/", p.wrap(anyone, func(w http.ResponseWriter, r *http.Request, rq *request) {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
	}))
	p.mux = m
}

func staticHandler(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		h.ServeHTTP(w, r)
	})
}

// request is what a page handler gets besides the request.
type request struct {
	r       *http.Request
	tenant  *tenancy.Tenant
	session *store.Session // nil if logged out
	lang    string
	base    string // the panel's URL prefix: the tenant's base plus /panel
}

func (rq *request) user() *store.User {
	if rq.session == nil {
		return nil
	}
	return &rq.session.User
}

// wrap resolves the session and the language, enforces the role and, on
// every state-changing request, the CSRF token.
func (p *Panel) wrap(need role, fn func(http.ResponseWriter, *http.Request, *request)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := tenancy.FromContext(r.Context())
		rq := &request{r: r, tenant: t, base: tenancy.Base(r.Context()) + "/panel"}
		var err error
		rq.session, err = p.session(r, t.ID)
		rq.lang = language(r.Header.Get("Accept-Language"), t.Language)
		if err != nil {
			// A read that ended with a browser that left is no
			// outage (BO1).
			if p.clientGone(w, r, err) {
				return
			}
			unavailable(w)
			p.fail(w, rq, http.StatusServiceUnavailable, "error.unavailable")
			return
		}
		if need >= member && rq.session == nil {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				http.Redirect(w, r, rq.base+"/login", http.StatusSeeOther)
				return
			}
			p.fail(w, rq, http.StatusForbidden, "error.logged_out")
			return
		}
		// A tenant that requires a second factor: a user with a password
		// and none sets one up before anything else.
		if need >= member && mustSetUpTOTP(rq.session) && !accountPatterns[r.Pattern] {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				http.Redirect(w, r, rq.base+"/account", http.StatusSeeOther)
				return
			}
			p.fail(w, rq, http.StatusForbidden, "account.totp_required")
			return
		}
		if need == owner && rq.session.User.Role != store.RoleOwner {
			p.fail(w, rq, http.StatusForbidden, "error.forbidden")
			return
		}
		if need < member {
			capAnonymous(w, r)
		}
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// The login form carries its own token (checked by login).
			if r.Method != http.MethodGet && r.Method != http.MethodHead && need >= member {
				if !sameToken(r.FormValue("csrf"), rq.session.CSRFToken) {
					p.fail(w, rq, http.StatusForbidden, "error.csrf")
					return
				}
			}
			fn(w, r, rq)
		})
		if need >= member && p.o.Uploads != nil {
			p.o.Uploads(h).ServeHTTP(w, r)
			return
		}
		h(w, r)
	})
}

func sameToken(got, want string) bool {
	return got != "" && want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// language is de or en: the first of them in Accept-Language, else the
// tenant's default.
func language(accept, tenantDefault string) string {
	for _, part := range strings.Split(accept, ",") {
		tag, _, _ := strings.Cut(strings.TrimSpace(part), ";")
		primary, _, _ := strings.Cut(strings.ToLower(tag), "-")
		if primary == "de" || primary == "en" {
			return primary
		}
	}
	if tenantDefault == "en" {
		return "en"
	}
	return "de"
}

// view is the data of every template.
type view struct {
	Lang   string
	Base   string
	Tenant *tenancy.Tenant
	User   *store.User
	CSRF   string
	Nav    string
	Title  string
	Flash  string
	Error  string
	// Secret is shown once (a new API key, password or callback secret).
	Secret string
	Data   any
	// Export is whether the tenant's data export is on (it needs the
	// retention service).
	Export bool
	// Batches is whether the batch pages are on.
	Batches bool
	// Mail is whether the mail page is on.
	Mail bool
	// Links is whether the page of submission links is on.
	Links bool
	// Callback is the callback of the job or batch of the page (nil:
	// it has none).
	Callback *deliveryView
	// Shares are the share links of the job of the page (nil: none can
	// be made).
	Shares *sharesView
	// ReportMail is the form and the list of the mails of the report of
	// the job of the page (nil: none).
	ReportMail *reportMailView
	// Forward is the forward of a check uploaded through a submission
	// link to the link's address (nil none).
	Forward *store.SubmitForward
	// SameInvoice is the number of the tenant's checks of the invoice of
	// the job of the page (seller identifier and number), the job
	// included, at most maxSameInvoice; 0 if the invoice has no such key.
	SameInvoice int
	// Assignable are the tenant's enabled users a check can be assigned
	// to.
	Assignable []*store.User
	// History is what happened to a check, for its page.
	History []store.HistoryEntry
}

// T returns the text of key in the page's language, formatted with args.
func (v *view) T(key string, args ...any) string { return text(v.Lang, key, args...) }

// IsOwner reports whether the user is an owner.
func (v *view) IsOwner() bool { return v.User != nil && v.User.Role == store.RoleOwner }

func (p *Panel) view(rq *request, nav string) *view {
	v := &view{Lang: rq.lang, Base: rq.base, Tenant: rq.tenant, User: rq.user(), Nav: nav, Export: p.o.Retention != nil,
		Batches: p.o.Batch.MaxFiles > 0, Mail: p.mail != nil, Links: p.o.ShareURL != nil}
	if rq.session != nil {
		v.CSRF = rq.session.CSRFToken
	}
	v.Title = v.T("nav." + nav)
	return v
}

// render executes the page into a buffer first, so a template error is a
// clean 500.
func (p *Panel) render(w http.ResponseWriter, status int, page string, v *view) {
	var b bytes.Buffer
	if err := p.pages[page].ExecuteTemplate(&b, "layout", v); err != nil {
		p.o.Log.Error("panel template", "page", page, "error", err.Error())
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(b.Bytes())
}

// fail answers an error page with the text of key.
func (p *Panel) fail(w http.ResponseWriter, rq *request, status int, key string) {
	v := p.view(rq, "error")
	v.Error = v.T(key)
	p.render(w, status, "error", v)
}

// internal logs err and answers 500.
// A request whose client has left is answered StatusClientClosed instead
// (clientGone): a browser that left an upload during its check, or an
// export while it was written, was logged as the server's error and
// counted among the 5xx answers (BN1).
func (p *Panel) internal(w http.ResponseWriter, rq *request, err error) {
	if p.clientGone(w, rq.r, err) {
		return
	}
	p.o.Log.Error("panel", "tenant", rq.tenant.Slug, "path", rq.r.URL.Path, "error", err.Error())
	p.fail(w, rq, http.StatusInternalServerError, "error.internal")
}

// notFound answers 404 for errors that mean "not this tenant's object".
func (p *Panel) notFoundOr(w http.ResponseWriter, rq *request, err error) {
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, jobs.ErrNotFound) {
		p.fail(w, rq, http.StatusNotFound, "error.not_found")
		return
	}
	p.internal(w, rq, err)
}

// clientIP is the address of the client: the direct peer, or behind a
// trusted proxy the address it forwarded (httpx.RealClient).
func clientIP(r *http.Request) string { return httpx.ClientAddr(r) }

// StatusClientClosed is the status of a request whose client left before
// its answer (nginx's 499): it is written for the log line and the
// metrics, not for the client.
const StatusClientClosed = httpx.StatusClientClosed

// clientGone answers StatusClientClosed if the request's client has left
// and err is what that did to the request's work (context.Canceled), and
// reports whether it did: nobody reads the answer, and it is no error of
// the server, so it is logged at level INFO, not as an internal error.
// An error of work that went on without the request's context (a tenant's
// deletion, the record of a check) stays an internal error. The API
// answers such a request 499 too.
func (p *Panel) clientGone(w http.ResponseWriter, r *http.Request, err error) bool {
	if r.Context().Err() == nil || !errors.Is(err, context.Canceled) {
		return false
	}
	p.o.Log.Info("panel: the client left", "path", r.URL.Path, "error", err.Error())
	w.WriteHeader(StatusClientClosed)
	return true
}
