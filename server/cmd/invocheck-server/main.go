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

// serve runs the all-in-one role until ctx is done. If ln is nil it
// listens on cfg.HTTP.Listen.
func serve(ctx context.Context, cfg config.Config, log *slog.Logger, ln net.Listener) error {
	if cfg.Role == config.RoleMeasurement {
		return serveMeasurement(ctx, cfg, log, ln)
	}
	start := time.Now()
	w, err := checker.NewLocal(invocheck.Options{MaxInputSize: int64(cfg.HTTP.MaxBody), SkipHTML: true}, cfg.Jobs.Workers)
	if err != nil {
		return err
	}
	defer w.Close()
	log.Info("checker ready", "duration", time.Since(start), "workers", cfg.Jobs.Workers)
	stats, ob, closeMeasure, err := measurement(ctx, cfg, w, log)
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
		Queue: cfg.Jobs.Queue, CheckTimeout: cfg.Jobs.CheckTimeout.D(), MaxAttempts: cfg.Jobs.MaxAttempts,
		TTL: cfg.Buffer.TTL.D(), Sweep: cfg.Buffer.Sweep.D(), KeepExpired: cfg.Buffer.KeepExpired.D(),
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
		Log: log,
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
	w.Measure(ob, name, log)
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
