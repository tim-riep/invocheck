// Package metrics is a small exporter of metrics in the Prometheus text
// exposition format (version 0.0.4): counters and histograms with fixed
// label names, updated by the code, and gauges read at each scrape.
//
// It is hand-written rather than built on prometheus/client_golang: the
// server needs a dozen metrics, and the client library would add its
// dependency tree (protobuf, procfs, ...) to a module that keeps its
// dependencies few. Label values are bounded by the callers (see the
// design, 2.14); nothing here takes a value from a request unchecked.
//
// Every handle is safe on a nil receiver, so code without a registry
// records nothing.
package metrics

import (
	"context"
	"crypto/subtle"
	"fmt"
	"io"
	"math"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Registry holds the metric families of a process.
type Registry struct {
	mu       sync.Mutex
	families []family
	names    map[string]bool
}

// family writes one metric family.
type family interface {
	name() string
	write(ctx context.Context, w *strings.Builder)
}

// NewRegistry returns a registry with the process metrics
// (process_start_time_seconds, go_goroutines, go_memstats_heap_alloc_bytes).
func NewRegistry() *Registry {
	r := &Registry{names: map[string]bool{}}
	start := float64(time.Now().Unix())
	r.GaugeFunc("process_start_time_seconds", "Start time of the process since the Unix epoch in seconds.", nil,
		func(context.Context) []Sample { return []Sample{{Value: start}} })
	r.GaugeFunc("go_goroutines", "Number of goroutines that currently exist.", nil,
		func(context.Context) []Sample { return []Sample{{Value: float64(runtime.NumGoroutine())}} })
	r.GaugeFunc("go_memstats_heap_alloc_bytes", "Number of heap bytes allocated and still in use.", nil,
		func(context.Context) []Sample {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			return []Sample{{Value: float64(m.HeapAlloc)}}
		})
	return r
}

func (r *Registry) add(f family) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.names[f.name()] {
		panic("metrics: duplicate metric " + f.name())
	}
	r.names[f.name()] = true
	r.families = append(r.families, f)
}

// Write writes every family in the text format, ordered by name.
func (r *Registry) Write(ctx context.Context, w io.Writer) error {
	r.mu.Lock()
	fs := slices.Clone(r.families)
	r.mu.Unlock()
	slices.SortFunc(fs, func(a, b family) int { return strings.Compare(a.name(), b.name()) })
	var b strings.Builder
	for _, f := range fs {
		f.write(ctx, &b)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// ContentType is the media type of the text format.
const ContentType = "text/plain; version=0.0.4; charset=utf-8"

// Handler serves the registry on GET; with a token, only to a request
// with Authorization: Bearer {token}. A scrape's gauges are read within
// timeout.
func (r *Registry) Handler(token string, timeout time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "use GET", http.StatusMethodNotAllowed)
			return
		}
		if token != "" {
			got, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
			if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		ctx, cancel := context.WithTimeout(req.Context(), timeout)
		defer cancel()
		var b strings.Builder
		r.Write(ctx, &b)
		w.Header().Set("Content-Type", ContentType)
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, b.String())
	})
}

// header writes the HELP and TYPE lines.
func header(b *strings.Builder, name, help, typ string) {
	fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s %s\n", name, escapeHelp(help), name, typ)
}

var helpEscaper = strings.NewReplacer(`\`, `\\`, "\n", `\n`)
var valueEscaper = strings.NewReplacer(`\`, `\\`, "\n", `\n`, `"`, `\"`)

func escapeHelp(s string) string { return helpEscaper.Replace(s) }

// labels formats {a="x",b="y"}, with extra pairs appended (le of a bucket).
func labels(names, values []string, extra ...string) string {
	if len(names) == 0 && len(extra) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteByte('{')
	n := 0
	pair := func(k, v string) {
		if n > 0 {
			b.WriteByte(',')
		}
		n++
		b.WriteString(k)
		b.WriteString(`="`)
		b.WriteString(valueEscaper.Replace(v))
		b.WriteByte('"')
	}
	for i, k := range names {
		pair(k, values[i])
	}
	for i := 0; i+1 < len(extra); i += 2 {
		pair(extra[i], extra[i+1])
	}
	b.WriteByte('}')
	return b.String()
}

func formatFloat(v float64) string {
	switch {
	case math.IsInf(v, 1):
		return "+Inf"
	case math.IsInf(v, -1):
		return "-Inf"
	case math.IsNaN(v):
		return "NaN"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// key joins label values to a map key.
func key(values []string) string { return strings.Join(values, "\xff") }

func checkLabels(name string, names, values []string) {
	if len(names) != len(values) {
		panic(fmt.Sprintf("metrics: %s takes %d label values, got %d", name, len(names), len(values)))
	}
}

// Counter is a counter family with fixed label names.
type Counter struct {
	n, help string
	labels  []string
	mu      sync.Mutex
	series  map[string]*counterSeries
}

type counterSeries struct {
	values []string
	v      atomic.Uint64 // float64 bits
}

// Counter registers a counter (name should end in _total).
func (r *Registry) Counter(name, help string, labelNames ...string) *Counter {
	c := &Counter{n: name, help: help, labels: labelNames, series: map[string]*counterSeries{}}
	r.add(c)
	return c
}

func (c *Counter) name() string { return c.n }

func (c *Counter) get(values []string) *counterSeries {
	checkLabels(c.n, c.labels, values)
	k := key(values)
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.series[k]
	if s == nil {
		s = &counterSeries{values: slices.Clone(values)}
		c.series[k] = s
	}
	return s
}

// Add adds v (>= 0) to the series of the label values.
func (c *Counter) Add(v float64, values ...string) {
	if c == nil || v < 0 {
		return
	}
	s := c.get(values)
	for {
		old := s.v.Load()
		if s.v.CompareAndSwap(old, math.Float64bits(math.Float64frombits(old)+v)) {
			return
		}
	}
}

// Inc adds 1.
func (c *Counter) Inc(values ...string) { c.Add(1, values...) }

// Touch creates the series of the label values at 0, so it is exported
// before its first event (a rate() over it then starts at 0).
func (c *Counter) Touch(values ...string) {
	if c != nil {
		c.get(values)
	}
}

func (c *Counter) sorted() []*counterSeries {
	c.mu.Lock()
	ss := make([]*counterSeries, 0, len(c.series))
	for _, s := range c.series {
		ss = append(ss, s)
	}
	c.mu.Unlock()
	slices.SortFunc(ss, func(a, b *counterSeries) int { return strings.Compare(key(a.values), key(b.values)) })
	return ss
}

func (c *Counter) write(_ context.Context, b *strings.Builder) {
	header(b, c.n, c.help, "counter")
	for _, s := range c.sorted() {
		fmt.Fprintf(b, "%s%s %s\n", c.n, labels(c.labels, s.values), formatFloat(math.Float64frombits(s.v.Load())))
	}
}

// Histogram is a histogram family with fixed label names and buckets.
type Histogram struct {
	n, help string
	labels  []string
	buckets []float64
	mu      sync.Mutex
	series  map[string]*histSeries
}

type histSeries struct {
	values []string
	mu     sync.Mutex
	counts []uint64 // per bucket, not cumulative; the last is +Inf
	sum    float64
	count  uint64
}

// DurationBuckets are buckets in seconds from 5 ms to 2 min.
var DurationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120}

// Histogram registers a histogram with the upper bounds buckets
// (ascending; +Inf is added).
func (r *Registry) Histogram(name, help string, buckets []float64, labelNames ...string) *Histogram {
	if !slices.IsSorted(buckets) {
		panic("metrics: buckets of " + name + " are not sorted")
	}
	h := &Histogram{n: name, help: help, labels: labelNames, buckets: slices.Clone(buckets), series: map[string]*histSeries{}}
	r.add(h)
	return h
}

func (h *Histogram) name() string { return h.n }

// Observe records v in the series of the label values.
func (h *Histogram) Observe(v float64, values ...string) {
	if h == nil {
		return
	}
	checkLabels(h.n, h.labels, values)
	k := key(values)
	h.mu.Lock()
	s := h.series[k]
	if s == nil {
		s = &histSeries{values: slices.Clone(values), counts: make([]uint64, len(h.buckets)+1)}
		h.series[k] = s
	}
	h.mu.Unlock()
	i, _ := slices.BinarySearch(h.buckets, v) // the first bound >= v
	s.mu.Lock()
	s.counts[i]++
	s.sum += v
	s.count++
	s.mu.Unlock()
}

// ObserveDuration records d in seconds.
func (h *Histogram) ObserveDuration(d time.Duration, values ...string) {
	h.Observe(d.Seconds(), values...)
}

func (h *Histogram) write(_ context.Context, b *strings.Builder) {
	header(b, h.n, h.help, "histogram")
	h.mu.Lock()
	ss := make([]*histSeries, 0, len(h.series))
	for _, s := range h.series {
		ss = append(ss, s)
	}
	h.mu.Unlock()
	slices.SortFunc(ss, func(a, b *histSeries) int { return strings.Compare(key(a.values), key(b.values)) })
	for _, s := range ss {
		s.mu.Lock()
		counts, sum, count := slices.Clone(s.counts), s.sum, s.count
		s.mu.Unlock()
		var cum uint64
		for i, ub := range h.buckets {
			cum += counts[i]
			fmt.Fprintf(b, "%s_bucket%s %d\n", h.n, labels(h.labels, s.values, "le", formatFloat(ub)), cum)
		}
		fmt.Fprintf(b, "%s_bucket%s %d\n", h.n, labels(h.labels, s.values, "le", "+Inf"), count)
		fmt.Fprintf(b, "%s_sum%s %s\n", h.n, labels(h.labels, s.values), formatFloat(sum))
		fmt.Fprintf(b, "%s_count%s %d\n", h.n, labels(h.labels, s.values), count)
	}
}

// Sample is one value of a gauge read at a scrape, with its label values.
type Sample struct {
	Labels []string
	Value  float64
}

type gaugeFunc struct {
	n, help, typ string
	labels       []string
	fn           func(context.Context) []Sample
}

// GaugeFunc registers a gauge whose samples fn returns at each scrape.
// fn should honour ctx (the scrape's timeout); a sample whose label
// values do not match labelNames is dropped.
func (r *Registry) GaugeFunc(name, help string, labelNames []string, fn func(context.Context) []Sample) {
	r.add(&gaugeFunc{n: name, help: help, typ: "gauge", labels: labelNames, fn: fn})
}

// CounterFunc registers a counter whose samples fn returns at each
// scrape, for a count kept elsewhere that only grows while the process
// runs.
func (r *Registry) CounterFunc(name, help string, labelNames []string, fn func(context.Context) []Sample) {
	r.add(&gaugeFunc{n: name, help: help, typ: "counter", labels: labelNames, fn: fn})
}

func (g *gaugeFunc) name() string { return g.n }

func (g *gaugeFunc) write(ctx context.Context, b *strings.Builder) {
	ss := g.fn(ctx)
	header(b, g.n, g.help, g.typ)
	ss = slices.Clone(ss)
	slices.SortStableFunc(ss, func(a, b Sample) int { return strings.Compare(key(a.Labels), key(b.Labels)) })
	for _, s := range ss {
		if len(s.Labels) != len(g.labels) {
			continue
		}
		fmt.Fprintf(b, "%s%s %s\n", g.n, labels(g.labels, s.Labels), formatFloat(s.Value))
	}
}
