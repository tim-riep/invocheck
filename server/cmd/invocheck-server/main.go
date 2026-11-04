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
	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/measure"
	"github.com/tim-riep/invocheck/server/measure/outbox"
	"github.com/tim-riep/invocheck/server/proxy"
	"github.com/tim-riep/invocheck/server/workerapi"
)

func main() {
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
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	if err := serve(ctx, cfg, log, nil); err != nil {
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
		log.Info("checker ready", "duration", time.Since(start), "workers", cfg.Jobs.Workers)
	}
	var w checker.Worker = lw
	var pool *proxy.Pool
	if cfg.Role == config.RoleGateway {
		pool = newPool(cfg, lw, log)
		pool.Start(ctx)
		w = pool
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
	jm := jobs.New(jobs.Options{
		DB: db, Worker: w, Dir: filepath.Join(cfg.DataDir, "buffer"), Runners: cfg.Jobs.Workers,
		Queue: cfg.Jobs.Queue, TenantQueue: cfg.Jobs.TenantQueue, CheckTimeout: cfg.Jobs.CheckTimeout.D(), MaxAttempts: cfg.Jobs.MaxAttempts,
		NoWorkerWait: cfg.Jobs.NoWorkerWait.D(), TTL: cfg.Buffer.TTL.D(), MaxTTL: cfg.Buffer.MaxTTL.D(), Sweep: cfg.Buffer.Sweep.D(), KeepExpired: cfg.Buffer.KeepExpired.D(),
		Ended: func() { dl.Notify() }, Done: rm.Enqueue, Log: log,
	})
	dl = app.NewDeliverer(cfg, db, jm, log)
	// Attempts in flight finish (bounded by callback.timeout); the rest
	// waits in the table for the next start.
	dl.Start(ctx)
	defer dl.Wait()
	// The runners take no new job once ctx is done; the HTTP shutdown and
	// the jobs in flight share the grace period.
	if err := jm.Start(ctx); err != nil {
		return err
	}
	defer jm.Stop(cfg.HTTP.ShutdownTimeout.D())
	pn := app.NewPanel(cfg, db, w, jm, rm, log)
	go pn.Sweep(ctx, time.Hour)
	adm := app.NewAdmin(cfg, pn, w, jm)
	adm.SetStats(stats)
	adm.SetOutbox(ob)
	var ready func() error
	if pool != nil {
		ready = pool.Ready
	}
	h := app.New(cfg, app.Deps{
		Worker:    w,
		Jobs:      jm,
		Callbacks: dl,
		Directory: app.DBDirectory{DB: db, Log: log},
		Keys:      db,
		Panel:     pn,
		Admin:     adm,
		Shared:    app.NewShared(cfg, pn, 0),
		Health: func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			return db.Ping(ctx)
		},
		Ready: ready,
		Log:   log,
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
	_, _, closeMeasure, err := measurement(ctx, cfg, lw, log)
	if err != nil {
		return err
	}
	defer closeMeasure()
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
	srv := httpx.NewServer(cfg.HTTP, httpx.Middleware(root, log, int64(cfg.HTTP.MaxBody)), log)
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
		ms, err := measure.Open(ctx, filepath.Join(cfg.DataDir, "measure.db"))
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

// serveMeasurement runs the measurement role: the ingest and statistics
// API and /healthz on measurement.listen (or ln), nothing else.
func serveMeasurement(ctx context.Context, cfg config.Config, log *slog.Logger, ln net.Listener) error {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	ms, err := measure.Open(ctx, filepath.Join(cfg.DataDir, "measure.db"))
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
	srv := httpx.NewServer(cfg.HTTP, httpx.Middleware(root, log, measure.MaxBatchBytes), log)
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
