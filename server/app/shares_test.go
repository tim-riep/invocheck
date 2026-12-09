package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
)

// syncJob checks the valid case synchronously with the HTML report and
// returns the job's id.
func (f *panelFixture) syncJob(t *testing.T, slug string) string {
	t.Helper()
	req, _ := http.NewRequest("POST", f.URL+"/"+slug+"/api/v1/check?html=1", strings.NewReader(string(read(t, validCase))))
	req.Header.Set("Content-Type", "application/xml")
	req.Header.Set("Authorization", "Bearer "+f.keys[slug])
	resp, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r struct{ ID string }
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || resp.StatusCode != 200 || r.ID == "" {
		t.Fatalf("check: %s %v", resp.Status, err)
	}
	return r.ID
}

// apiDo sends an API request of the tenant and decodes a JSON answer into v.
func (f *panelFixture) apiDo(t *testing.T, method, slug, path string, v any) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, f.URL+"/"+slug+"/api/v1"+path, nil)
	req.Header.Set("Authorization", "Bearer "+f.keys[slug])
	resp, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if v != nil && resp.StatusCode < 300 {
		if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
			t.Fatal(err)
		}
	}
	return resp
}

// open fetches a share link without a key or cookie.
func (f *panelFixture) open(t *testing.T, link string) (*http.Response, string) {
	t.Helper()
	resp, err := f.Client().Get(link)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, string(b)
}

// A share link made by the API shows the job's HTML report without an
// account, counts its views, works only below its tenant, and stops
// when revoked, when the job is deleted and when it expires.
func TestShareLinksAPI(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	id := f.syncJob(t, "acme")

	var s api.ShareResponse
	resp := f.apiDo(t, "POST", "acme", "/jobs/"+id+"/shares?days=7", &s)
	if resp.StatusCode != http.StatusCreated || s.ID == "" || s.JobID != id {
		t.Fatalf("create: %s %+v", resp.Status, s)
	}
	if !strings.HasPrefix(s.URL, f.URL+"/acme/share/"+store.ShareTokenPrefix) || !strings.HasPrefix(s.URL[len(f.URL+"/acme/share/"):], s.Hint) {
		t.Fatalf("url %q, hint %q", s.URL, s.Hint)
	}
	if d := time.Until(s.ExpiresAt); d < 6*24*time.Hour || d > 7*24*time.Hour+time.Minute {
		// The job's expiry (buffer.ttl) may bound it.
		if j, _ := f.db.Job(ctx, acme.ID, id); j == nil || !s.ExpiresAt.Equal(j.ExpiresAt.Truncate(time.Second)) {
			t.Errorf("expires %v", s.ExpiresAt)
		}
	}
	if !strings.HasPrefix(s.CreatedBy, "api key test") {
		t.Errorf("created by %q", s.CreatedBy)
	}

	resp, body := f.open(t, s.URL)
	wantStatus(t, "open", resp, body, 200)
	if !strings.Contains(body, "<html") || resp.Header.Get("Content-Type") != "text/html; charset=utf-8" ||
		!strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'none'") ||
		resp.Header.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(resp.Header.Get("X-Robots-Tag"), "noindex") {
		t.Errorf("shared report: %v %.200s", resp.Header, body)
	}
	f.open(t, s.URL)

	var l api.ShareListResponse
	if resp := f.apiDo(t, "GET", "acme", "/jobs/"+id+"/shares", &l); resp.StatusCode != 200 || len(l.Shares) != 1 ||
		l.Shares[0].Views != 2 || l.Shares[0].LastViewedAt == nil || l.Shares[0].URL != "" {
		t.Fatalf("list: %s %+v", resp.Status, l)
	}

	// Another tenant's prefix, a changed token, other methods: not found.
	token := s.URL[strings.LastIndex(s.URL, "/")+1:]
	for _, link := range []string{f.URL + "/beta/share/" + token, s.URL + "x", f.URL + "/acme/share/", s.URL + "/x"} {
		if resp, body := f.open(t, link); resp.StatusCode != http.StatusNotFound || strings.Contains(body, id) {
			t.Errorf("%s: %s", link, resp.Status)
		}
	}
	if resp, err := f.Client().Post(s.URL, "text/plain", nil); err != nil || resp.StatusCode != http.StatusNotFound {
		t.Errorf("POST: %v %v", resp, err)
	}
	// Beta cannot see or revoke acme's links.
	if resp := f.apiDo(t, "GET", "beta", "/jobs/"+id+"/shares", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("beta list: %s", resp.Status)
	}
	if resp := f.apiDo(t, "DELETE", "beta", "/jobs/"+id+"/shares/"+s.ID, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("beta revoke: %s", resp.Status)
	}
	if resp := f.apiDo(t, "POST", "acme", "/jobs/"+id+"/shares?days=0", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("days=0: %s", resp.Status)
	}

	// Revoked.
	if resp := f.apiDo(t, "DELETE", "acme", "/jobs/"+id+"/shares/"+s.ID, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke: %s", resp.Status)
	}
	if resp, _ := f.open(t, s.URL); resp.StatusCode != http.StatusNotFound {
		t.Errorf("revoked: %s", resp.Status)
	}
	if resp := f.apiDo(t, "DELETE", "acme", "/jobs/"+id+"/shares/"+s.ID, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("revoke again: %s", resp.Status)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Limit: 10})
	var actions []string
	for _, e := range es {
		if e.Target == id {
			actions = append(actions, e.Action)
		}
	}
	if strings.Join(actions, " ") != "share.revoke share.create" {
		t.Errorf("audit: %v", actions)
	}

	// Expired: a one-day link a day and a minute later.
	resp = f.apiDo(t, "POST", "acme", "/jobs/"+id+"/shares?days=1", &s)
	if resp.StatusCode != http.StatusCreated {
		t.Fatal(resp.Status)
	}
	f.clock.Advance(24*time.Hour + time.Minute)
	if resp, _ := f.open(t, s.URL); resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusGone {
		t.Errorf("expired: %s", resp.Status)
	}
	if n, err := f.db.DeleteExpiredShares(ctx, 100); err != nil || n != 1 {
		t.Errorf("sweep: %d %v", n, err)
	}

	// The job deleted: its links go with it.
	id2 := f.syncJob(t, "acme")
	resp = f.apiDo(t, "POST", "acme", "/jobs/"+id2+"/shares", &s)
	if resp.StatusCode != http.StatusCreated {
		t.Fatal(resp.Status)
	}
	if resp := f.apiDo(t, "DELETE", "acme", "/jobs/"+id2, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete job: %s", resp.Status)
	}
	if resp, _ := f.open(t, s.URL); resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusGone {
		t.Errorf("job deleted: %s", resp.Status)
	}
}

var secretBox = regexp.MustCompile(`<div class="secret"><code>([^<]+)</code>`)

// A member shares a report from the job's page, sees the link once and
// its views, and revokes it.
func TestShareLinksPanel(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	id := f.syncJob(t, "acme")
	b := f.english(t)
	b.login("acme", "member@acme.test")
	resp, body := b.get("/acme/panel/jobs/" + id)
	wantStatus(t, "job page", resp, body, 200)
	if !strings.Contains(body, "Create a share link") || !strings.Contains(body, `action="/acme/panel/jobs/`+id+`/shares"`) {
		t.Fatalf("job page: %.3000s", body)
	}
	resp, body = b.post("/acme/panel/jobs/"+id+"/shares", url.Values{"days": {"500"}})
	wantStatus(t, "days 500", resp, body, http.StatusBadRequest)
	b.get("/acme/panel/jobs/" + id)
	resp, body = b.post("/acme/panel/jobs/"+id+"/shares", url.Values{"days": {"14"}})
	wantStatus(t, "create", resp, body, 200)
	m := secretBox.FindStringSubmatch(body)
	if m == nil || !strings.HasPrefix(m[1], f.URL+"/acme/share/ics_") || !strings.Contains(body, "member@acme.test") {
		t.Fatalf("created: %.4000s", body)
	}
	link := m[1]
	if resp, body := f.open(t, link); resp.StatusCode != 200 || !strings.Contains(body, "<html") {
		t.Fatalf("open: %s", resp.Status)
	}
	resp, body = b.get("/acme/panel/jobs/" + id)
	if strings.Contains(body, link) || !strings.Contains(body, "<td>1 · ") {
		t.Errorf("page after: %.4000s", body)
	}
	ss, _ := f.db.Shares(ctx, acme.ID, id)
	if len(ss) != 1 {
		t.Fatalf("shares %v", ss)
	}
	// Another tenant's user cannot revoke it.
	ob := f.english(t)
	ob.login("beta", "owner@beta.test")
	if resp, _ := ob.post("/beta/panel/jobs/"+id+"/shares/"+ss[0].ID+"/revoke", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("beta revoke: %s", resp.Status)
	}
	resp, body = b.post("/acme/panel/jobs/"+id+"/shares/"+ss[0].ID+"/revoke", nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("revoke: %s %s", resp.Status, body)
	}
	if resp, body := f.open(t, link); resp.StatusCode != http.StatusNotFound || !strings.Contains(body, "revoked") {
		t.Errorf("revoked: %s %s", resp.Status, body)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditShareCreate, Limit: 10})
	if len(es) != 1 || es[0].Actor != "member@acme.test" || es[0].Target != id {
		t.Errorf("audit: %+v", es)
	}
}

// The request log cuts the tokens of share links (httpx.LogPath) by the
// prefix the store gives them.
func TestShareTokenPrefixLogged(t *testing.T) {
	if httpx.ShareTokenPrefix != store.ShareTokenPrefix {
		t.Fatalf("httpx.ShareTokenPrefix %q, store.ShareTokenPrefix %q", httpx.ShareTokenPrefix, store.ShareTokenPrefix)
	}
	if httpx.SubmitTokenPrefix != store.SubmitTokenPrefix {
		t.Fatalf("httpx.SubmitTokenPrefix %q, store.SubmitTokenPrefix %q", httpx.SubmitTokenPrefix, store.SubmitTokenPrefix)
	}
	if token, _ := store.NewSubmitToken(); httpx.LogPath("/acme/submit/"+token) != "/acme/submit/"+store.SubmitHint(token)+"..." {
		t.Errorf("LogPath of a submission link: %s", httpx.LogPath("/acme/submit/"+token))
	}
	token, _ := store.NewShareToken()
	if p := httpx.LogPath("/acme/share/" + token); strings.Contains(p, token) || p != "/acme/share/"+store.ShareHint(token)+"..." {
		t.Errorf("LogPath: %s", p)
	}
}
