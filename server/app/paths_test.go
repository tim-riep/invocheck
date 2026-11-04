package app

import (
	"net/http"
	"testing"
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
