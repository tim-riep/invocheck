package app

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/config"
)

// A path with dot segments or doubled slashes is redirected to its clean
// form at the root, with the tenant's prefix kept, and with 308 so a POST
// stays a POST. Before, the inner muxes redirected without the prefix.
func TestUncleanPathRedirect(t *testing.T) {
	f := newServer(t, testConfig(nil), nil)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for path, want := range map[string]string{
		"/acme/api/v1/../v1/jobs?limit=1": "/acme/api/v1/jobs?limit=1",
		"/acme//api/v1/jobs":              "/acme/api/v1/jobs",
		"/acme/../beta/api/v1/jobs":       "/beta/api/v1/jobs",
		"/acme/panel/./login":             "/acme/panel/login",
		"/acme/panel/":                    "",
		"/healthz":                        "",
	} {
		req, _ := http.NewRequest("GET", f.URL+path, nil)
		req.Header.Set("Authorization", f.bearer("acme"))
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if want == "" {
			if resp.StatusCode/100 == 3 && resp.Header.Get("Location") != "/acme/panel/login" {
				t.Errorf("%s: %s to %s", path, resp.Status, resp.Header.Get("Location"))
			}
			continue
		}
		if resp.StatusCode != http.StatusPermanentRedirect || resp.Header.Get("Location") != want {
			t.Errorf("%s: %s to %q, want 308 to %q", path, resp.Status, resp.Header.Get("Location"), want)
		}
	}
}

// The API's description is served without a key on every host, in both
// addressing modes.
func TestOpenAPIServed(t *testing.T) {
	for _, mode := range []string{"path", "subdomain"} {
		c := testConfig(nil)
		hosts := []string{""}
		if mode == "subdomain" {
			c = testConfig(func(c *config.Config) { c.Tenancy = config.Tenancy{Addressing: "subdomain", BaseDomain: "example.com"} })
			hosts = []string{"acme.example.com", "example.com", "admin.example.com"}
		}
		f := newServer(t, c, nil)
		for _, host := range hosts {
			req, _ := http.NewRequest("GET", f.URL+api.SpecPath, nil)
			if host != "" {
				req.Host = host
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK || !bytes.Equal(b, api.OpenAPI) {
				t.Errorf("%s %q: %s", mode, host, resp.Status)
			}
		}
	}
}
