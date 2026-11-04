package workerapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
)

type fake struct {
	got checker.Request
	bd  []byte
}

func (f *fake) Check(_ context.Context, req checker.Request) (*invocheck.Report, error) {
	f.got = req
	rep := &invocheck.Report{Format: invocheck.BillingDocument, Language: req.Language, Valid: true, Verdict: invocheck.VerdictValid, BillingDocument: f.bd}
	if req.HTML {
		rep.HTML = []byte("<html>report</html>")
	}
	return rep, nil
}

func (f *fake) InFlight() int { return 0 }

const secret = "0123456789abcdef"

func post(t *testing.T, h http.Handler, auth string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, CheckPath, bytes.NewReader([]byte("<Invoice/>")))
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestCheck(t *testing.T) {
	bd, err := os.ReadFile(filepath.Join("..", "..", "tests", "cases", "BASE", "valid-header-invoice.xml"))
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{bd: bd}
	h := Handler(Options{Worker: f, Secret: secret, Slots: 2, MaxBody: 1 << 20})
	w := post(t, h, "Bearer "+secret, map[string]string{HeaderTenant: "7", HeaderMode: "poll", HeaderLang: "en", HeaderHTML: "1", HeaderCheck: "abcdefghijklmnopqrstuvwxyz"})
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	if f.got.TenantID != 7 || f.got.Mode != "poll" || f.got.ID != "abcdefghijklmnopqrstuvwxyz" || f.got.Language != "en" || !f.got.HTML || string(f.got.Data) != "<Invoice/>" {
		t.Errorf("request %+v", f.got)
	}
	var env Envelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Report == nil || env.Report.Verdict != invocheck.VerdictValid || string(env.HTML) != "<html>report</html>" {
		t.Errorf("envelope %+v", env)
	}
	if !env.Key.Countable || len(env.Key.Hash) != 64 {
		t.Errorf("key %+v", env.Key)
	}
}

func TestAuthAndHeaders(t *testing.T) {
	h := Handler(Options{Worker: &fake{}, Secret: secret, Slots: 1, MaxBody: 4})
	for _, auth := range []string{"", "Bearer wrong", "Basic " + secret, secret} {
		if w := post(t, h, auth, nil); w.Code != http.StatusUnauthorized {
			t.Errorf("%q: status %d", auth, w.Code)
		}
	}
	for _, p := range []string{HealthPath, StatsPath} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s without the secret: %d", p, w.Code)
		}
	}
	for _, hdr := range []map[string]string{{HeaderTenant: "x"}, {HeaderTenant: "-1"}, {HeaderMode: "batch"}, {HeaderLang: "fr"}, {HeaderCheck: "a b"}} {
		if w := post(t, Handler(Options{Worker: &fake{}, Secret: secret, MaxBody: 1 << 20}), "Bearer "+secret, hdr); w.Code != http.StatusBadRequest {
			t.Errorf("%v: status %d", hdr, w.Code)
		}
	}
	if w := post(t, h, "Bearer "+secret, nil); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("too large: %d", w.Code)
	}
	if w := post(t, Handler(Options{Worker: &fake{}, MaxBody: 1 << 20}), "Bearer ", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("empty secret: %d", w.Code)
	}
}

func TestHealthAndStats(t *testing.T) {
	h := Handler(Options{Worker: &fake{}, Secret: secret, Slots: 3, MaxBody: 1 << 20})
	post(t, h, "Bearer "+secret, nil)
	for _, p := range []string{HealthPath, StatsPath} {
		r := httptest.NewRequest(http.MethodGet, p, nil)
		r.Header.Set("Authorization", "Bearer "+secret)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Errorf("%s: %d", p, w.Code)
		}
		if p == StatsPath {
			var s Stats
			if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil || s.Checks != 1 || s.Slots != 3 {
				t.Errorf("stats %+v %v", s, err)
			}
		}
	}
}

// The upload slots (Options.Uploads) are taken after the secret is
// checked: a request without the secret is refused with 401 even when
// every slot is taken, and an authorised one gets the limiter's answer.
func TestUploadSlotsAfterSecret(t *testing.T) {
	var wrapped int
	full := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			wrapped++
			w.WriteHeader(http.StatusServiceUnavailable)
		})
	}
	h := Handler(Options{Worker: &fake{}, Secret: secret, MaxBody: 1 << 20, Uploads: full})
	if w := post(t, h, "Bearer wrong", nil); w.Code != http.StatusUnauthorized || wrapped != 0 {
		t.Errorf("without the secret: status %d, limiter reached %d times", w.Code, wrapped)
	}
	if w := post(t, h, "Bearer "+secret, nil); w.Code != http.StatusServiceUnavailable || wrapped != 1 {
		t.Errorf("with the secret: status %d, limiter reached %d times", w.Code, wrapped)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, HealthPath, nil)
	r.Header.Set("Authorization", "Bearer "+secret)
	if h.ServeHTTP(w, r); w.Code != http.StatusOK || wrapped != 1 {
		t.Errorf("health: status %d, limiter reached %d times", w.Code, wrapped)
	}
}
