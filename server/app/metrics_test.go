package app

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/metrics"
)

// The request metrics label the API's routes by pattern and a tenant only
// once it is resolved (by address or, on the shared entry point, by key);
// an unknown tenant is no label value.
func TestRequestMetrics(t *testing.T) {
	c := testConfig(nil)
	d, db, keys := testDeps(t, c, nil)
	reg := metrics.NewRegistry()
	d.Metrics = metrics.NewHTTP(reg, 1)
	InstrumentJobs(reg, db, d.Jobs, c.Jobs.Queue)
	InstrumentRetention(reg, db)
	d.Callbacks.Instrument(reg)
	s := httptest.NewServer(New(c, d))
	defer s.Close()
	invoice := read(t, validCase)
	for _, r := range []struct {
		method, path, key string
	}{
		{"POST", "/acme/api/v1/check", keys["acme"]},
		{"POST", "/acme/api/v1/check", keys["acme"]},
		{"POST", "/beta/api/v1/check", keys["beta"]},
		{"GET", "/acme/api/v1/nothing", keys["acme"]},
		{"POST", "/shared/api/v1/check", keys["acme"]},
		{"POST", "/nosuchtenant/api/v1/check", keys["acme"]},
		{"GET", "/admin/", ""},
		{"GET", "/healthz", ""},
		{"GET", "/acme/./api", ""},
	} {
		var body []byte
		if r.method == "POST" {
			body = invoice
		}
		hdr := []string{}
		if r.key != "" {
			hdr = append(hdr, "Authorization", "Bearer "+r.key)
		}
		apiReq(t, r.method, s.URL+r.path, body, hdr...)
	}
	var b strings.Builder
	reg.Write(context.Background(), &b)
	out := b.String()
	for _, l := range []string{
		`invocheck_http_requests_total{route="POST /api/v1/check",tenant="acme",code="2xx"} 3`,   // two by address, one shared
		`invocheck_http_requests_total{route="POST /api/v1/check",tenant="_other",code="2xx"} 1`, // beta, beyond max_tenants 1
		`invocheck_http_requests_total{route="api_other",tenant="acme",code="4xx"} 2`,            // nothing, and /acme/api after the redirect
		`invocheck_http_requests_total{route="unknown",tenant="",code="4xx"} 1`,
		`invocheck_http_requests_total{route="admin",tenant="",code="`,
		`invocheck_http_requests_total{route="healthz",tenant="",code="2xx"} 1`,
		`invocheck_http_requests_total{route="redirect",tenant="",code="3xx"} 1`,
		"invocheck_jobs_queue_depth 0\n",
		"invocheck_jobs_queue_capacity 1000\n",
		"invocheck_callback_pending 0\n",
		"# TYPE invocheck_archive_bytes gauge\n",
	} {
		if !strings.Contains(out, l) {
			t.Errorf("no %q in\n%s", l, out)
		}
	}
	if strings.Contains(out, "nosuchtenant") || strings.Contains(out, `tenant="beta"`) {
		t.Errorf("a label value that should not be:\n%s", out)
	}
}
