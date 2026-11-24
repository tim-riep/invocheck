// Package loadtest fires many concurrent checks at the API of a tenant and
// measures them: synchronous checks (POST /check) and jobs that are polled
// until they end (POST /jobs, GET /jobs/{id}), with a mix of invoices. It
// is what `invocheck-server loadtest` runs, against a server of its own in
// the process or against one already running (a compose stack).
package loadtest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
)

// Invoice is one document of the mix.
type Invoice struct {
	Name string
	Data []byte
}

// Options say what to fire.
type Options struct {
	// API is the base URL of the tenant's API, e.g.
	// http://localhost:8080/acme/api/v1.
	API string
	// Key is the tenant's API key.
	Key string
	// Invoices are the mix; each request takes the next one of its client.
	Invoices []Invoice
	// Concurrency is the number of clients, each with one request (or
	// one job until it ends) at a time.
	Concurrency int
	// Requests ends the run after this many checks; Duration after this
	// long. With both, whichever comes first; with neither, 100 checks.
	Requests int
	Duration time.Duration
	// Async is the share of the checks sent as jobs (0..1); the rest is
	// synchronous.
	Async float64
	// Poll is the interval at which a job is polled (default 50ms).
	Poll time.Duration
	// Language of the reports, "de" or "en" (default: the server's).
	Language string
	// Client sends the requests (default: a client with enough idle
	// connections for Concurrency).
	Client *http.Client
	// Seed makes the choice between sync and async repeatable.
	Seed uint64
}

// Mode names.
const (
	Sync  = "sync"
	Async = "async"
)

// Result is what a run measured.
type Result struct {
	Elapsed time.Duration
	// Modes holds the measurements of sync and async checks.
	Modes map[string]*Mode
}

// Mode is the measurement of one kind of check.
type Mode struct {
	// Latencies of the checks that got a report: a sync check from
	// sending to the end of the response, a job from sending until a
	// poll saw it end.
	Latencies []time.Duration
	// Verdicts counts the verdicts of the reports.
	Verdicts map[string]int
	// Errors counts the failures by HTTP status and error code
	// ("429 queue_full", "failed job", "transport").
	Errors map[string]int
}

// Done is the number of checks with a report.
func (m *Mode) Done() int { return len(m.Latencies) }

// Percentile returns the p-th percentile (0..100) of the latencies.
func (m *Mode) Percentile(p float64) time.Duration {
	if len(m.Latencies) == 0 {
		return 0
	}
	s := slices.Clone(m.Latencies)
	slices.Sort(s)
	i := int(float64(len(s)-1) * p / 100)
	return s[i]
}

// Mean returns the mean latency.
func (m *Mode) Mean() time.Duration {
	if len(m.Latencies) == 0 {
		return 0
	}
	var sum time.Duration
	for _, l := range m.Latencies {
		sum += l
	}
	return sum / time.Duration(len(m.Latencies))
}

// Run fires the checks of o and returns what it measured; ctx ends it
// early. It returns an error only for bad options.
func Run(ctx context.Context, o Options) (*Result, error) {
	if o.API == "" || len(o.Invoices) == 0 {
		return nil, errors.New("loadtest: an API URL and at least one invoice are needed")
	}
	if o.Async < 0 || o.Async > 1 {
		return nil, errors.New("loadtest: the async share must be between 0 and 1")
	}
	if o.Concurrency < 1 {
		o.Concurrency = 1
	}
	if o.Requests <= 0 && o.Duration <= 0 {
		o.Requests = 100
	}
	if o.Poll <= 0 {
		o.Poll = 50 * time.Millisecond
	}
	if o.Client == nil {
		o.Client = &http.Client{
			Transport: &http.Transport{MaxIdleConnsPerHost: o.Concurrency * 2, IdleConnTimeout: 30 * time.Second},
			Timeout:   5 * time.Minute,
		}
	}
	api, err := url.Parse(strings.TrimSuffix(o.API, "/"))
	if err != nil {
		return nil, fmt.Errorf("loadtest: %w", err)
	}
	if o.Duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.Duration)
		defer cancel()
	}
	r := &runner{o: o, api: api, res: &Result{Modes: map[string]*Mode{Sync: newMode(), Async: newMode()}}}
	var next sync.Mutex
	issued := 0
	take := func() bool {
		next.Lock()
		defer next.Unlock()
		if o.Requests > 0 && issued >= o.Requests {
			return false
		}
		issued++
		return true
	}
	start := time.Now()
	var wg sync.WaitGroup
	for c := range o.Concurrency {
		rng := rand.New(rand.NewPCG(o.Seed, uint64(c)))
		wg.Go(func() {
			for i := c; ctx.Err() == nil && take(); i += o.Concurrency {
				inv := o.Invoices[i%len(o.Invoices)]
				if rng.Float64() < o.Async {
					r.job(ctx, inv)
				} else {
					r.check(ctx, inv)
				}
			}
		})
	}
	wg.Wait()
	r.res.Elapsed = time.Since(start)
	return r.res, nil
}

func newMode() *Mode {
	return &Mode{Verdicts: map[string]int{}, Errors: map[string]int{}}
}

type runner struct {
	o   Options
	api *url.URL
	mu  sync.Mutex
	res *Result
}

func (r *runner) ok(mode string, took time.Duration, verdict string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.res.Modes[mode]
	m.Latencies = append(m.Latencies, took)
	m.Verdicts[verdict]++
}

func (r *runner) fail(ctx context.Context, mode, what string) {
	if ctx.Err() != nil {
		// The end of the run cut it off: not the server's failure.
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.res.Modes[mode].Errors[what]++
}

// report is the part of a report and of a job the run reads.
type report struct {
	Verdict string `json:"verdict"`
	Status  string `json:"status"`
	URL     string `json:"url"`
	Report  *struct {
		Verdict string `json:"verdict"`
	} `json:"report"`
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

// send does one request and decodes its JSON answer. A status other than
// 2xx is returned as the failure "status code"; Retry-After (at most a
// second, to keep up the pressure) is waited for.
func (r *runner) send(ctx context.Context, method, u string, body []byte) (*report, string) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, "request"
	}
	req.Header.Set("Authorization", "Bearer "+r.o.Key)
	if body != nil {
		req.Header.Set("Content-Type", "application/xml")
	}
	resp, err := r.o.Client.Do(req)
	if err != nil {
		return nil, "transport"
	}
	defer resp.Body.Close()
	var rep report
	derr := json.NewDecoder(resp.Body).Decode(&rep)
	if resp.StatusCode >= 300 {
		if s, _ := strconv.Atoi(resp.Header.Get("Retry-After")); s > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(min(time.Duration(s)*time.Second, time.Second)):
			}
		}
		return nil, strings.TrimSpace(fmt.Sprintf("%d %s", resp.StatusCode, rep.Error.Code))
	}
	if derr != nil {
		return nil, "bad json"
	}
	return &rep, ""
}

func (r *runner) query() string {
	if r.o.Language == "" {
		return ""
	}
	return "?lang=" + url.QueryEscape(r.o.Language)
}

// check sends inv as a synchronous check.
func (r *runner) check(ctx context.Context, inv Invoice) {
	start := time.Now()
	rep, fail := r.send(ctx, "POST", r.api.String()+"/check"+r.query(), inv.Data)
	if fail != "" {
		r.fail(ctx, Sync, fail)
		return
	}
	r.ok(Sync, time.Since(start), rep.Verdict)
}

// job sends inv as a job and polls it until it ends.
func (r *runner) job(ctx context.Context, inv Invoice) {
	start := time.Now()
	rep, fail := r.send(ctx, "POST", r.api.String()+"/jobs"+r.query(), inv.Data)
	if fail != "" {
		r.fail(ctx, Async, fail)
		return
	}
	ref, err := url.Parse(rep.URL)
	if err != nil || rep.URL == "" {
		r.fail(ctx, Async, "no job url")
		return
	}
	u := r.api.ResolveReference(ref).String()
	for {
		switch rep.Status {
		case "done":
			v := ""
			if rep.Report != nil {
				v = rep.Report.Verdict
			}
			r.ok(Async, time.Since(start), v)
			return
		case "failed":
			r.fail(ctx, Async, "failed job")
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(r.o.Poll):
		}
		if rep, fail = r.send(ctx, "GET", u, nil); fail != "" {
			r.fail(ctx, Async, "poll "+fail)
			return
		}
	}
}

// Write writes the result as a table: per mode the checks with a report,
// their rate, the latency percentiles and the failures.
func (res *Result) Write(w io.Writer) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "mode\tchecks\tper s\tmean\tp50\tp90\tp99\tmax\tfailed\t")
	total := 0
	for _, name := range []string{Sync, Async} {
		m := res.Modes[name]
		failed := 0
		for _, n := range m.Errors {
			failed += n
		}
		if m.Done() == 0 && failed == 0 {
			continue
		}
		total += m.Done()
		fmt.Fprintf(tw, "%s\t%d\t%.1f\t%s\t%s\t%s\t%s\t%s\t%d\t\n", name, m.Done(), float64(m.Done())/res.Elapsed.Seconds(),
			ms(m.Mean()), ms(m.Percentile(50)), ms(m.Percentile(90)), ms(m.Percentile(99)), ms(m.Percentile(100)), failed)
	}
	tw.Flush()
	fmt.Fprintf(w, "%d checks with a report in %s: %.1f per second\n", total, res.Elapsed.Round(time.Millisecond), float64(total)/res.Elapsed.Seconds())
	for _, name := range []string{Sync, Async} {
		m := res.Modes[name]
		for _, k := range sortedKeys(m.Verdicts) {
			fmt.Fprintf(w, "  %s verdict %s: %d\n", name, k, m.Verdicts[k])
		}
		for _, k := range sortedKeys(m.Errors) {
			fmt.Fprintf(w, "  %s failed (%s): %d\n", name, k, m.Errors[k])
		}
	}
}

func ms(d time.Duration) string {
	return strconv.FormatFloat(float64(d)/float64(time.Millisecond), 'f', 0, 64) + "ms"
}

func sortedKeys(m map[string]int) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}
