package app

import (
	"net/http"
	"testing"

	"github.com/tim-riep/invocheck/server/config"
)

func TestRatePerKey(t *testing.T) {
	f := newServer(t, testConfig(func(c *config.Config) { c.HTTP.RatePerKey = 2 }), nil)
	for i := range 2 {
		if resp, b := f.do(t, "GET", "acme", "/api/v1/jobs"); resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d: %s %s", i, resp.Status, b)
		}
	}
	resp, b := f.do(t, "GET", "acme", "/api/v1/jobs")
	if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" || errorCode(t, b) != "rate_limited" {
		t.Fatalf("third request: %s %s", resp.Status, b)
	}
	if resp, b := f.do(t, "GET", "beta", "/api/v1/jobs"); resp.StatusCode != http.StatusOK {
		t.Fatalf("the other tenant's key is limited too: %s %s", resp.Status, b)
	}

	// Off by default.
	f = newServer(t, testConfig(nil), nil)
	for i := range 5 {
		if resp, b := f.do(t, "GET", "acme", "/api/v1/jobs"); resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d without a limit: %s %s", i, resp.Status, b)
		}
	}
}
