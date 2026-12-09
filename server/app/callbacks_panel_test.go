package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

// The callbacks page lists the tenant's deliveries; the job page shows
// its callback; a failed one is delivered again from either, recorded
// in the audit log.
func TestPanelCallbacks(t *testing.T) {
	f := newPanelServer(t, localCallbacks, true)
	ctx := context.Background()
	h := newHook(t, 500)
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	if err := f.db.SetTenantCallbackSecret(ctx, acme.ID, "a-callback-secret-of-acme-0123456789"); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", f.URL+"/acme/api/v1/jobs?callback_url="+url.QueryEscape(h.URL+"/hook"), strings.NewReader(string(read(t, validCase))))
	req.Header.Set("Content-Type", "application/xml")
	req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
	resp, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	js, _ := f.db.Jobs(ctx, acme.ID, store.JobFilter{Limit: 1})
	if resp.StatusCode != http.StatusAccepted || len(js) != 1 {
		t.Fatalf("submit: %s %v", resp.Status, js)
	}
	id := js[0].ID
	for deadline := time.Now().Add(30 * time.Second); ; {
		if x, err := f.db.Delivery(ctx, acme.ID, id); err == nil && x.State == store.DeliveryFailed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the delivery did not fail")
		}
		f.cb.RunDue(ctx)
		f.clock.Advance(time.Minute)
		time.Sleep(10 * time.Millisecond)
	}

	b := f.english(t)
	b.login("acme", "member@acme.test")
	resp, body := b.get("/acme/panel/")
	if !strings.Contains(body, "Callbacks that failed for good: 1") {
		t.Errorf("overview: %.2000s", body)
	}
	resp, body = b.get("/acme/panel/callbacks?state=failed")
	wantStatus(t, "callbacks page", resp, body, 200)
	if !strings.Contains(body, "/acme/panel/jobs/"+id) || !strings.Contains(body, `class="delivery failed"`) || !strings.Contains(body, "Deliver again") {
		t.Errorf("callbacks page: %.2000s", body)
	}
	resp, body = b.get("/acme/panel/callbacks?state=delivered")
	if strings.Contains(body, id) {
		t.Errorf("delivered list shows the failed one")
	}
	resp, body = b.get("/acme/panel/jobs/" + id)
	if !strings.Contains(body, h.URL+"/hook") || !strings.Contains(body, "HTTP 500") || !strings.Contains(body, `action="/acme/panel/jobs/`+id+`/callback"`) {
		t.Errorf("job page: %.3000s", body)
	}
	// The job page and the API show each attempt, newest first.
	x, _ := f.db.Delivery(ctx, acme.ID, id)
	if !strings.Contains(body, fmt.Sprintf("History of the attempts (%d)", x.Attempts)) || !strings.Contains(body, "failed for good") ||
		!strings.Contains(body, "retried later") || strings.Count(body, "answered 500") < x.Attempts {
		t.Errorf("job page history: %.4000s", body)
	}
	var hist struct {
		State    string `json:"state"`
		Attempts int    `json:"attempts"`
		History  []struct {
			Attempt    int    `json:"attempt"`
			Status     int    `json:"status"`
			Error      string `json:"error"`
			DurationMS *int64 `json:"duration_ms"`
			State      string `json:"state"`
		} `json:"history"`
	}
	apiGet := func(path string, into any) int {
		t.Helper()
		req, _ := http.NewRequest("GET", f.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
		resp, err := f.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if into != nil {
			json.NewDecoder(resp.Body).Decode(into)
		}
		return resp.StatusCode
	}
	if c := apiGet("/acme/api/v1/jobs/"+id+"/callback", &hist); c != 200 || hist.State != "failed" || len(hist.History) != x.Attempts {
		t.Fatalf("API history: %d %+v", c, hist)
	}
	for i, a := range hist.History {
		if a.Attempt != x.Attempts-i || a.Status != 500 || !strings.Contains(a.Error, "500") || a.DurationMS == nil {
			t.Errorf("API attempt %d: %+v", i, a)
		}
	}
	if hist.History[0].State != "failed" || hist.History[len(hist.History)-1].State != "pending" {
		t.Errorf("API states: %+v", hist.History)
	}
	resp, body = b.post("/acme/panel/jobs/"+id+"/callback", url.Values{"from": {"list"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/acme/panel/callbacks?state=pending" {
		t.Fatalf("redeliver: %s %s", resp.Status, body)
	}
	if x, err := f.db.Delivery(ctx, acme.ID, id); err != nil || x.State != store.DeliveryPending || x.Attempts != 0 {
		t.Fatalf("after: %+v %v", x, err)
	}
	// Redelivered: the earlier attempts stay in the history.
	n := len(hist.History)
	hist.History = nil
	if c := apiGet("/acme/api/v1/jobs/"+id+"/callback", &hist); c != 200 || hist.State != "pending" || hist.Attempts != 0 || len(hist.History) != n {
		t.Errorf("API history after the redelivery: %d %+v", c, hist)
	}
	// A job without a callback has none.
	js, _ = f.db.Jobs(ctx, acme.ID, store.JobFilter{Limit: 10})
	for _, j := range js {
		if j.Mode != store.ModeCallback {
			if c := apiGet("/acme/api/v1/jobs/"+j.ID+"/callback", nil); c != http.StatusConflict {
				t.Errorf("job of mode %s: %d", j.Mode, c)
			}
		}
	}
	b.get("/acme/panel/jobs/" + id)
	resp, body = b.post("/acme/panel/jobs/"+id+"/callback", nil)
	wantStatus(t, "redeliver while pending", resp, body, http.StatusConflict)
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditCallbackRedeliver, Limit: 10})
	if len(es) != 1 || es[0].Target != id || es[0].Actor != "member@acme.test" {
		t.Errorf("audit: %+v", es)
	}

	// Failed again and then past the job's expiry: the overview has no
	// note any more and the list offers no redelivery (review BU1).
	for deadline := time.Now().Add(30 * time.Second); ; {
		if x, err := f.db.Delivery(ctx, acme.ID, id); err == nil && x.State == store.DeliveryFailed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the delivery did not fail again")
		}
		f.cb.RunDue(ctx)
		f.clock.Advance(time.Minute)
		time.Sleep(10 * time.Millisecond)
	}
	f.clock.Advance(25 * time.Hour)
	b = f.english(t)
	b.login("acme", "member@acme.test")
	if _, body = b.get("/acme/panel/"); strings.Contains(body, "Callbacks that failed for good") {
		t.Errorf("overview after the expiry: %.2000s", body)
	}
	resp, body = b.get("/acme/panel/callbacks?state=failed")
	wantStatus(t, "callbacks page after the expiry", resp, body, 200)
	if !strings.Contains(body, "expired, cannot be delivered again") || strings.Contains(body, "Deliver again") {
		t.Errorf("callbacks page after the expiry: %.3000s", body)
	}
}
