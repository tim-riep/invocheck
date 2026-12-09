package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/store"
)

// apiJSON sends an API request of the tenant with a JSON body and decodes
// a JSON answer into v.
func (f *panelFixture) apiJSON(t *testing.T, method, slug, path, body string, v any) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, f.URL+"/"+slug+"/api/v1"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.keys[slug])
	resp, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if v != nil && resp.StatusCode < 300 {
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatalf("%s %s: %v %s", method, path, err, b)
		}
	}
	return resp
}

// The API makes, lists and deletes the tenant's submission links like
// the panel: the link of the answer takes uploads, the list counts them,
// another tenant's key sees and deletes none of them, bad input is
// refused, and the audit log names the key.
func TestSubmitLinksAPI(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")

	for _, bad := range []string{``, `{}`, `{"name":""}`, `{"name":"   "}`, `{"name":"` + strings.Repeat("x", 101) + `"}`,
		`{"name":"Bolt","days":731}`, `{"name":"Bolt","days":-1}`, `{"name":"Bolt","color":"red"}`, `{"name":"a\u0000b"}`} {
		if resp := f.apiJSON(t, "POST", "acme", "/submit-links", bad, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %s", bad, resp.Status)
		}
	}
	var l api.SubmitLinkResponse
	resp := f.apiJSON(t, "POST", "acme", "/submit-links", `{"name":" Bolt GmbH ","days":30}`, &l)
	if resp.StatusCode != http.StatusCreated || l.Name != "Bolt GmbH" || !strings.HasPrefix(l.URL, f.URL+"/acme/submit/icu_") ||
		!strings.HasPrefix(l.URL, f.URL+"/acme/submit/"+l.Hint) || l.Expired || l.Uploads != 0 ||
		l.ExpiresAt.Sub(l.CreatedAt).Hours() != 30*24 || !strings.HasPrefix(l.CreatedBy, "api key ") {
		t.Fatalf("create: %s %+v", resp.Status, l)
	}
	var d api.SubmitLinkResponse
	if resp := f.apiJSON(t, "POST", "acme", "/submit-links", `{"name":"Default"}`, &d); resp.StatusCode != http.StatusCreated ||
		d.ExpiresAt.Sub(d.CreatedAt).Hours() != api.SubmitDays*24 {
		t.Fatalf("default days: %s %+v", resp.Status, d)
	}

	// The link takes an upload, which the list counts.
	if resp, body := f.submit(t, l.URL, read(t, invalidCase)); resp.StatusCode != 200 || !strings.Contains(body, "verdict invalid") {
		t.Fatalf("submit: %s %.2000s", resp.Status, body)
	}
	var list api.SubmitLinkListResponse
	if resp := f.apiJSON(t, "GET", "acme", "/submit-links", "", &list); resp.StatusCode != 200 || len(list.Links) != 2 {
		t.Fatalf("list: %s %+v", resp.Status, list)
	}
	var got *api.SubmitLinkResponse
	for i := range list.Links {
		if list.Links[i].ID == l.ID {
			got = &list.Links[i]
		}
	}
	if got == nil || got.URL != "" || got.Uploads != 1 || got.LastUploadAt == nil {
		t.Fatalf("listed: %+v", got)
	}
	// The panel lists it too.
	b := f.english(t)
	b.login("acme", "owner@acme.test")
	if _, body := b.get("/acme/panel/links"); !strings.Contains(body, "Bolt GmbH") {
		t.Error("not on the panel's page")
	}

	// Beta's key: an empty list, and acme's link is not found.
	var bl api.SubmitLinkListResponse
	if resp := f.apiJSON(t, "GET", "beta", "/submit-links", "", &bl); resp.StatusCode != 200 || len(bl.Links) != 0 {
		t.Fatalf("beta's list: %s %+v", resp.Status, bl)
	}
	if resp := f.apiJSON(t, "DELETE", "beta", "/submit-links/"+l.ID, "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("beta deletes: %s", resp.Status)
	}

	if resp := f.apiJSON(t, "DELETE", "acme", "/submit-links/"+l.ID, "", nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %s", resp.Status)
	}
	if resp := f.apiJSON(t, "DELETE", "acme", "/submit-links/"+l.ID, "", nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete again: %s", resp.Status)
	}
	if resp, _ := f.open(t, l.URL); resp.StatusCode != http.StatusNotFound {
		t.Errorf("deleted link: %s", resp.Status)
	}
	for _, action := range []string{store.AuditSubmitLinkCreate, store.AuditSubmitLinkDelete} {
		es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: action, Limit: 5})
		if len(es) == 0 || !strings.HasPrefix(es[0].Actor, "api key ") {
			t.Errorf("audit %s: %+v", action, es)
		}
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSubmitLinkDelete, Limit: 5})
	if len(es) != 1 || es[0].Target != "Bolt GmbH" {
		t.Errorf("delete's audit: %+v", es)
	}
}
