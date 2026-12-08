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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
	"time"
)

// Invoice is one document of the mix. A PDF (it starts with "%PDF") is
// sent as application/pdf, anything else as application/xml.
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
	// Async is the share of the checks sent as jobs and polled (0..1);
	// the rest is synchronous.
	Async float64
	// Tenants, if set, replace API, Key, Invoices, Concurrency, Requests
	// and Async: each tenant is loaded by clients of its own, and the
	// result is measured per tenant. The run ends when every tenant has
	// sent its checks, or after Duration.
	Tenants []Tenant
	// Callbacks receives the callbacks of callback jobs; it is needed
	// when a tenant sends any.
	Callbacks *Receiver
	// Poll is the interval at which a job is polled (default 50ms).
	Poll time.Duration
	// Language of the reports, "de" or "en" (default: the server's).
	Language string
	// Client sends the requests (default: a client with enough idle
	// connections for every client of the run).
	Client *http.Client
	// Seed makes the choice of the mode repeatable.
	Seed uint64
}

// Tenant is the load of one tenant.
type Tenant struct {
	// Name labels the tenant in the result.
	Name     string
	API, Key string
	Invoices []Invoice
	// Clients at once, each with one check at a time (default 1).
	Clients int
	// Requests the tenant sends in all (0: until the run ends; if the
	// run has no Duration either, 100).
	Requests int
	// Async and Callback are the shares of the checks sent as polled
	// jobs and as callback jobs; the rest is synchronous.
	Async, Callback float64
	// Think is the pause of a client between two checks: a quiet tenant.
	Think time.Duration
	// Burst, if set, adds clients for a while.
	Burst *Burst
}

// Burst adds Clients clients to a tenant At after the start, which send
// Requests checks between them and then stop.
type Burst struct {
	At       time.Duration
	Clients  int
	Requests int
}

// Mode names: synchronous checks, jobs polled until they end and jobs
// whose end is told by a callback.
const (
	Sync     = "sync"
	Async    = "async"
	Callback = "callback"
)

var modes = []string{Sync, Async, Callback}

// Result is what a run measured.
type Result struct {
	Elapsed time.Duration
	// Modes holds the measurements of each mode over all tenants.
	Modes map[string]*Mode
	// Tenants holds the measurements per tenant and mode, in the order
	// of Options.Tenants (one entry, "", without Tenants).
	Tenants []*TenantResult
}

// TenantResult is the measurement of one tenant.
type TenantResult struct {
	Name  string
	Modes map[string]*Mode
}

// Mode is the measurement of one kind of check.
type Mode struct {
	// Latencies of the checks that got a report: a sync check from
	// sending to the end of the response, a job from sending until a
	// poll saw it end or its callback arrived.
	Latencies []time.Duration
	// Waits of the jobs: their latency less the time their check took
	// (duration_ms), the time in the queue and until the client learnt of
	// the end; without duration_ms, started_at - created_at.
	Waits []time.Duration
	// Verdicts counts the verdicts of the reports.
	Verdicts map[string]int
	// Errors counts the failures by HTTP status and error code
	// ("429 queue_full", "failed job", "transport").
	Errors map[string]int
}

// Done is the number of checks with a report.
func (m *Mode) Done() int { return len(m.Latencies) }

// Failed is the number of failed checks.
func (m *Mode) Failed() int {
	n := 0
	for _, c := range m.Errors {
		n += c
	}
	return n
}

// Percentile returns the p-th percentile (0..100) of the latencies.
func (m *Mode) Percentile(p float64) time.Duration { return percentile(m.Latencies, p) }

// WaitPercentile returns the p-th percentile (0..100) of the queue waits.
func (m *Mode) WaitPercentile(p float64) time.Duration { return percentile(m.Waits, p) }

func percentile(ls []time.Duration, p float64) time.Duration {
	if len(ls) == 0 {
		return 0
	}
	s := slices.Clone(ls)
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

func (m *Mode) add(o *Mode) {
	m.Latencies = append(m.Latencies, o.Latencies...)
	m.Waits = append(m.Waits, o.Waits...)
	for k, n := range o.Verdicts {
		m.Verdicts[k] += n
	}
	for k, n := range o.Errors {
		m.Errors[k] += n
	}
}

// Run fires the checks of o and returns what it measured; ctx ends it
// early. It returns an error only for bad options.
func Run(ctx context.Context, o Options) (*Result, error) {
	if len(o.Tenants) == 0 {
		if o.Async < 0 || o.Async > 1 {
			return nil, errors.New("loadtest: the async share must be between 0 and 1")
		}
		if o.Requests <= 0 && o.Duration <= 0 {
			o.Requests = 100
		}
		o.Tenants = []Tenant{{API: o.API, Key: o.Key, Invoices: o.Invoices, Clients: o.Concurrency, Requests: o.Requests, Async: o.Async}}
	}
	clients := 0
	for i := range o.Tenants {
		t := &o.Tenants[i]
		if t.API == "" || len(t.Invoices) == 0 {
			return nil, errors.New("loadtest: an API URL and at least one invoice are needed")
		}
		if t.Async < 0 || t.Callback < 0 || t.Async+t.Callback > 1 {
			return nil, fmt.Errorf("loadtest: tenant %q: the shares of jobs must be between 0 and 1", t.Name)
		}
		if t.Callback > 0 && o.Callbacks == nil {
			return nil, fmt.Errorf("loadtest: tenant %q sends callback jobs, but there is no receiver", t.Name)
		}
		t.Clients = max(t.Clients, 1)
		if t.Requests <= 0 && o.Duration <= 0 {
			t.Requests = 100
		}
		clients += t.Clients
		if t.Burst != nil {
			clients += t.Burst.Clients
		}
	}
	if o.Poll <= 0 {
		o.Poll = 50 * time.Millisecond
	}
	if o.Client == nil {
		o.Client = &http.Client{
			Transport: &http.Transport{MaxIdleConnsPerHost: clients * 2, IdleConnTimeout: 30 * time.Second},
			Timeout:   5 * time.Minute,
		}
	}
	if o.Duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.Duration)
		defer cancel()
	}
	res := &Result{Modes: map[string]*Mode{}}
	for _, m := range modes {
		res.Modes[m] = newMode()
	}
	start := time.Now()
	var wg sync.WaitGroup
	for ti, t := range o.Tenants {
		api, err := url.Parse(strings.TrimSuffix(t.API, "/"))
		if err != nil {
			return nil, fmt.Errorf("loadtest: %w", err)
		}
		tr := &TenantResult{Name: t.Name, Modes: map[string]*Mode{}}
		for _, m := range modes {
			tr.Modes[m] = newMode()
		}
		res.Tenants = append(res.Tenants, tr)
		r := &runner{o: o, t: t, api: api, res: tr}
		var next sync.Mutex
		issued := 0
		take := func(limit *int) bool {
			next.Lock()
			defer next.Unlock()
			if *limit == 0 {
				return false
			}
			if *limit > 0 {
				*limit--
			}
			issued++
			return true
		}
		left := t.Requests
		if left <= 0 {
			left = -1
		}
		client := func(id uint64, limit *int) {
			rng := rand.New(rand.NewPCG(o.Seed, uint64(ti)<<32|id))
			for i := int(id); ctx.Err() == nil && take(limit); i += t.Clients {
				inv := t.Invoices[i%len(t.Invoices)]
				switch x := rng.Float64(); {
				case x < t.Async:
					r.job(ctx, inv, "")
				case x < t.Async+t.Callback:
					r.job(ctx, inv, o.Callbacks.URL())
				default:
					r.check(ctx, inv)
				}
				if t.Think > 0 {
					select {
					case <-ctx.Done():
					case <-time.After(t.Think):
					}
				}
			}
		}
		for c := range t.Clients {
			wg.Go(func() { client(uint64(c), &left) })
		}
		if b := t.Burst; b != nil && b.Clients > 0 {
			burst := b.Requests
			if burst <= 0 {
				burst = -1
			}
			wg.Go(func() {
				select {
				case <-ctx.Done():
					return
				case <-time.After(b.At):
				}
				var bw sync.WaitGroup
				for c := range b.Clients {
					bw.Go(func() { client(uint64(1000+c), &burst) })
				}
				bw.Wait()
			})
		}
	}
	wg.Wait()
	res.Elapsed = time.Since(start)
	for _, tr := range res.Tenants {
		for _, m := range modes {
			res.Modes[m].add(tr.Modes[m])
		}
	}
	return res, nil
}

func newMode() *Mode {
	return &Mode{Verdicts: map[string]int{}, Errors: map[string]int{}}
}

type runner struct {
	o   Options
	t   Tenant
	api *url.URL
	mu  sync.Mutex
	res *TenantResult
}

func (r *runner) ok(mode string, took time.Duration, rep *report) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := r.res.Modes[mode]
	m.Latencies = append(m.Latencies, took)
	m.Verdicts[rep.verdict()]++
	switch {
	case mode == Sync:
	case rep.DurationMS != nil:
		// The job's time apart from its check: in the queue, and until a
		// poll or the callback told of its end. The times of the job are
		// whole seconds; its duration is in milliseconds.
		m.Waits = append(m.Waits, max(took-time.Duration(*rep.DurationMS)*time.Millisecond, 0))
	case rep.StartedAt != nil && !rep.CreatedAt.IsZero():
		m.Waits = append(m.Waits, max(rep.StartedAt.Sub(rep.CreatedAt), 0))
	}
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
	ID        string     `json:"id"`
	Verdict   string     `json:"verdict"`
	Status    string     `json:"status"`
	URL       string     `json:"url"`
	CreatedAt time.Time  `json:"created_at"`
	StartedAt *time.Time `json:"started_at"`
	// DurationMS is the time the check of a job took.
	DurationMS *int64 `json:"duration_ms"`
	Report     *struct {
		Verdict string `json:"verdict"`
	} `json:"report"`
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

func (rep *report) verdict() string {
	if rep.Report != nil && rep.Report.Verdict != "" {
		return rep.Report.Verdict
	}
	return rep.Verdict
}

// send does one request and decodes its JSON answer. A status other than
// 2xx is returned as the failure "status code"; Retry-After (at most a
// second, to keep up the pressure) is waited for.
func (r *runner) send(ctx context.Context, method, u string, body []byte, callback string) (*report, string) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, "request"
	}
	req.Header.Set("Authorization", "Bearer "+r.t.Key)
	if body != nil {
		ct := "application/xml"
		if bytes.HasPrefix(body, []byte("%PDF")) {
			ct = "application/pdf"
		}
		req.Header.Set("Content-Type", ct)
	}
	if callback != "" {
		req.Header.Set("X-Callback-Url", callback)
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
	rep, fail := r.send(ctx, "POST", r.api.String()+"/check"+r.query(), inv.Data, "")
	if fail != "" {
		r.fail(ctx, Sync, fail)
		return
	}
	r.ok(Sync, time.Since(start), rep)
}

// job sends inv as a job and polls it until it ends, or, with a callback
// URL, waits for its callback.
func (r *runner) job(ctx context.Context, inv Invoice, callback string) {
	mode := Async
	if callback != "" {
		mode = Callback
	}
	start := time.Now()
	rep, fail := r.send(ctx, "POST", r.api.String()+"/jobs"+r.query(), inv.Data, callback)
	if fail != "" {
		r.fail(ctx, mode, fail)
		return
	}
	if callback != "" {
		if rep.ID == "" {
			r.fail(ctx, mode, "no job id")
			return
		}
		got, at, ok := r.o.Callbacks.wait(ctx, rep.ID)
		switch {
		case !ok:
			r.fail(ctx, mode, "no callback")
		case got.Status != "done":
			r.fail(ctx, mode, "failed job")
		default:
			r.ok(mode, at.Sub(start), got)
		}
		return
	}
	ref, err := url.Parse(rep.URL)
	if err != nil || rep.URL == "" {
		r.fail(ctx, mode, "no job url")
		return
	}
	u := r.api.ResolveReference(ref).String()
	for {
		switch rep.Status {
		case "done":
			r.ok(mode, time.Since(start), rep)
			return
		case "failed":
			r.fail(ctx, mode, "failed job")
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(r.o.Poll):
		}
		if rep, fail = r.send(ctx, "GET", u, nil, ""); fail != "" {
			r.fail(ctx, mode, "poll "+fail)
			return
		}
	}
}

// Receiver is an HTTP handler that takes the callbacks of the jobs of a
// run. Serve it where the server can reach it and give its URL as Base.
type Receiver struct {
	// Base is the URL the server posts the callbacks to.
	Base string
	// Timeout is how long a job's callback is waited for (default 2m).
	Timeout time.Duration

	mu      sync.Mutex
	arrived map[string]arrival
	waiting map[string]chan arrival
}

type arrival struct {
	rep *report
	at  time.Time
}

// URL is the callback URL sent with each job.
func (cr *Receiver) URL() string { return cr.Base }

// ServeHTTP takes one callback: the JSON of the job.
func (cr *Receiver) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	at := time.Now()
	var rep report
	if err := json.NewDecoder(io.LimitReader(req.Body, 32<<20)).Decode(&rep); err != nil || rep.ID == "" {
		http.Error(w, "bad callback", http.StatusBadRequest)
		return
	}
	a := arrival{&rep, at}
	cr.mu.Lock()
	if c, ok := cr.waiting[rep.ID]; ok {
		delete(cr.waiting, rep.ID)
		c <- a
	} else {
		if cr.arrived == nil {
			cr.arrived = map[string]arrival{}
		}
		cr.arrived[rep.ID] = a
	}
	cr.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// wait waits for the callback of job id.
func (cr *Receiver) wait(ctx context.Context, id string) (*report, time.Time, bool) {
	cr.mu.Lock()
	if a, ok := cr.arrived[id]; ok {
		delete(cr.arrived, id)
		cr.mu.Unlock()
		return a.rep, a.at, true
	}
	c := make(chan arrival, 1)
	if cr.waiting == nil {
		cr.waiting = map[string]chan arrival{}
	}
	cr.waiting[id] = c
	cr.mu.Unlock()
	timeout := cr.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}
	select {
	case a := <-c:
		return a.rep, a.at, true
	case <-ctx.Done():
	case <-time.After(timeout):
	}
	cr.mu.Lock()
	delete(cr.waiting, id)
	cr.mu.Unlock()
	return nil, time.Time{}, false
}

// Write writes the result as a table: per tenant (with several) and mode
// the checks with a report, their rate, the latency percentiles, the
// waits of the jobs in the queue and the failures.
func (res *Result) Write(w io.Writer) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', tabwriter.AlignRight)
	multi := len(res.Tenants) > 1
	if multi {
		fmt.Fprint(tw, "tenant\t")
	}
	fmt.Fprintln(tw, "mode\tchecks\tper s\tmean\tp50\tp95\tp99\tmax\twait p50\twait p95\tfailed\t")
	row := func(tenant, name string, m *Mode) {
		if m.Done() == 0 && m.Failed() == 0 {
			return
		}
		if multi {
			fmt.Fprintf(tw, "%s\t", tenant)
		}
		wait50, wait95 := "-", "-"
		if len(m.Waits) > 0 {
			wait50, wait95 = ms(m.WaitPercentile(50)), ms(m.WaitPercentile(95))
		}
		fmt.Fprintf(tw, "%s\t%d\t%.1f\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\t\n", name, m.Done(), float64(m.Done())/res.Elapsed.Seconds(),
			ms(m.Mean()), ms(m.Percentile(50)), ms(m.Percentile(95)), ms(m.Percentile(99)), ms(m.Percentile(100)), wait50, wait95, m.Failed())
	}
	if multi {
		for _, tr := range res.Tenants {
			for _, name := range modes {
				row(tr.Name, name, tr.Modes[name])
			}
		}
	}
	total := 0
	for _, name := range modes {
		row("all", name, res.Modes[name])
		total += res.Modes[name].Done()
	}
	tw.Flush()
	fmt.Fprintf(w, "%d checks with a report in %s: %.1f per second\n", total, res.Elapsed.Round(time.Millisecond), float64(total)/res.Elapsed.Seconds())
	for _, name := range modes {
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

var lineStart = regexp.MustCompile(`<((?:[\w.-]+:)?(?:InvoiceLine|CreditNoteLine|IncludedSupplyChainTradeLineItem))[\s>]`)

// Enlarge returns the invoice with its first line repeated until it has
// lines more lines: a large invoice for the mix. The totals no longer
// match the lines, so the check finds errors; it costs what a large
// invoice costs.
func Enlarge(xml []byte, lines int) ([]byte, error) {
	m := lineStart.FindSubmatchIndex(xml)
	if m == nil {
		return nil, errors.New("loadtest: the invoice has no line to repeat")
	}
	end := []byte("</" + string(xml[m[2]:m[3]]) + ">")
	i := bytes.Index(xml[m[0]:], end)
	if i < 0 {
		return nil, errors.New("loadtest: the invoice's first line does not end")
	}
	stop := m[0] + i + len(end)
	line := xml[m[0]:stop]
	var b bytes.Buffer
	b.Grow(len(xml) + lines*len(line))
	b.Write(xml[:stop])
	for range lines {
		b.Write(line)
	}
	b.Write(xml[stop:])
	return b.Bytes(), nil
}
