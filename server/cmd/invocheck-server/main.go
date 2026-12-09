// Command invocheck-server is the HTTP server of invocheck: it checks
// e-invoices for several tenants.
//
//	invocheck-server -config /etc/invocheck/server.yaml
//	invocheck-server -config server.yaml -print-config
//	invocheck-server -healthcheck http://127.0.0.1:8080/healthz
//	invocheck-server -config server.yaml tenant create acme
//
// The subcommands manage the database (data_dir/main.db): admin
// create-admin, tenant create|disable|enable|list, user create, apikey
// create|list|revoke. Run "invocheck-server help" for their flags.
//
// Every key of the configuration can be set by an environment variable
// INVOCHECK_<KEY PATH>, see the package config.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/app"
	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/limits"
	"github.com/tim-riep/invocheck/server/measure"
	"github.com/tim-riep/invocheck/server/measure/outbox"
	"github.com/tim-riep/invocheck/server/metrics"
	"github.com/tim-riep/invocheck/server/proxy"
	"github.com/tim-riep/invocheck/server/rulebox"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/workerapi"
)

func main() {
	// A child that runs a tenant's own rules (rulebox) does only that.
	if rulebox.IsChild() {
		os.Exit(rulebox.Child())
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("invocheck-server", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("config", os.Getenv("INVOCHECK_CONFIG"), "configuration file (YAML); also INVOCHECK_CONFIG")
	printConfig := fs.Bool("print-config", false, "print the effective configuration, secrets masked, and exit")
	healthcheck := fs.String("healthcheck", "", "GET this URL and exit 0 if it answers 200 (for container health checks)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: invocheck-server [flags] [command ...]\n\nflags:")
		fs.PrintDefaults()
		fmt.Fprint(stderr, commandsUsage)
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *healthcheck != "" {
		return probe(*healthcheck, stderr)
	}
	cfg, err := config.Load(*path, nil)
	if err != nil {
		fmt.Fprintln(stderr, "invocheck-server:", err)
		return 1
	}
	// A variable that is no key is ignored by Load: name it, so a typo
	// does not leave a setting at its default unnoticed.
	unknown := config.UnknownEnv(*path, os.Environ())
	if fs.NArg() > 0 || *printConfig {
		for _, n := range unknown {
			fmt.Fprintf(stderr, "invocheck-server: warning: %s is no configuration key and is ignored\n", n)
		}
	}
	if fs.NArg() > 0 {
		return command(cfg, fs.Args(), os.Stdin, stdout, stderr)
	}
	if *printConfig {
		b, err := cfg.Print()
		if err != nil {
			fmt.Fprintln(stderr, "invocheck-server:", err)
			return 1
		}
		stdout.Write(b)
		return 0
	}
	log := newLogger(cfg.Log, stderr)
	for _, n := range unknown {
		log.Warn("environment variable is no configuration key and is ignored", "name", n)
	}
	// The tenants' own rules run in child processes of this binary,
	// bounded in memory (review BT2).
	if exe, err := os.Executable(); err == nil {
		checker.SetRuleRunner(rulebox.New(exe, 0, 0))
	} else {
		log.Error("the rules of the profiles run in this process, unbounded in memory", "error", err.Error())
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	ln, err := activatedListener()
	if err != nil {
		log.Error("server stopped", "error", err.Error())
		return 1
	}
	if ln != nil {
		log.Info("socket activation", "addr", ln.Addr().String())
	}
	if err := serve(ctx, cfg, log, ln); err != nil {
		log.Error("server stopped", "error", err.Error())
		return 1
	}
	return 0
}

// serve runs the role of cfg until ctx is done: all-in-one and gateway
// here, the others in serveMeasurement and serveWorker. If ln is nil it
// listens on the role's address.
func serve(ctx context.Context, cfg config.Config, log *slog.Logger, ln net.Listener) error {
	switch cfg.Role {
	case config.RoleMeasurement:
		return serveMeasurement(ctx, cfg, log, ln)
	case config.RoleWorker:
		return serveWorker(ctx, cfg, log, ln)
	}
	reg, stopMetrics, err := startMetrics(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer stopMetrics()
	// The local worker: always in all-in-one, with workers.local in a
	// gateway.
	var lw *checker.LocalWorker
	if cfg.Role == config.RoleAllInOne || cfg.Workers.Local {
		start := time.Now()
		var err error
		lw, err = checker.NewLocal(checkerOptions(cfg), cfg.Jobs.Workers)
		if err != nil {
			return err
		}
		defer lw.Close()
		if reg != nil {
			lw.Instrument(reg)
		}
		log.Info("checker ready", "duration", time.Since(start), "workers", cfg.Jobs.Workers)
	}
	var w checker.Worker = lw
	var pool *proxy.Pool
	if cfg.Role == config.RoleGateway {
		pool = newPool(cfg, lw, log)
		pool.Start(ctx)
		w = pool
		if reg != nil {
			app.InstrumentPool(reg, pool)
		}
	}
	stats, ob, closeMeasure, err := measurement(ctx, cfg, lw, log)
	if err != nil {
		return err
	}
	defer closeMeasure()
	db, err := openDB(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	// On PostgreSQL the server keeps the database's time (leases are
	// compared across the gateways); a large offset is worth fixing.
	if off := db.ClockOffset(); off > 2*time.Second || off < -2*time.Second {
		log.Warn("this machine's clock is off the database server's; the server keeps the database's time", "offset", off.Round(time.Millisecond).String())
	}
	if reg != nil {
		app.InstrumentOutbox(reg, ob)
		app.InstrumentRetention(reg, db)
	}
	if cfg.HTTP.InsecureCookies {
		log.Warn("http.insecure_cookies is on: panel cookies are sent without Secure; use this for development over plain HTTP only")
	}
	tenants, err := db.Tenants(ctx)
	if err != nil {
		return err
	}
	if len(tenants) == 0 {
		log.Warn("no tenants yet; create one with: invocheck-server tenant create SLUG")
	}
	rm, blobs, err := app.NewRetention(cfg, db, log)
	if err != nil {
		return err
	}
	defer blobs.Close()
	// Archivings in flight finish; the next start's sweep archives the
	// jobs that were waiting.
	rctx, rcancel := context.WithCancel(ctx)
	defer rm.Wait()
	defer rcancel()
	rm.Start(rctx)
	var dl *callback.Deliverer
	guard := limits.New(db, nil, log)
	tl := cfg.TenantLimits
	if cfg.Database.Driver == config.DatabasePostgres {
		guard.Share() // the requests a minute and the checks at once across the gateways
	}
	guard.SetDefaults(store.Limits{Concurrent: tl.Concurrent, PerMinute: tl.PerMinute, MaxUpload: int64(tl.MaxUpload), DailyQuota: tl.DailyQuota})
	if reg != nil {
		guard.Instrument(reg)
	}
	// The checks of the tenants' requests carry their rule profiles.
	pw := app.WithProfiles(w, db, app.ProfileTTL)
	jm := jobs.New(jobs.Options{
		DB: db, Worker: pw, Buffer: rm.Buffer(), Dir: filepath.Join(cfg.DataDir, "buffer"), Runners: cfg.Jobs.Workers,
		Queue: cfg.Jobs.Queue, TenantQueue: cfg.Jobs.TenantQueue, CheckTimeout: cfg.Jobs.CheckTimeout.D(), MaxAttempts: cfg.Jobs.MaxAttempts,
		NoWorkerWait: cfg.Jobs.NoWorkerWait.D(), TTL: cfg.Buffer.TTL.D(), MaxTTL: cfg.Buffer.MaxTTL.D(), Sweep: cfg.Buffer.Sweep.D(), KeepExpired: cfg.Buffer.KeepExpired.D(),
		Ended: func() { dl.Notify() }, Done: rm.Enqueue, Slots: guard.Claims(), Refund: guard.RefundJob, Log: log,
		// On PostgreSQL several gateways may share the queue (H2); a
		// SQLite database has only this process.
		Shared: cfg.Database.Driver == config.DatabasePostgres,
	})
	dl = app.NewDeliverer(cfg, db, jm, log)
	guard.OnRelease(jm.Wake)
	var hm *metrics.HTTP
	if reg != nil {
		dl.Instrument(reg)
		app.InstrumentJobs(reg, db, jm, cfg.Jobs.Queue)
		hm = metrics.NewHTTP(reg, cfg.Metrics.MaxTenants)
	}
	// Attempts in flight finish (bounded by callback.timeout); the rest
	// waits in the table for the next start.
	dl.Start(ctx)
	defer dl.Wait()
	// The runners take no new job once ctx is done; the HTTP shutdown and
	// the jobs in flight share the grace period.
	// The check slots taken across the gateways stay live until the jobs
	// in flight ended, then go (the deferred calls run in reverse).
	sctx, scancel := context.WithCancel(context.WithoutCancel(ctx))
	slotsKept := make(chan struct{})
	go func() { guard.KeepSlots(sctx); close(slotsKept) }()
	defer func() { scancel(); <-slotsKept }()
	if err := jm.Start(ctx); err != nil {
		return err
	}
	defer jm.Stop(cfg.HTTP.ShutdownTimeout.D())
	pn := app.NewPanel(cfg, db, pw, jm, rm, log)
	pn.SetLimits(guard)
	pn.SetCallbacks(dl)
	keys, err := app.NewKeys(cfg, db)
	if err != nil {
		return err
	}
	mp, err := app.NewMailPoller(cfg, db, jm, guard, keys, log)
	if err != nil {
		return err
	}
	if mp != nil {
		// A poll in flight ends with ctx; the jobs it queued wait in the
		// table.
		defer mp.Wait()
		mp.Start(ctx)
		pn.SetMail(mp, app.MailRedirect(cfg))
		if len(mp.OAuthProviders()) > 0 {
			log.Info("mail: OAuth2 sign-in of mailboxes", "redirect_uri", app.MailRedirect(cfg)(&http.Request{Host: "<request host>"}))
		}
	}
	nt, err := app.NewNotifier(cfg, db, log)
	if err != nil {
		return err
	}
	if nt != nil {
		defer nt.Wait()
		nt.Start(ctx)
		pn.SetNotify(nt)
		// Forwards of submissions that failed are tried again.
		go pn.ForwardLoop(ctx, time.Minute)
		// The tenants' automatic report mails of invalid checks.
		go pn.AutoMailLoop(ctx, time.Minute)
	}
	go pn.Sweep(ctx, time.Hour)
	adm := app.NewAdmin(cfg, pn, w, jm)
	adm.SetStats(stats)
	adm.SetOutbox(ob)
	var ready func() error
	if pool != nil {
		ready = pool.Ready
	}
	var rates auth.RateStore
	if cfg.Database.Driver == config.DatabasePostgres {
		rates = db
	}
	h := app.New(cfg, app.Deps{
		Worker:      pw,
		Profiles:    db,
		Shares:      db,
		Notify:      nt,
		ReportMails: db,
		Handled:     db,
		Jobs:        jm,
		Callbacks:   dl,
		Directory:   app.DBDirectory{DB: db, Log: log},
		Keys:        db,
		Rates:       rates,
		Panel:       pn,
		Admin:       adm,
		Shared:      app.NewShared(cfg, pn, 0),
		Health: func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			return db.Ping(ctx)
		},
		Ready:   ready,
		Metrics: hm,
		Limits:  guard,
		Log:     log,
	})
	srv := httpx.NewServer(cfg.HTTP, h, log)
	if ln == nil {
		if ln, err = net.Listen("tcp", cfg.HTTP.Listen); err != nil {
			return err
		}
	}
	log.Info("listening", "addr", ln.Addr().String(), "role", cfg.Role, "addressing", cfg.Tenancy.Addressing, "tenants", len(tenants))
	err = httpx.Serve(ctx, srv, ln, cfg.HTTP.ShutdownTimeout.D())
	log.Info("shut down", "error", errString(err))
	return err
}

// checkerOptions are the options of the library for the checks of this
// process: the input limits of http.max_body and http.max_nodes; the HTML
// report is built per request.
func checkerOptions(cfg config.Config) invocheck.Options {
	return invocheck.Options{MaxInputSize: int64(cfg.HTTP.MaxBody), MaxNodes: cfg.HTTP.MaxNodes, SkipHTML: true}
}

// newPool returns the gateway's worker pool: the remote workers of
// workers.remote and, if lw is not nil, the local worker.
func newPool(cfg config.Config, lw *checker.LocalWorker, log *slog.Logger) *proxy.Pool {
	var ms []proxy.Member
	if lw != nil {
		ms = append(ms, proxy.Local{Worker: lw})
	}
	client := &http.Client{Transport: &http.Transport{
		Proxy: nil, MaxIdleConnsPerHost: 32, IdleConnTimeout: 90 * time.Second,
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: cfg.Workers.CheckTimeout.D() + 5*time.Second,
	}}
	for _, u := range cfg.Workers.Remote {
		ms = append(ms, &proxy.RemoteWorker{URL: strings.TrimSuffix(u, "/"), Secret: cfg.Workers.SharedSecret, Client: client})
	}
	log.Info("worker pool", "remote", len(cfg.Workers.Remote), "local", lw != nil, "attempts", cfg.Workers.Attempts)
	return proxy.New(proxy.Options{
		Members: ms, Interval: cfg.Workers.HealthInterval.D(), Attempts: cfg.Workers.Attempts,
		Timeout: cfg.Workers.CheckTimeout.D(), Log: log,
	})
}

// serveWorker runs the worker role: the internal API on workers.listen
// (or ln) and a plain /healthz; the checks are reported through the
// outbox to measurement.url.
func serveWorker(ctx context.Context, cfg config.Config, log *slog.Logger, ln net.Listener) error {
	start := time.Now()
	lw, err := checker.NewLocal(checkerOptions(cfg), cfg.Workers.Slots)
	if err != nil {
		return err
	}
	defer lw.Close()
	log.Info("checker ready", "duration", time.Since(start), "slots", cfg.Workers.Slots)
	reg, stopMetrics, err := startMetrics(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer stopMetrics()
	var hm *metrics.HTTP
	if reg != nil {
		lw.Instrument(reg)
		hm = metrics.NewHTTP(reg, 0)
	}
	_, ob, closeMeasure, err := measurement(ctx, cfg, lw, log)
	if err != nil {
		return err
	}
	defer closeMeasure()
	if reg != nil {
		app.InstrumentOutbox(reg, ob)
	}
	api := workerapi.Handler(workerapi.Options{Worker: lw, Secret: cfg.Workers.SharedSecret, Slots: cfg.Workers.Slots, MaxBody: int64(cfg.HTTP.MaxBody),
		// The upload slots are taken after the secret is checked.
		Uploads: httpx.LimitUploads(cfg.HTTP.MaxUploads), Log: log})
	health := httpx.Healthz(nil)
	root := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/healthz":
			health.ServeHTTP(rw, r)
		case strings.HasPrefix(r.URL.Path, "/internal/"):
			api.ServeHTTP(rw, r)
		default:
			httpx.Error(rw, http.StatusNotFound, "not_found", "not found")
		}
	})
	srv := httpx.NewServer(cfg.HTTP, httpx.Middleware(hm.Middleware(internalRoute, root), log, int64(cfg.HTTP.MaxBody)), log)
	if ln == nil {
		if ln, err = net.Listen("tcp", cfg.Workers.Listen); err != nil {
			return err
		}
	}
	log.Info("listening", "addr", ln.Addr().String(), "role", cfg.Role, "slots", cfg.Workers.Slots)
	err = httpx.Serve(ctx, srv, ln, cfg.HTTP.ShutdownTimeout.D())
	log.Info("shut down", "error", errString(err))
	return err
}

// measurement makes the local worker record its checks through the
// outbox (data_dir/outbox.db), which delivers them in batches to the
// measurement database of this process or, with measurement.url, to the
// measurement server. It returns the source of the admin panel's
// statistics, the outbox for its measurement page and a function that
// closes what it opened.
func measurement(ctx context.Context, cfg config.Config, w *checker.LocalWorker, log *slog.Logger) (measure.Source, *outbox.Outbox, func(), error) {
	name, _ := os.Hostname()
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, nil, nil, err
	}
	var src measure.Source
	var sink outbox.Sink
	closeStore := func() {}
	if cfg.Measurement.URL != "" {
		c := &measure.Client{URL: cfg.Measurement.URL, Secret: cfg.Measurement.SharedSecret}
		src, sink = c, c
	} else {
		ms, err := openMeasure(ctx, cfg)
		if err != nil {
			return nil, nil, nil, err
		}
		ms.KeepEvents(ctx, cfg.Measurement.KeepEvents.D(), time.Hour, log)
		src, sink, closeStore = ms, outbox.SinkFunc(ms.Ingest), func() { ms.Close() }
	}
	m := cfg.Measurement
	ob, err := outbox.Open(ctx, filepath.Join(cfg.DataDir, "outbox.db"), sink, outbox.Options{
		Source: name, BatchSize: m.BatchSize, Interval: m.BatchInterval.D(), MaxAge: m.MaxAge.D(), MaxEvents: m.MaxEvents, Log: log,
	})
	if err != nil {
		closeStore()
		return nil, nil, nil, err
	}
	if w != nil {
		w.Measure(ob, name, log)
	}
	ob.Start(ctx)
	return src, ob, func() {
		// A last batch of what is open, sent if the sink answers soon;
		// the rest waits in outbox.db for the next start.
		if err := ob.Close(10 * time.Second); err != nil {
			log.Error("closing the measurement outbox", "error", err.Error())
		}
		closeStore()
	}, nil
}

// openMeasure opens the measurement database of measurement.database:
// data_dir/measure.db or PostgreSQL (HA milestone H7).
func openMeasure(ctx context.Context, cfg config.Config) (*measure.Store, error) {
	if d := cfg.Measurement.Database; d.Driver == config.DatabasePostgres {
		dsn, err := config.Secret(d.DSN, d.DSNFile)
		if err != nil {
			return nil, fmt.Errorf("measurement.database.dsn: %w", err)
		}
		return measure.OpenPostgres(ctx, dsn)
	}
	return measure.Open(ctx, filepath.Join(cfg.DataDir, "measure.db"))
}

// serveMeasurement runs the measurement role: the ingest and statistics
// API and /healthz on measurement.listen (or ln), nothing else.
func serveMeasurement(ctx context.Context, cfg config.Config, log *slog.Logger, ln net.Listener) error {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	reg, stopMetrics, err := startMetrics(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer stopMetrics()
	var hm *metrics.HTTP
	if reg != nil {
		hm = metrics.NewHTTP(reg, 0)
	}
	ms, err := openMeasure(ctx, cfg)
	if err != nil {
		return err
	}
	defer ms.Close()
	pctx, stopPrune := context.WithCancel(ctx)
	defer stopPrune()
	ms.KeepEvents(pctx, cfg.Measurement.KeepEvents.D(), time.Hour, log)
	api := measure.Handler(ms, cfg.Measurement.SharedSecret, log)
	health := httpx.Healthz(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return ms.Ping(ctx)
	})
	root := http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/healthz":
			health.ServeHTTP(rw, r)
		case strings.HasPrefix(r.URL.Path, "/measure/"):
			api.ServeHTTP(rw, r)
		default:
			httpx.Error(rw, http.StatusNotFound, "not_found", "not found")
		}
	})
	srv := httpx.NewServer(cfg.HTTP, httpx.Middleware(hm.Middleware(internalRoute, root), log, measure.MaxBatchBytes), log)
	if ln == nil {
		if ln, err = net.Listen("tcp", cfg.Measurement.Listen); err != nil {
			return err
		}
	}
	log.Info("listening", "addr", ln.Addr().String(), "role", cfg.Role)
	err = httpx.Serve(ctx, srv, ln, cfg.HTTP.ShutdownTimeout.D())
	log.Info("shut down", "error", errString(err))
	return err
}

// internalRoute is the route label of a request to a worker or the
// measurement server: the first two segments of an internal path
// ("/internal/v1", "/measure/v1"), healthz, or unknown.
func internalRoute(r *http.Request) string {
	p := r.URL.Path
	switch {
	case p == "/healthz":
		return "healthz"
	case strings.HasPrefix(p, "/internal/v1/check"):
		return "internal_check"
	case strings.HasPrefix(p, "/internal/"):
		return "internal_other"
	case strings.HasPrefix(p, "/measure/"):
		return "measure"
	}
	return "unknown"
}

// metricsListening, if set, is told the role and the address of each
// metrics listener (tests).
var metricsListening func(role, addr string)

// startMetrics starts the metrics listener of metrics.listen and returns
// its registry, or nil without one. stop shuts the listener down.
func startMetrics(ctx context.Context, cfg config.Config, log *slog.Logger) (reg *metrics.Registry, stop func(), err error) {
	if cfg.Metrics.Listen == "" {
		return nil, func() {}, nil
	}
	token, err := config.Secret(cfg.Metrics.Token, cfg.Metrics.TokenFile)
	if err != nil {
		return nil, nil, fmt.Errorf("metrics.token_file: %w", err)
	}
	if cfg.Metrics.TokenFile != "" && len(token) < 16 {
		return nil, nil, errors.New("metrics.token_file: the token must have at least 16 characters")
	}
	ln, err := net.Listen("tcp", cfg.Metrics.Listen)
	if err != nil {
		return nil, nil, err
	}
	reg = metrics.NewRegistry()
	mux := http.NewServeMux()
	mux.Handle("/metrics", reg.Handler(token, 10*time.Second))
	mux.Handle("/healthz", httpx.Healthz(nil))
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute, ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn)}
	if token == "" {
		log.Warn("metrics are served without a token: keep metrics.listen on an internal network", "addr", ln.Addr().String())
	} else {
		log.Info("metrics listening", "addr", ln.Addr().String())
	}
	if metricsListening != nil {
		metricsListening(cfg.Role, ln.Addr().String())
	}
	mctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		httpx.Serve(mctx, srv, ln, time.Second)
	}()
	return reg, func() { cancel(); <-done }, nil
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func newLogger(c config.Log, w io.Writer) *slog.Logger {
	var level slog.Level
	level.UnmarshalText([]byte(c.Level))
	opts := &slog.HandlerOptions{Level: level}
	if c.Format == "text" {
		return slog.New(slog.NewTextHandler(w, opts))
	}
	return slog.New(slog.NewJSONHandler(w, opts))
}

// probe is the health check of a container image without a shell.
func probe(url string, stderr io.Writer) int {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		fmt.Fprintln(stderr, "healthcheck:", err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(stderr, "healthcheck:", resp.Status)
		return 1
	}
	return 0
}
