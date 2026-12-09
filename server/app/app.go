// Package app wires the parts of the server into one http.Handler for a
// configuration.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/auth/oidc"
	"github.com/tim-riep/invocheck/server/batches"
	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/buffer"
	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/limits"
	"github.com/tim-riep/invocheck/server/mail"
	"github.com/tim-riep/invocheck/server/metrics"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/panel"
	"github.com/tim-riep/invocheck/server/profiles"
	"github.com/tim-riep/invocheck/server/retention"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// Deps are what the handler is built from.
type Deps struct {
	// Worker checks the invoices; give it the tenants' rule profiles
	// with WithProfiles.
	Worker checker.Worker
	// Profiles, if set, serves the tenants' rule profiles in the API.
	Profiles profiles.Store
	// Shares, if set, keeps the share links of the jobs' reports: the
	// API serves /jobs/{id}/shares and {tenant}/share/{token} shows a
	// report without an account.
	Shares api.ShareStore
	// Notify and ReportMails, if both set, let the API mail the jobs'
	// reports (the panel gets the notifier with SetNotify).
	Notify      *notify.Notifier
	ReportMails api.ReportMailStore
	// Handled, if set, lets the API mark the jobs as handled.
	Handled api.HandledStore
	// Jobs records the checks and runs the asynchronous ones.
	Jobs *jobs.Manager
	// Callbacks delivers callback jobs; nil refuses them.
	Callbacks *callback.Deliverer
	Directory tenancy.Directory
	Keys      auth.KeyStore
	// Rates, if set, shares the per-key rate limit with the other
	// gateways on the database (PostgreSQL, H4).
	Rates auth.RateStore
	// Panel serves the tenant panel below /panel (nil: no panel).
	Panel http.Handler
	// Admin serves the admin panel at /admin or admin.{base domain}
	// (nil: none).
	Admin http.Handler
	// Shared serves the shared entry point's pages (the login by e-mail
	// domain) at /shared or on the bare base domain (nil: none; the
	// shared API is served regardless if Directory is a
	// tenancy.KeyDirectory).
	Shared http.Handler
	// Health is checked by /healthz (nil: always healthy).
	Health func() error
	// Ready is checked by /readyz after Health: a gateway needs a healthy
	// worker (nil: ready when healthy).
	Ready func() error
	// Metrics records the requests (nil: not).
	Metrics *metrics.HTTP
	// Limits enforces the tenants' limits on the API (nil: none); the
	// panel and the jobs get it on their own.
	Limits *limits.Guard
	Log    *slog.Logger
}

// New returns the handler of the all-in-one role: /healthz, /readyz and
// /openapi.yaml on every host, and the API of each tenant below the tenant's address, behind the API
// key middleware, and the tenant panel below {tenant}/panel. Everything
// else is 404 for now.
func New(c config.Config, d Deps) http.Handler {
	res := tenancy.NewResolver(c.Tenancy, c.HTTP.TrustProxy, d.Directory)
	// The upload slots (http.max_uploads) are shared by the API and the
	// panel, and taken after the key or the session is checked, so a
	// client without either cannot hold them. A tenant holds at most
	// httpx.UploadShare of them, so its slow uploads leave some to the
	// other tenants (review BH1).
	uploads := httpx.LimitUploadsBy(c.HTTP.MaxUploads, func(r *http.Request) string {
		if t := tenancy.FromContext(r.Context()); t != nil {
			return t.Slug
		}
		return ""
	})
	if p, ok := d.Panel.(interface {
		SetUploads(func(http.Handler) http.Handler)
	}); ok {
		p.SetUploads(uploads)
	}
	// The submission links are served by the API where their public
	// pages are (the panel's, with share links).
	var submitLinks api.SubmitLinkStore
	if p, ok := d.Panel.(interface{ SubmitHandler() http.Handler }); ok && d.Shares != nil && p.SubmitHandler() != nil {
		submitLinks, _ = d.Shares.(api.SubmitLinkStore)
	}
	// The seller contacts are kept where the report mails or the handled
	// marks are (the store).
	contacts, _ := d.ReportMails.(api.SellerContactStore)
	if contacts == nil {
		contacts, _ = d.Handled.(api.SellerContactStore)
	}
	tenantAPI := auth.RequireAPIKey(d.Keys, nil)(auth.LimitPerKeyShared(c.HTTP.RatePerKey, nil, d.Rates)(d.Limits.Middleware(uploads(api.Handler(api.Options{Worker: d.Worker, Jobs: d.Jobs, Callbacks: d.Callbacks, SyncTimeout: c.HTTP.SyncTimeout.D(), Limits: d.Limits, Log: d.Log,
		Batch: BatchLimits(c), Profiles: d.Profiles, Shares: d.Shares, ShareURL: ShareURL(c), SubmitLinks: submitLinks,
		Notify: d.Notify, ReportMails: d.ReportMails, SellerContacts: contacts, Handled: d.Handled})))))
	var shares http.Handler
	if d.Shares != nil && d.Jobs != nil {
		// Viewers have no key; a client address gets a burst of 60 views
		// and one a second after it. The tenant's API limits are not
		// spent by them.
		perIP := auth.NewLimiter(60, time.Second)
		sh := api.ShareHandler(d.Shares, d.Jobs, d.Log)
		shares = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !perIP.Allow(httpx.ClientAddr(r)) {
				metrics.SetRoute(r.Context(), "share")
				w.Header().Set("Retry-After", "1")
				httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "too many requests")
				return
			}
			sh.ServeHTTP(w, r)
		})
	}
	// The public pages of the submission links (nil: none).
	var submit http.Handler
	if p, ok := d.Panel.(interface{ SubmitHandler() http.Handler }); ok && d.Shares != nil {
		if h := p.SubmitHandler(); h != nil {
			submit = h
		}
	}
	var sharedAPI http.Handler
	if kd, ok := d.Directory.(tenancy.KeyDirectory); ok {
		sharedAPI = auth.SharedAPIKey(kd)(tenantAPI)
	}
	health := httpx.Healthz(d.Health)
	spec := api.SpecHandler()
	ready := httpx.Healthz(func() error {
		if d.Health != nil {
			if err := d.Health(); err != nil {
				return err
			}
		}
		if d.Ready != nil {
			return d.Ready()
		}
		return nil
	})
	root := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			metrics.SetRoute(r.Context(), "healthz")
			health.ServeHTTP(rw, r)
			return
		case "/readyz":
			metrics.SetRoute(r.Context(), "readyz")
			ready.ServeHTTP(rw, r)
			return
		case api.SpecPath:
			// The API's description, on every host like /healthz; no
			// tenant slug has a dot.
			metrics.SetRoute(r.Context(), "openapi")
			spec.ServeHTTP(rw, r)
			return
		}
		if p := cleanPath(r.URL.Path); p != r.URL.Path {
			metrics.SetRoute(r.Context(), "redirect")
			// As http.ServeMux does, but here, where the tenant's prefix
			// is still part of the path, and with 308 so a POST stays one.
			u := url.URL{Path: p, RawQuery: r.URL.RawQuery}
			http.Redirect(rw, r, u.String(), http.StatusPermanentRedirect)
			return
		}
		t := res.Resolve(r)
		switch t.Kind {
		case tenancy.TenantKind:
			metrics.SetTenant(r.Context(), t.Tenant.Slug)
			ctx := tenancy.WithTenant(r.Context(), t.Tenant)
			ctx = tenancy.WithBase(ctx, strings.TrimSuffix(r.URL.Path, t.Path))
			r2 := r.Clone(ctx)
			r2.URL.Path, r2.URL.RawPath = t.Path, ""
			if d.Panel != nil && (t.Path == "/panel" || strings.HasPrefix(t.Path, "/panel/")) {
				metrics.SetRoute(r.Context(), "panel")
				d.Panel.ServeHTTP(rw, r2)
				return
			}
			if shares != nil && strings.HasPrefix(t.Path, "/share/") {
				shares.ServeHTTP(rw, r2)
				return
			}
			if submit != nil && strings.HasPrefix(t.Path, "/submit/") {
				submit.ServeHTTP(rw, r2)
				return
			}
			// The API sets its route pattern; this is the rest.
			metrics.SetRoute(r.Context(), "api_other")
			tenantAPI.ServeHTTP(rw, r2)
		case tenancy.Admin:
			metrics.SetRoute(r.Context(), "admin")
			if d.Admin == nil {
				httpx.Error(rw, http.StatusNotFound, "not_found", "not found")
				return
			}
			ctx := tenancy.WithBase(r.Context(), strings.TrimSuffix(r.URL.Path, t.Path))
			r2 := r.Clone(ctx)
			r2.URL.Path, r2.URL.RawPath = t.Path, ""
			d.Admin.ServeHTTP(rw, r2)
		case tenancy.Shared:
			ctx := tenancy.WithBase(r.Context(), strings.TrimSuffix(r.URL.Path, t.Path))
			r2 := r.Clone(ctx)
			r2.URL.Path, r2.URL.RawPath = t.Path, ""
			switch {
			case sharedAPI != nil && strings.HasPrefix(t.Path, "/api/"):
				// The API sets its route pattern; the tenant comes from the key.
				metrics.SetRoute(r.Context(), "shared_api_other")
				sharedAPI.ServeHTTP(rw, r2)
			case d.Shared != nil:
				metrics.SetRoute(r.Context(), "shared")
				d.Shared.ServeHTTP(rw, r2)
			default:
				httpx.Error(rw, http.StatusNotFound, "not_found", "not found")
			}
		case tenancy.Unavailable:
			// The tenant may exist: a client is to try again, not to take
			// a 404 as final (a database fail-over takes seconds).
			metrics.SetRoute(r.Context(), "unavailable")
			if httpx.ClientLeft(rw, r) {
				// The lookup ended with the client, who has left (BO1).
				return
			}
			rw.Header().Set("Retry-After", "5")
			httpx.Error(rw, http.StatusServiceUnavailable, "unavailable", "the tenant cannot be looked up now; try again in a few seconds")
		default:
			// The other reserved prefixes come with later milestones. An
			// unknown tenant looks like any unknown path.
			httpx.Error(rw, http.StatusNotFound, "not_found", "not found")
		}
	})
	// The request metrics are inside the log middleware, whose recovery
	// answers a panic; the route starts as "unknown" (no tenant, no
	// reserved prefix) and root refines it.
	unknown := func(*http.Request) string { return "unknown" }
	return httpx.Middleware(d.Metrics.Middleware(unknown, httpx.RealClient(c.HTTP.TrustProxy)(root)), d.Log, int64(c.HTTP.MaxBody))
}

// cleanPath is p without dot segments and doubled slashes, rooted, with
// a trailing slash kept.
func cleanPath(p string) string {
	if p == "" {
		return "/"
	}
	if p[0] != '/' {
		p = "/" + p
	}
	c := path.Clean(p)
	if strings.HasSuffix(p, "/") && c != "/" {
		c += "/"
	}
	return c
}

// NewPanel returns the tenant panel of the configuration; rm (may be nil)
// serves the archive pages.
func NewPanel(c config.Config, db *store.DB, w checker.Worker, jm *jobs.Manager, rm *retention.Manager, log *slog.Logger) *panel.Panel {
	// The login limits of panel.New; on PostgreSQL shared by the
	// gateways (H4).
	user, ip := auth.NewLimiter(5, time.Minute), auth.NewLimiter(20, 6*time.Second)
	if c.Database.Driver == config.DatabasePostgres {
		user.Shared, user.Name = db, "login.user"
		ip.Shared, ip.Name = db, "login.ip"
	}
	return panel.New(panel.Options{
		UserLimit: user, IPLimit: ip,
		DB: db, Worker: w, Jobs: jm, InsecureCookies: c.HTTP.InsecureCookies, SyncTimeout: c.HTTP.SyncTimeout.D(),
		BufferTTL: c.Buffer.TTL.D(), BufferMaxTTL: c.Buffer.MaxTTL.D(), Retention: rm, Log: log,
		OIDC: NewOIDC(c, db, log), Origin: Origin(c), ShareURL: ShareURL(c), AuditRetention: c.Audit.Retention.D(),
		Batch: BatchLimits(c),
	})
}

// NewOIDC returns the OIDC client of the configuration.
func NewOIDC(c config.Config, db *store.DB, log *slog.Logger) *oidc.Client {
	return oidc.New(oidc.Options{AllowPrivate: c.OIDC.AllowPrivate, AllowInsecure: c.OIDC.AllowInsecure,
		Timeout: c.OIDC.Timeout.D(), Now: db.Now, Log: log})
}

// Origin returns the scheme, host and port of a tenant's address as
// browsers use it: in subdomain mode {slug}.{base domain}, in path mode
// the host of http.public_url or else of the request; the scheme of
// http.public_url, else https (http with insecure cookies).
func Origin(c config.Config) func(r *http.Request, slug string) string {
	scheme, host, port := "https", "", ""
	if c.HTTP.InsecureCookies {
		scheme = "http"
	}
	if u, err := url.Parse(c.HTTP.PublicURL); err == nil && c.HTTP.PublicURL != "" {
		scheme, host, port = u.Scheme, u.Host, u.Port()
	}
	return func(r *http.Request, slug string) string {
		switch {
		case c.Tenancy.Addressing == "subdomain":
			h := slug + "." + c.Tenancy.BaseDomain
			if port != "" {
				h = net.JoinHostPort(h, port)
			}
			return scheme + "://" + h
		case host != "":
			return scheme + "://" + host
		default:
			return scheme + "://" + r.Host
		}
	}
}

// ShareURL returns the address of a share link of a report: the tenant's
// origin (Origin), in path mode with the slug, and /share/{token}.
func ShareURL(c config.Config) func(r *http.Request, slug, token string) string {
	origin := Origin(c)
	return func(r *http.Request, slug, token string) string {
		u := origin(r, slug)
		if c.Tenancy.Addressing != "subdomain" {
			u += "/" + slug
		}
		return u + "/share/" + token
	}
}

// NewRetention opens the storage providers of the configuration and the
// job buffer (buffer.provider) and returns the retention manager over
// them; its Buffer is the jobs manager's too. The closer closes the
// providers and the buffer, after the managers have stopped.
func NewRetention(c config.Config, db *store.DB, log *slog.Logger) (*retention.Manager, io.Closer, error) {
	reg, err := blob.Open(c.Blob, c.DataDir)
	if err != nil {
		return nil, nil, err
	}
	for _, o := range reg.Overlaps() {
		log.Warn(o + ": the outer place lists what is in the inner one below a slug and counts it, and a tenant of that slug is not deleted; give each provider a place of its own, apart from the data directory")
	}
	keys, err := NewKeys(c, db)
	if err != nil {
		reg.Close()
		return nil, nil, err
	}
	if keys != nil {
		log.Info("archive encrypted at rest", "active_master_key", keys.Master().Active(), "master_keys", len(keys.Master().IDs()))
	}
	bs, err := blob.OpenBuffer(c.Buffer.Provider, c.Blob, c.DataDir)
	if err != nil {
		reg.Close()
		return nil, nil, err
	}
	// The files of a provider are sealed like the archive's; those in
	// data_dir/buffer stay in the clear, next to the database, as before
	// H3.
	var bufKeys *seal.Keys
	if c.Buffer.Provider.Type != "" {
		bufKeys = keys
		log.Info("job buffer in a provider", "type", c.Buffer.Provider.Type, "sealed", keys != nil)
	}
	buf := buffer.New(bs, bufKeys)
	rm := retention.New(retention.Options{DB: db, Blobs: reg, Keys: keys, Buffer: buf, TempDir: c.DataDir, Log: log,
		// On PostgreSQL several gateways share the database: one sweeps.
		Shared: c.Database.Driver == config.DatabasePostgres})
	return rm, closers{reg, buf}, nil
}

// closers closes each of its closers.
type closers []io.Closer

func (cs closers) Close() error {
	var errs []error
	for _, c := range cs {
		errs = append(errs, c.Close())
	}
	return errors.Join(errs...)
}

// NewKeys returns the data keys under the master keys of
// blob.encryption, nil if encryption is off.
func NewKeys(c config.Config, db *store.DB) (*seal.Keys, error) {
	e := c.Blob.Encryption
	if !e.On() {
		return nil, nil
	}
	keys := map[string][]byte{}
	for id, k := range e.MasterKeys {
		s, err := config.Secret(k.Key, k.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("blob.encryption.master_keys.%s: %w", id, err)
		}
		b, err := seal.ParseKey(s)
		if err != nil {
			return nil, fmt.Errorf("blob.encryption.master_keys.%s: %w", id, err)
		}
		keys[id] = b
	}
	m, err := seal.NewMaster(keys, e.Active)
	if err != nil {
		return nil, err
	}
	return seal.NewKeys(db, m), nil
}

// NewAdmin returns the admin panel of the configuration, with the state of
// the job queue and of the worker on its status page, and the workers page
// if w is a worker pool.
func NewAdmin(c config.Config, pn *panel.Panel, w checker.Worker, jm *jobs.Manager) *panel.Admin {
	// The pool (or local worker) behind the profiles' wrapper has the
	// status the admin panel shows.
	for {
		u, ok := w.(interface{ Unwrap() checker.Worker })
		if !ok {
			break
		}
		w = u.Unwrap()
	}
	a := newAdmin(c, pn, w, jm)
	if ws, ok := w.(panel.WorkersStatus); ok {
		a.SetWorkers(ws)
	}
	return a
}

func newAdmin(c config.Config, pn *panel.Panel, w checker.Worker, jm *jobs.Manager) *panel.Admin {
	return pn.Admin(panel.AdminOptions{Address: func(slug string) string {
		if c.Tenancy.Addressing == "subdomain" {
			return slug + "." + c.Tenancy.BaseDomain
		}
		return "/" + slug + "/"
	}, Status: func(context.Context) panel.Status {
		s := panel.Status{Role: c.Role, QueueCap: c.Jobs.Queue, Slots: c.Jobs.Workers}
		if jm != nil {
			s.QueueDepth = jm.Depth()
		}
		if f, ok := w.(interface{ InFlight() int }); ok {
			s.InFlight = f.InFlight()
		}
		return s
	}})
}

// TenantBase returns the prefix of a tenant's paths without a request: /{slug}
// in path mode, nothing in subdomain mode. The callback bodies use it for
// the links of a job.
func TenantBase(c config.Tenancy) func(slug string) string {
	return func(slug string) string {
		if c.Addressing == "subdomain" {
			return ""
		}
		return "/" + slug
	}
}

// NewDeliverer returns the callback deliverer of the configuration.
func NewDeliverer(c config.Config, db *store.DB, jm *jobs.Manager, log *slog.Logger) *callback.Deliverer {
	sched := make([]time.Duration, len(c.Callback.Schedule))
	for i, d := range c.Callback.Schedule {
		sched[i] = d.D()
	}
	// The networks are validated with the configuration.
	allow, _ := callback.ParseNetworks(c.Callback.AllowNetworks)
	deny, _ := callback.ParseNetworks(c.Callback.DenyNetworks)
	// The test deliveries of a tenant are counted across the gateways on
	// PostgreSQL (H4).
	tests := auth.NewLimiter(callback.TestBurst, callback.TestEvery)
	if c.Database.Driver == config.DatabasePostgres {
		tests.Shared, tests.Name = db, "callback.test"
	}
	return callback.New(callback.Options{
		DB: db, Body: api.CallbackBody(jm, TenantBase(c.Tenancy)), BatchBody: api.BatchCallbackBody(TenantBase(c.Tenancy)),
		Policy: callback.Policy{AllowPrivate: c.Callback.AllowPrivate, AllowInsecure: c.Callback.AllowInsecure,
			Allow: allow, Deny: deny},
		Schedule: sched, Timeout: c.Callback.Timeout.D(), Concurrency: c.Callback.Concurrency, TestLimit: tests, Log: log,
	})
}

// NewShared returns the shared entry point of the configuration: it sends
// users on to their tenant's address (/{slug} in path mode, the tenant's
// origin in subdomain mode). delay is panel.SharedOptions.Delay (0: the
// default).
func NewShared(c config.Config, pn *panel.Panel, delay time.Duration) *panel.Shared {
	origin := Origin(c)
	return pn.Shared(panel.SharedOptions{TenantURL: func(r *http.Request, slug string) string {
		if c.Tenancy.Addressing == "subdomain" {
			return origin(r, slug)
		}
		return "/" + slug
	}, Delay: delay})
}

// BatchLimits are the limits of a batch upload of the configuration: each
// file at most http.max_body.
func BatchLimits(c config.Config) batches.Limits {
	return batches.Limits{MaxFiles: c.Jobs.BatchMaxFiles, MaxBytes: int64(c.Jobs.BatchMaxBytes), MaxFile: int64(c.HTTP.MaxBody)}
}

// NewMailPoller returns the e-mail ingestion of the configuration, nil if
// mail.enabled is off. keys seal the mailbox secrets (nil: in the clear).
func NewMailPoller(c config.Config, db *store.DB, jm *jobs.Manager, guard *limits.Guard, keys *seal.Keys, log *slog.Logger) (*mail.Poller, error) {
	if !c.Mail.Enabled {
		return nil, nil
	}
	// The networks are validated with the configuration.
	allow, _ := callback.ParseNetworks(c.Mail.AllowNetworks)
	deny, _ := callback.ParseNetworks(c.Mail.DenyNetworks)
	var providers []*mail.Provider
	for _, name := range mail.Providers {
		o, ok := c.Mail.OAuth[name]
		if !ok {
			continue
		}
		secret, err := config.Secret(o.ClientSecret, o.ClientSecretFile)
		if err != nil {
			return nil, fmt.Errorf("mail.oauth.%s.client_secret: %w", name, err)
		}
		pr, _ := mail.NewProvider(name, o.ClientID, secret, o.Tenant, o.AuthURL, o.TokenURL)
		providers = append(providers, pr)
	}
	return mail.New(mail.Options{
		DB: db, Jobs: jm, Limits: guard, Keys: keys, Log: log,
		Policy:        callback.Policy{AllowPrivate: c.Mail.AllowPrivate, Allow: allow, Deny: deny},
		AllowInsecure: c.Mail.AllowInsecure, Tick: c.Mail.Tick.D(), Timeout: c.Mail.Timeout.D(),
		MinInterval: c.Mail.MinInterval.D(), MaxMessage: int64(c.Mail.MaxMessage), MaxFiles: c.Mail.MaxFiles, MaxMails: c.Mail.MaxMails,
		OAuth: providers,
	}), nil
}

// MailRedirect returns the redirect URI of the mail providers' sign-in
// (mail.oauth): the shared entry point's /mail/oauth, one address for all
// tenants, so the operator registers it once. In path mode it is
// public_url/shared/mail/oauth (without public_url, the request's host);
// in subdomain mode https://base_domain/mail/oauth.
func MailRedirect(c config.Config) func(r *http.Request) string {
	origin := Origin(c)
	return func(r *http.Request) string {
		if c.Tenancy.Addressing == "subdomain" {
			o := origin(r, "x")
			scheme, host, _ := strings.Cut(o, "://")
			return scheme + "://" + strings.TrimPrefix(host, "x.") + "/mail/oauth"
		}
		return origin(r, "") + "/shared/mail/oauth"
	}
}

// NewNotifier returns the e-mail notifications of the tenants, nil if
// notify.smtp_host is empty.
func NewNotifier(c config.Config, db *store.DB, log *slog.Logger) (*notify.Notifier, error) {
	if !c.Notify.Enabled() {
		return nil, nil
	}
	pw, err := config.Secret(c.Notify.Password, c.Notify.PasswordFile)
	if err != nil {
		return nil, fmt.Errorf("notify.password: %w", err)
	}
	n := c.Notify
	return notify.New(notify.Options{
		DB: db, Log: log, Interval: n.Interval.D(), KeyWarning: n.KeyWarning.D(), Timeout: n.Timeout.D(), PanelURL: n.PanelURL,
		SMTP: notify.SMTP{Host: n.SMTPHost, Port: n.SMTPPort, Security: n.Security, Username: n.Username, Password: pw, From: n.From},
	}), nil
}

// ProfileTTL is how long a tenant's rule profile is cached for its
// checks: a change reaches every gateway's checks within it.
const ProfileTTL = 5 * time.Second

// WithProfiles gives the checks of w the tenants' rule profiles in db.
func WithProfiles(w checker.Worker, db *store.DB, ttl time.Duration) checker.Worker {
	if w == nil {
		return nil
	}
	return checker.WithProfiles(w, profiles.Source(db), ttl)
}
