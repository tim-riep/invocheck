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
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/loadtest"
)

const loadtestUsage = `usage: invocheck-server loadtest [flags]

Fires concurrent sync checks and jobs with a mix of invoices and prints
their rate and latencies. With -url it loads a running server (a compose
stack); without, it starts a server of its own in this process, with the
configuration given (-config) but a temporary data_dir, a tenant "load",
and no rate limits or quotas, and can profile it.

flags:
`

// loadtestCmd runs `invocheck-server loadtest`.
func loadtestCmd(cfg config.Config, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("loadtest", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, loadtestUsage)
		fs.PrintDefaults()
	}
	api := fs.String("url", "", "base URL of a tenant's API, e.g. http://localhost:8080/acme/api/v1 (default: a server in this process)")
	key := fs.String("key", os.Getenv("INVOCHECK_LOADTEST_KEY"), "the tenant's API key with -url; also INVOCHECK_LOADTEST_KEY")
	invoices := fs.String("invoices", "tests/scenarios/*/valid-*.xml,tests/scenarios/*/invalid-*.xml", "comma-separated globs of the invoices of the mix")
	conc := fs.Int("c", 8, "clients at once")
	n := fs.Int("n", 200, "checks in all (0: until -d)")
	dur := fs.Duration("d", 0, "run at most this long (0: until -n)")
	async := fs.Float64("async", 0.5, "share of the checks sent as jobs and polled (0..1)")
	poll := fs.Duration("poll", 50*time.Millisecond, "poll interval of a job")
	lang := fs.String("lang", "", "language of the reports (default: the server's)")
	workers := fs.Int("workers", 0, "in this process: jobs.workers, the checks run at once (0: the configuration's)")
	cpuprofile := fs.String("cpuprofile", "", "in this process: write a CPU profile of the run to this file")
	memprofile := fs.String("memprofile", "", "in this process: write an allocation profile of the run to this file")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fs.Usage()
		return 2
	}
	mix, err := readMix(*invoices)
	if err != nil {
		fmt.Fprintln(stderr, "invocheck-server loadtest:", err)
		return 1
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if *api == "" {
		if *workers > 0 {
			cfg.Jobs.Workers = *workers
		}
		var done func() error
		*api, *key, done, err = startInProcess(ctx, cfg, *conc, stderr)
		if err != nil {
			fmt.Fprintln(stderr, "invocheck-server loadtest:", err)
			return 1
		}
		defer func() {
			stop()
			if err := done(); err != nil {
				fmt.Fprintln(stderr, "invocheck-server loadtest: server:", err)
			}
		}()
		fmt.Fprintf(stdout, "in-process server: jobs.workers %d, GOMAXPROCS %d\n", cfg.Jobs.Workers, runtime.GOMAXPROCS(0))
	} else if *cpuprofile != "" || *memprofile != "" {
		fmt.Fprintln(stderr, "invocheck-server loadtest: -cpuprofile and -memprofile profile the server in this process; not with -url")
		return 2
	}
	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		if err != nil {
			fmt.Fprintln(stderr, "invocheck-server loadtest:", err)
			return 1
		}
		defer f.Close()
		if err := pprof.StartCPUProfile(f); err != nil {
			fmt.Fprintln(stderr, "invocheck-server loadtest:", err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "%d invoices, %d clients, %.0f%% jobs\n", len(mix), *conc, *async*100)
	res, err := loadtest.Run(ctx, loadtest.Options{
		API: *api, Key: *key, Invoices: mix, Concurrency: *conc, Requests: *n, Duration: *dur,
		Async: *async, Poll: *poll, Language: *lang,
	})
	if *cpuprofile != "" {
		pprof.StopCPUProfile()
	}
	if err != nil {
		fmt.Fprintln(stderr, "invocheck-server loadtest:", err)
		return 2
	}
	if *memprofile != "" {
		if err := writeHeapProfile(*memprofile); err != nil {
			fmt.Fprintln(stderr, "invocheck-server loadtest:", err)
			return 1
		}
	}
	res.Write(stdout)
	return 0
}

// readMix reads the invoices the globs name.
func readMix(globs string) ([]loadtest.Invoice, error) {
	var mix []loadtest.Invoice
	for g := range strings.SplitSeq(globs, ",") {
		if g = strings.TrimSpace(g); g == "" {
			continue
		}
		names, err := filepath.Glob(g)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			b, err := os.ReadFile(name)
			if err != nil {
				return nil, err
			}
			mix = append(mix, loadtest.Invoice{Name: name, Data: b})
		}
	}
	if len(mix) == 0 {
		return nil, fmt.Errorf("no invoices match %q (run it in the repository's root, or give -invoices)", globs)
	}
	return mix, nil
}

// startInProcess serves cfg with a temporary data_dir, a tenant "load"
// and its key, and without the limits that would only measure themselves:
// the per-key rate, the tenant limits, too few upload slots. done stops
// waiting for the server once ctx is cancelled and removes the data_dir.
func startInProcess(ctx context.Context, cfg config.Config, conc int, stderr io.Writer) (api, key string, done func() error, err error) {
	dir, err := os.MkdirTemp("", "invocheck-loadtest-")
	if err != nil {
		return "", "", nil, err
	}
	cfg.DataDir = dir
	// Nothing of it leaves the process, also with the configuration of a
	// production gateway: no remote workers and no measurement server
	// (they would count the checks of the tenant "load", id 1, as the
	// checks of the real tenant with that id), no storage provider but
	// the temporary directory's, no metrics listener.
	cfg.Role = config.RoleAllInOne
	cfg.Workers.Remote, cfg.Workers.Local = nil, false
	cfg.Measurement.URL = ""
	cfg.Blob = config.Default().Blob
	cfg.Metrics.Listen = ""
	cfg.HTTP.RatePerKey = 0
	cfg.TenantLimits = config.TenantLimits{}
	cfg.HTTP.MaxUploads = max(cfg.HTTP.MaxUploads, 2*conc)
	cfg.Jobs.Queue = max(cfg.Jobs.Queue, 4*conc)
	cfg.Jobs.TenantQueue = 0
	cfg.Tenancy.Addressing = "path"
	var out, msgs strings.Builder
	for _, args := range [][]string{{"tenant", "create", "load"}, {"apikey", "create", "load"}} {
		out.Reset()
		if code := command(cfg, args, nil, &out, &msgs); code != 0 {
			os.RemoveAll(dir)
			return "", "", nil, fmt.Errorf("%s: %s", strings.Join(args, " "), strings.TrimSpace(msgs.String()))
		}
	}
	key = strings.TrimSpace(out.String())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.RemoveAll(dir)
		return "", "", nil, err
	}
	log := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	errc := make(chan error, 1)
	go func() { errc <- serve(ctx, cfg, log, ln) }()
	done = func() error {
		err := <-errc
		os.RemoveAll(dir)
		return err
	}
	// The checks begin once the checker is compiled: they would measure
	// the start otherwise.
	base := "http://" + ln.Addr().String()
	for deadline := time.Now().Add(5 * time.Minute); ; {
		resp, err := http.Get(base + "/readyz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		select {
		case err := <-errc:
			os.RemoveAll(dir)
			return "", "", nil, fmt.Errorf("the server stopped: %v", err)
		case <-time.After(100 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			return "", "", nil, errors.New("the server did not get ready")
		}
	}
	return base + "/load/api/v1", key, done, nil
}

func writeHeapProfile(name string) error {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return pprof.Lookup("allocs").WriteTo(f, 0)
}
