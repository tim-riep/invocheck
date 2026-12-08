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
	"slices"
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

-profile tenants loads several tenants at once for -d (default 30s): a
noisy one with -c clients and three quiet ones with one client each and
a pause between their checks, a burst of -c more clients on quiet-1
after a third of the run, each with sync checks, polled jobs and
callback jobs (-async and -callback, if given, set the noisy tenant's
shares), and prints the latencies and queue waits per tenant. In
this process it creates the tenants and keeps the configured upload
slots and queue places; with -url, the URL holds {tenant} and -keys
gives each tenant's key. Callbacks are received on -callback-listen and
posted by the server to -callback-url (in this process: both on
loopback).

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
	callbacks := fs.Float64("callback", 0, "share of the checks sent as callback jobs (0..1, with -async at most 1)")
	profile := fs.String("profile", "", `"tenants": several tenants with different loads (see above)`)
	keys := fs.String("keys", "", "with -profile and -url: name=key,... of the tenants noisy, quiet-1, quiet-2, quiet-3")
	cbListen := fs.String("callback-listen", "", "address the callbacks are received on (default in this process: 127.0.0.1:0)")
	cbURL := fs.String("callback-url", "", "URL the server posts the callbacks to (default: http://<callback-listen>/cb)")
	large := fs.Int("large", 0, "add a copy of the first invoice with this many more lines to the mix (a large invoice)")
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
	if *profile != "" && *profile != "tenants" {
		fmt.Fprintf(stderr, "invocheck-server loadtest: unknown profile %q\n", *profile)
		return 2
	}
	mix, err := readMix(*invoices)
	if err == nil && *large > 0 {
		var big []byte
		if big, err = loadtest.Enlarge(mix[0].Data, *large); err == nil {
			mix = append(mix, loadtest.Invoice{Name: fmt.Sprintf("%s+%d lines", mix[0].Name, *large), Data: big})
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "invocheck-server loadtest:", err)
		return 1
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	tenants := []string{"load"}
	if *profile != "" {
		tenants = profileTenants
		if *dur == 0 {
			*dur = 30 * time.Second
		}
		*n = 0
	}
	tenantKeys := map[string]string{}
	if *api == "" {
		if *workers > 0 {
			cfg.Jobs.Workers = *workers
		}
		if *cbListen == "" {
			*cbListen = "127.0.0.1:0"
		}
		var done func() error
		*api, tenantKeys, done, err = startInProcess(ctx, cfg, *conc, tenants, *profile != "", stderr)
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
		*key = tenantKeys["load"]
		fmt.Fprintf(stdout, "in-process server: jobs.workers %d, GOMAXPROCS %d\n", cfg.Jobs.Workers, runtime.GOMAXPROCS(0))
	} else if *cpuprofile != "" || *memprofile != "" {
		fmt.Fprintln(stderr, "invocheck-server loadtest: -cpuprofile and -memprofile profile the server in this process; not with -url")
		return 2
	} else if *profile != "" {
		for kv := range strings.SplitSeq(*keys, ",") {
			if k, v, ok := strings.Cut(strings.TrimSpace(kv), "="); ok {
				tenantKeys[k] = v
			}
		}
		for _, t := range tenants {
			if tenantKeys[t] == "" {
				fmt.Fprintf(stderr, "invocheck-server loadtest: -keys lacks the key of %s\n", t)
				return 2
			}
		}
		if !strings.Contains(*api, "{tenant}") {
			fmt.Fprintln(stderr, "invocheck-server loadtest: with -profile, -url holds {tenant}")
			return 2
		}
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
	o := loadtest.Options{
		API: *api, Key: *key, Invoices: mix, Concurrency: *conc, Requests: *n, Duration: *dur,
		Async: *async, Poll: *poll, Language: *lang,
	}
	if *cbListen != "" && (*profile != "" || *callbacks > 0) {
		ln, err := net.Listen("tcp", *cbListen)
		if err != nil {
			fmt.Fprintln(stderr, "invocheck-server loadtest:", err)
			return 1
		}
		o.Callbacks = &loadtest.Receiver{Base: *cbURL}
		if o.Callbacks.Base == "" {
			o.Callbacks.Base = "http://" + ln.Addr().String() + "/cb"
		}
		cbs := &http.Server{Handler: o.Callbacks, ReadHeaderTimeout: 10 * time.Second}
		go cbs.Serve(ln)
		defer cbs.Close()
	}
	if *profile != "" {
		o.Tenants = tenantsProfile(*api, tenantKeys, mix, *conc, *dur, o.Callbacks != nil)
		// -async and -callback, if given, set the noisy tenant's shares.
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "async":
				o.Tenants[0].Async = *async
			case "callback":
				o.Tenants[0].Callback = *callbacks
			}
		})
		fmt.Fprintf(stdout, "profile tenants: %d invoices, noisy with %d clients, 3 quiet tenants, a burst of %d clients on quiet-1, %s\n", len(mix), *conc, *conc, *dur)
	} else {
		if *callbacks > 0 {
			o.Tenants = []loadtest.Tenant{{Name: "", API: *api, Key: *key, Invoices: mix, Clients: *conc, Requests: *n, Async: *async, Callback: *callbacks}}
		}
		fmt.Fprintf(stdout, "%d invoices, %d clients, %.0f%% jobs\n", len(mix), *conc, (*async+*callbacks)*100)
	}
	res, err := loadtest.Run(ctx, o)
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

// profileTenants are the tenants of -profile tenants.
var profileTenants = []string{"noisy", "quiet-1", "quiet-2", "quiet-3"}

// tenantsProfile returns the load of -profile tenants: the noisy tenant
// with conc clients, three quiet ones with one client and a pause of
// 250ms, and a burst of conc clients on quiet-1 after a third of the
// run. Every tenant sends half its checks as jobs, those of the quiet
// tenants and a fifth of the noisy one's with a callback if callbacks
// are received.
func tenantsProfile(api string, keys map[string]string, mix []loadtest.Invoice, conc int, d time.Duration, callbacks bool) []loadtest.Tenant {
	var ts []loadtest.Tenant
	for i, name := range profileTenants {
		t := loadtest.Tenant{Name: name, API: strings.ReplaceAll(api, "{tenant}", name), Key: keys[name], Invoices: mix, Clients: 1, Async: 0.5}
		if i == 0 {
			t.Clients = conc
		} else {
			t.Think = 250 * time.Millisecond
			// Each client starts at another invoice.
			t.Invoices = append(slices.Clone(mix[i%len(mix):]), mix[:i%len(mix)]...)
		}
		if callbacks {
			t.Async, t.Callback = 0.3, 0.2
		}
		if name == "quiet-1" {
			t.Burst = &loadtest.Burst{At: d / 3, Clients: conc, Requests: 4 * conc}
		}
		ts = append(ts, t)
	}
	return ts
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
//
// With keep, the upload slots and the queue places stay as configured, to
// measure them.
func startInProcess(ctx context.Context, cfg config.Config, conc int, tenants []string, keep bool, stderr io.Writer) (api string, keys map[string]string, done func() error, err error) {
	dir, err := os.MkdirTemp("", "invocheck-loadtest-")
	if err != nil {
		return "", nil, nil, err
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
	if !keep {
		cfg.HTTP.MaxUploads = max(cfg.HTTP.MaxUploads, 2*conc)
		cfg.Jobs.Queue = max(cfg.Jobs.Queue, 4*conc)
		cfg.Jobs.TenantQueue = 0
	}
	// The callbacks go to the receiver of the run on loopback.
	cfg.Callback.AllowPrivate, cfg.Callback.AllowInsecure = true, true
	cfg.Tenancy.Addressing = "path"
	keys = map[string]string{}
	var out, msgs strings.Builder
	for _, t := range tenants {
		for _, args := range [][]string{{"tenant", "create", t}, {"apikey", "create", t}} {
			out.Reset()
			if code := command(cfg, args, nil, &out, &msgs); code != 0 {
				os.RemoveAll(dir)
				return "", nil, nil, fmt.Errorf("%s: %s", strings.Join(args, " "), strings.TrimSpace(msgs.String()))
			}
		}
		keys[t] = strings.TrimSpace(out.String())
		// A callback secret (generated), so that it takes callback jobs.
		if code := command(cfg, []string{"tenant", "set-callback-secret", t}, nil, io.Discard, &msgs); code != 0 {
			os.RemoveAll(dir)
			return "", nil, nil, fmt.Errorf("tenant set-callback-secret: %s", strings.TrimSpace(msgs.String()))
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.RemoveAll(dir)
		return "", nil, nil, err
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
			return "", nil, nil, fmt.Errorf("the server stopped: %v", err)
		case <-time.After(100 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			return "", nil, nil, errors.New("the server did not get ready")
		}
	}
	if len(tenants) == 1 {
		return base + "/" + tenants[0] + "/api/v1", keys, done, nil
	}
	return base + "/{tenant}/api/v1", keys, done, nil
}

func writeHeapProfile(name string) error {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	defer f.Close()
	return pprof.Lookup("allocs").WriteTo(f, 0)
}
