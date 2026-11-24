package metrics

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// HTTP records the requests of a server: counts by route, tenant and
// status class, latency by route and tenant, and the requests in flight.
type HTTP struct {
	requests   *Counter
	duration   *Histogram
	inFlight   atomic.Int64
	maxTenants int
	mu         sync.Mutex
	tenants    map[string]bool
}

// OtherTenant is the tenant label of the tenants beyond the limit of
// NewHTTP.
const OtherTenant = "_other"

// HTTPBuckets are the latency buckets of the requests, in seconds.
var HTTPBuckets = []float64{0.005, 0.025, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60}

// NewHTTP registers the request metrics in r. The first maxTenants tenant
// slugs seen get a label value of their own, the others share
// OtherTenant, so a deployment with many tenants cannot blow up the
// number of series (0: every tenant is OtherTenant).
func NewHTTP(r *Registry, maxTenants int) *HTTP {
	m := &HTTP{
		requests: r.Counter("invocheck_http_requests_total",
			"HTTP requests answered, by route, tenant (empty: none) and status class.", "route", "tenant", "code"),
		duration: r.Histogram("invocheck_http_request_duration_seconds",
			"Time to answer an HTTP request, by route and tenant.", HTTPBuckets, "route", "tenant"),
		maxTenants: maxTenants,
		tenants:    map[string]bool{},
	}
	r.GaugeFunc("invocheck_http_requests_in_flight", "HTTP requests being answered.", nil,
		func(context.Context) []Sample { return []Sample{{Value: float64(m.inFlight.Load())}} })
	return m
}

type routeKey struct{}

type routeInfo struct {
	route, tenant string
}

// SetRoute sets the route label of the request of ctx; a handler further
// in knows the route better than the classifier of Middleware.
func SetRoute(ctx context.Context, route string) {
	if ri, ok := ctx.Value(routeKey{}).(*routeInfo); ok {
		ri.route = route
	}
}

// SetTenant sets the tenant of the request of ctx, a slug the server
// resolved (never one taken from the request unchecked).
func SetTenant(ctx context.Context, slug string) {
	if ri, ok := ctx.Value(routeKey{}).(*routeInfo); ok {
		ri.tenant = slug
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Middleware records the requests of next. classify gives the route of a
// request before next runs (a fixed set of names; nil: "other"), which
// next may refine with SetRoute. On a nil HTTP it returns next.
func (m *HTTP) Middleware(classify func(*http.Request) string, next http.Handler) http.Handler {
	if m == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ri := &routeInfo{route: "other"}
		if classify != nil {
			ri.route = classify(r)
		}
		r = r.WithContext(context.WithValue(r.Context(), routeKey{}, ri))
		sw := &statusWriter{ResponseWriter: w}
		m.inFlight.Add(1)
		defer func() {
			m.inFlight.Add(-1)
			status := sw.status
			if p := recover(); p != nil {
				// The middleware outside answers a panic with a 500.
				defer panic(p)
				status = http.StatusInternalServerError
			}
			if status == 0 {
				status = http.StatusOK
			}
			t := m.tenant(ri.tenant)
			m.requests.Inc(ri.route, t, strconv.Itoa(status/100)+"xx")
			m.duration.ObserveDuration(time.Since(start), ri.route, t)
		}()
		next.ServeHTTP(sw, r)
	})
}

// tenant bounds the tenant label.
func (m *HTTP) tenant(slug string) string {
	if slug == "" {
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tenants[slug] {
		return slug
	}
	if len(m.tenants) < m.maxTenants {
		m.tenants[slug] = true
		return slug
	}
	return OtherTenant
}
