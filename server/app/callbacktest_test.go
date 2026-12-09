package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/store"
)

// A test delivery to a callback receiver from the callbacks page and by
// the API: signed with the tenant's secret, the answer shown, refused
// without a secret or for a URL a callback may not go to, recorded in
// the audit log, bounded per tenant.
func TestCallbackTest(t *testing.T) {
	f := newPanelServer(t, localCallbacks, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	h := newHook(t, 200, 500)
	b := f.english(t)
	b.login("acme", "member@acme.test")

	resp, body := b.get("/acme/panel/callbacks")
	wantStatus(t, "callbacks page", resp, body, 200)
	if !strings.Contains(body, `action="/acme/panel/callbacks/test"`) {
		t.Fatalf("no test form: %.3000s", body)
	}
	// No secret yet: nothing is sent.
	resp, body = b.post("/acme/panel/callbacks/test", url.Values{"url": {h.URL + "/hook?token=t0k"}})
	wantStatus(t, "test without a secret", resp, body, http.StatusConflict)
	if !strings.Contains(body, "no callback secret") {
		t.Errorf("without a secret: %.3000s", body)
	}
	const secret = "a-callback-secret-of-acme-0123456789"
	if err := f.db.SetTenantCallbackSecret(ctx, acme.ID, secret); err != nil {
		t.Fatal(err)
	}
	resp, body = b.post("/acme/panel/callbacks/test", url.Values{"url": {h.URL + "/hook?token=t0k"}})
	wantStatus(t, "test", resp, body, 200)
	if !strings.Contains(body, "Delivered: the receiver answered HTTP 200") || !strings.Contains(body, "X-Invocheck-Signature: v1=") || !strings.Contains(body, h.URL+"/hook?token=t0k") {
		t.Errorf("result: %.4000s", body)
	}
	h.mu.Lock()
	hdr, sent := h.hdrs[0], h.bodies[0]
	h.mu.Unlock()
	ts, _ := strconv.ParseInt(hdr.Get(callback.HeaderTimestamp), 10, 64)
	if !callback.Verify(secret, ts, sent, hdr.Get(callback.HeaderSignature)) || hdr.Get(callback.HeaderTest) == "" || hdr.Get(callback.HeaderJob) != "" {
		t.Errorf("request: %v %s", hdr, sent)
	}
	// The receiver refuses: shown, not an error of the page.
	resp, body = b.post("/acme/panel/callbacks/test", url.Values{"url": {h.URL + "/hook"}})
	wantStatus(t, "refused test", resp, body, 200)
	if !strings.Contains(body, "Not delivered") || !strings.Contains(body, "500") {
		t.Errorf("refused: %.4000s", body)
	}
	// A URL a callback may not go to.
	resp, body = b.post("/acme/panel/callbacks/test", url.Values{"url": {"ftp://example.com/x"}})
	wantStatus(t, "bad URL", resp, body, http.StatusBadRequest)
	resp, body = b.post("/acme/panel/callbacks/test", url.Values{"url": {""}})
	wantStatus(t, "no URL", resp, body, http.StatusBadRequest)

	// The audit log has the URL without its query.
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditCallbackTest, Limit: 10})
	if len(es) != 2 || es[1].Target != h.URL+"/hook" || es[1].Detail != "delivered" || es[1].Actor != "member@acme.test" || !strings.HasPrefix(es[0].Detail, "failed: ") {
		t.Errorf("audit: %+v", es)
	}

	// The API: 200 with the result.
	api := func(body string) (*http.Response, []byte) {
		req, _ := http.NewRequest("POST", f.URL+"/acme/api/v1/callbacks/test", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
		resp, err := f.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}
	r, out := api(`{"url":"` + h.URL + `/api-hook"}`)
	var res callback.TestResult
	if r.StatusCode != 200 || json.Unmarshal(out, &res) != nil || res.Delivered || res.Status != 500 || res.Body == "" || res.Signature == "" || !strings.HasPrefix(res.ID, "test_") {
		t.Fatalf("api: %s %s", r.Status, out)
	}
	if r, out = api(`{"url":"http://[::1"}`); r.StatusCode != 400 || !strings.Contains(string(out), "bad_callback_url") {
		t.Errorf("api bad URL: %s %s", r.Status, out)
	}
	if r, out = api(`{}`); r.StatusCode != 400 || !strings.Contains(string(out), "bad_request") {
		t.Errorf("api no URL: %s %s", r.Status, out)
	}
	// Two more make the tenant's five tests (two in the panel, three by
	// the API; refused ones do not count); the next waits.
	for i := 0; i < 2; i++ {
		if r, out = api(`{"url":"` + h.URL + `/api-hook"}`); r.StatusCode != 200 {
			t.Fatalf("test %d: %s %s", i+4, r.Status, out)
		}
	}
	if r, out = api(`{"url":"` + h.URL + `/api-hook"}`); r.StatusCode != http.StatusTooManyRequests || r.Header.Get("Retry-After") == "" || !strings.Contains(string(out), "too_many_tests") {
		t.Errorf("over the limit: %s %s", r.Status, out)
	}
	resp, body = b.post("/acme/panel/callbacks/test", url.Values{"url": {h.URL + "/hook"}})
	wantStatus(t, "panel over the limit", resp, body, http.StatusTooManyRequests)

	// Without a secret by the API: 409.
	if err := f.db.SetTenantCallbackSecret(ctx, acme.ID, ""); err != nil {
		t.Fatal(err)
	}
	if r, out = api(`{"url":"` + h.URL + `/api-hook"}`); r.StatusCode != http.StatusConflict || !strings.Contains(string(out), "no_callback_secret") {
		t.Errorf("api without a secret: %s %s", r.Status, out)
	}
	h.mu.Lock()
	n := len(h.hdrs)
	h.mu.Unlock()
	if n != 5 {
		t.Errorf("requests = %d, want 5", n)
	}
}
