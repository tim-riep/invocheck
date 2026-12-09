package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/store"
)

type callbackJSON struct {
	URL         string     `json:"url"`
	State       string     `json:"state"`
	Attempts    int        `json:"attempts"`
	MaxAttempts int        `json:"max_attempts"`
	NextAt      *time.Time `json:"next_at"`
	LastStatus  int        `json:"last_status"`
	LastError   string     `json:"last_error"`
}

// hook is a callback receiver that answers with the statuses in turn.
type hook struct {
	*httptest.Server
	mu       sync.Mutex
	statuses []int
	hdrs     []http.Header
	bodies   [][]byte
}

func newHook(t *testing.T, statuses ...int) *hook {
	h := &hook{statuses: statuses}
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h.mu.Lock()
		h.hdrs, h.bodies = append(h.hdrs, r.Header), append(h.bodies, b)
		st := h.statuses[min(len(h.hdrs), len(h.statuses))-1]
		h.mu.Unlock()
		w.WriteHeader(st)
	}))
	t.Cleanup(h.Close)
	return h
}

func (f *fixture) setSecret(t *testing.T, slug, secret string) {
	t.Helper()
	tn, err := f.db.TenantBySlug(context.Background(), slug)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.SetTenantCallbackSecret(context.Background(), tn.ID, secret); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) callbackState(t *testing.T, slug, id string) callbackJSON {
	t.Helper()
	resp, b := f.do(t, "GET", slug, "/api/v1/jobs/"+id)
	var j struct {
		Callback *callbackJSON `json:"callback"`
	}
	if resp.StatusCode != 200 || json.Unmarshal(b, &j) != nil || j.Callback == nil {
		t.Fatalf("GET job: %s %s", resp.Status, b)
	}
	return *j.Callback
}

func localCallbacks(c *config.Config) {
	c.Callback.AllowPrivate, c.Callback.AllowInsecure = true, true
	c.Callback.Schedule = []config.Duration{config.Duration(time.Minute)}
}

func TestCallbackJob(t *testing.T) {
	s := newServer(t, testConfig(localCallbacks), nil)
	h := newHook(t, 500, 200)
	const secret = "a-callback-secret-of-acme-0123456789"
	s.setSecret(t, "acme", secret)
	id := s.submit(t, "acme", read(t, validCase), "?callback_url="+url.QueryEscape(h.URL+"/hook?ref=42"))
	if j := s.wait(t, "acme", id); j.Mode != "callback" || j.Status != "done" {
		t.Fatalf("%+v", j)
	}
	ctx := context.Background()
	if err := s.cb.RunDue(ctx); err != nil {
		t.Fatal(err)
	}
	c := s.callbackState(t, "acme", id)
	if c.State != "pending" || c.Attempts != 1 || c.MaxAttempts != 2 || c.LastStatus != 500 || c.NextAt == nil || c.URL != h.URL+"/hook?ref=42" {
		t.Errorf("after the first attempt: %+v", c)
	}
	s.clock.Advance(time.Minute)
	s.cb.RunDue(ctx)
	if c := s.callbackState(t, "acme", id); c.State != "delivered" || c.Attempts != 2 || c.LastStatus != 200 {
		t.Errorf("after the second attempt: %+v", c)
	}
	// The body is the job with its report, signed with the tenant's secret.
	hdr, body := h.hdrs[1], h.bodies[1]
	ts, _ := strconv.ParseInt(hdr.Get(callback.HeaderTimestamp), 10, 64)
	if !callback.Verify(secret, ts, body, hdr.Get(callback.HeaderSignature)) || hdr.Get(callback.HeaderJob) != id || hdr.Get(callback.HeaderAttempt) != "2" {
		t.Errorf("headers %v", hdr)
	}
	var j jobJSON
	if err := json.Unmarshal(body, &j); err != nil || j.ID != id || j.Status != "done" || j.Report == nil || j.Report.Verdict != "valid" ||
		j.URL != "/acme/api/v1/jobs/"+id || strings.Contains(string(body), `"callback":`) {
		t.Errorf("body %s", body)
	}
}

func TestCallbackSubmission(t *testing.T) {
	s := newServer(t, testConfig(localCallbacks), nil)
	h := newHook(t, 200)
	bad := func(query string, hdr []string, wantCode string) {
		t.Helper()
		resp, b := post(t, s.URL+"/acme/api/v1/jobs"+query, "application/xml", read(t, validCase), append([]string{"Authorization", s.bearer("acme")}, hdr...)...)
		if resp.StatusCode != 400 || errorCode(t, b) != wantCode {
			t.Errorf("%s %v: %s %s", query, hdr, resp.Status, b)
		}
	}
	// Without a secret, a callback job is refused.
	bad("?callback_url="+url.QueryEscape(h.URL), nil, "no_callback_secret")
	s.setSecret(t, "acme", "a-callback-secret-of-acme-0123456789")
	bad("?callback_url="+url.QueryEscape("ftp://example.com/x"), nil, "bad_callback_url")
	bad("", []string{"X-Callback-Url", "https://user:pw@example.com/"}, "bad_callback_url")
	// The header works as the query does; beta has no secret.
	resp, b := post(t, s.URL+"/acme/api/v1/jobs", "application/xml", read(t, validCase), "Authorization", s.bearer("acme"), "X-Callback-Url", h.URL)
	if resp.StatusCode != 202 {
		t.Fatalf("%s %s", resp.Status, b)
	}
	resp, b = post(t, s.URL+"/beta/api/v1/jobs", "application/xml", read(t, validCase), "Authorization", s.bearer("beta"), "X-Callback-Url", h.URL)
	if resp.StatusCode != 400 || errorCode(t, b) != "no_callback_secret" {
		t.Errorf("beta: %s %s", resp.Status, b)
	}
	// A multipart form field works too.
	ctype, body := multipartBody(t, map[string]string{"callback_url": h.URL}, read(t, validCase))
	resp, b = post(t, s.URL+"/acme/api/v1/jobs", ctype, body, "Authorization", s.bearer("acme"))
	if resp.StatusCode != 202 {
		t.Errorf("multipart: %s %s", resp.Status, b)
	}
	var j struct{ ID string }
	json.Unmarshal(b, &j)
	s.wait(t, "acme", j.ID)
	if c := s.callbackState(t, "acme", j.ID); c.State != "pending" || c.Attempts != 0 {
		t.Errorf("before the first attempt: %+v", c)
	}
	// Another tenant cannot see the job, nor its delivery.
	if resp, _ := s.do(t, "GET", "beta", "/api/v1/jobs/"+j.ID); resp.StatusCode != 404 {
		t.Errorf("beta sees acme's callback job: %s", resp.Status)
	}
}

// With the default policy a loopback URL is refused at submission.
func TestCallbackLoopbackRefused(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	s.setSecret(t, "acme", "a-callback-secret-of-acme-0123456789")
	for _, u := range []string{"https://127.0.0.1/hook", "https://[::1]:8443/", "http://example.com/"} {
		resp, b := post(t, s.URL+"/acme/api/v1/jobs?callback_url="+url.QueryEscape(u), "application/xml", read(t, validCase), "Authorization", s.bearer("acme"))
		if resp.StatusCode != 400 || errorCode(t, b) != "bad_callback_url" {
			t.Errorf("%s: %s %s", u, resp.Status, b)
		}
	}
}

// A delivery that failed for good is made again by POST
// /jobs/{id}/callback, with a full schedule and attempts from 1; a
// pending one, a job without a callback and an expired one are refused.
func TestCallbackRedeliver(t *testing.T) {
	s := newServer(t, testConfig(localCallbacks), nil)
	h := newHook(t, 503, 503, 200)
	const secret = "a-callback-secret-of-acme-0123456789"
	s.setSecret(t, "acme", secret)
	id := s.submit(t, "acme", read(t, validCase), "?callback_url="+url.QueryEscape(h.URL+"/hook"))
	s.wait(t, "acme", id)
	ctx := context.Background()
	// Still pending (the loop of the server may have made the first
	// attempt already).
	if resp, b := s.do(t, "POST", "acme", "/api/v1/jobs/"+id+"/callback"); resp.StatusCode != 409 || !strings.Contains(string(b), "delivery_pending") {
		t.Fatalf("pending: %s %s", resp.Status, b)
	}
	for range 2 {
		s.cb.RunDue(ctx)
		s.clock.Advance(time.Minute)
	}
	if c := s.callbackState(t, "acme", id); c.State != "failed" || c.Attempts != 2 {
		t.Fatalf("before: %+v", c)
	}
	resp, b := s.do(t, "POST", "acme", "/api/v1/jobs/"+id+"/callback")
	var c callbackJSON
	if resp.StatusCode != 202 || json.Unmarshal(b, &c) != nil || c.State != "pending" || c.Attempts != 0 || c.MaxAttempts != 2 || c.LastStatus != 503 {
		t.Fatalf("redeliver: %s %s", resp.Status, b)
	}
	s.cb.RunDue(ctx)
	if c := s.callbackState(t, "acme", id); c.State != "delivered" || c.Attempts != 1 || c.LastStatus != 200 {
		t.Fatalf("after: %+v", c)
	}
	h.mu.Lock()
	hdr := h.hdrs[len(h.hdrs)-1]
	h.mu.Unlock()
	if hdr.Get(callback.HeaderAttempt) != "1" || hdr.Get(callback.HeaderJob) != id {
		t.Errorf("headers %v", hdr)
	}
	// The redelivery is in the audit log, so in the job's history, as
	// the panel's is.
	resp, b = s.do(t, "GET", "acme", "/api/v1/jobs/"+id+"/history")
	var hist api.HistoryResponse
	if resp.StatusCode != 200 || json.Unmarshal(b, &hist) != nil {
		t.Fatalf("history: %s %s", resp.Status, b)
	}
	if e := hist.Events[len(hist.Events)-1]; e.Kind != store.AuditCallbackRedeliver || !strings.HasPrefix(e.Actor, "api key ") {
		t.Errorf("history %+v", hist.Events)
	}
	// Another tenant's key: not found.
	if resp, _ := s.do(t, "POST", "beta", "/api/v1/jobs/"+id+"/callback"); resp.StatusCode != 404 {
		t.Errorf("beta: %s", resp.Status)
	}
	// A job without a callback.
	poll := s.submit(t, "acme", read(t, validCase), "")
	s.wait(t, "acme", poll)
	if resp, b := s.do(t, "POST", "acme", "/api/v1/jobs/"+poll+"/callback"); resp.StatusCode != 409 || !strings.Contains(string(b), "no_callback") {
		t.Errorf("poll job: %s %s", resp.Status, b)
	}
	// Past its expiry.
	s.clock.Advance(48 * time.Hour)
	if resp, _ := s.do(t, "POST", "acme", "/api/v1/jobs/"+id+"/callback"); resp.StatusCode != 410 {
		t.Errorf("expired: %s", resp.Status)
	}
}
