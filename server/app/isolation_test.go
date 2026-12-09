package app

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/batches"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

// TestTenantIsolation walks every registered route of the API, the tenant
// panel and the admin panel with two tenants, acme (whose objects are
// asked for) and beta (who asks), and asserts that beta never reaches
// acme's objects: not at beta's address with acme's ids, not at acme's
// address with beta's session or key, and not in the admin panel. A new
// route with a wildcard this test does not know fails it, so the walk
// stays complete.
func TestTenantIsolation(t *testing.T) {
	f, rm, _ := newRetentionServer(t)
	ctx := context.Background()

	// acme's objects: a job, an archive of it, a user, an API key.
	admin := f.english(t)
	admin.adminLogin()
	resp, body := admin.post("/admin/tenants/acme", url.Values{"name": {"Acme"}, "enabled": {"on"}, "password_login": {"on"},
		"retention_days": {"7"}, "blob_provider": {"second"}})
	wantStatus(t, "retention on", resp, body, 200)
	am := f.english(t)
	am.login("acme", "member@acme.test")
	jobID := uploadInvoice(t, am, "acme")
	if _, err := rm.SweepNow(ctx); err != nil {
		t.Fatal(err)
	}
	acme, err := f.db.TenantBySlug(ctx, "acme")
	if err != nil {
		t.Fatal(err)
	}
	archives, err := f.db.Archives(ctx, acme.ID, 10, 0)
	if err != nil || len(archives) == 0 {
		t.Fatalf("no archive of acme: %v", err)
	}
	keys, err := f.db.APIKeys(ctx, acme.ID)
	if err != nil || len(keys) == 0 {
		t.Fatalf("no key of acme: %v", err)
	}
	userID := strconv.FormatInt(f.users["member@acme.test"].ID, 10)
	// A share link of acme's job, which beta must not revoke.
	_, shareHash := store.NewShareToken()
	if _, err := f.db.CreateShare(ctx, acme.ID, jobID, "isolationshare", shareHash, "", f.db.Now().Add(time.Hour), ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if ss, _ := f.db.Shares(ctx, acme.ID, jobID); len(ss) != 1 {
			t.Errorf("acme's share link after beta's requests: %v", ss)
		}
	})
	// A comment on acme's job, which beta must not delete.
	if _, err := f.db.AddComment(ctx, acme.ID, jobID, "isolationcomment", "member@acme.test", "acme's note"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.db.Comment(ctx, acme.ID, jobID, "isolationcomment"); err != nil {
			t.Errorf("acme's comment after beta's requests: %v", err)
		}
	})
	// acme's job stays open: beta must not mark it as handled.
	t.Cleanup(func() {
		if j, err := f.db.Job(ctx, acme.ID, jobID); err == nil && j.Handled != nil {
			t.Errorf("acme's job marked as handled by beta's requests: %+v", j.Handled)
		}
	})
	// acme's job stays assigned to its member: beta must not assign it
	// to another user or make it nobody's.
	if _, err := f.db.AssignJob(ctx, acme.ID, jobID, "member@acme.test", "member@acme.test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if j, err := f.db.Job(ctx, acme.ID, jobID); err == nil && (j.Assignee == nil || j.Assignee.Email != "member@acme.test") {
			t.Errorf("acme's job's assignee after beta's requests: %+v", j.Assignee)
		}
	})
	// A seller contact of acme, which beta must not see or delete.
	contact, _, err := f.db.PutSellerContact(ctx, acme.ID, "isolationcontact", store.SellerContactRow{Name: "Isolation Seller", Email: "isolation-contact@acme.test", NoAutoMail: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.db.SellerContact(ctx, acme.ID, contact.ID); err != nil {
			t.Errorf("acme's seller contact after beta's requests: %v", err)
		}
	})
	// Markers of acme's data that must not show up in beta's answers.
	markers := []string{jobID, "member@acme.test", "isolation-contact@acme.test"}

	// fill puts acme's ids into a pattern's wildcards.
	fill := func(pattern string) (method, path string) {
		method, path, _ = strings.Cut(pattern, " ")
		path = strings.TrimSuffix(path, "{$}")
		ids := map[string]string{"{slug}": "acme", "{domain}": "acme.test", "{action}": "disable", "{share}": "isolationshare", "{comment}": "isolationcomment"}
		switch {
		case strings.HasPrefix(path, "/panel/retention/"):
			ids["{id}"] = strconv.FormatInt(archives[0].ID, 10)
			ids["{file}"] = "invoice.xml"
		case strings.HasPrefix(path, "/panel/users/"):
			ids["{id}"] = userID
		case strings.HasPrefix(path, "/panel/keys/"):
			ids["{id}"] = strconv.FormatInt(keys[0].ID, 10)
		case strings.HasPrefix(path, "/panel/sellers/contacts/"), strings.HasPrefix(path, "/api/v1/seller-contacts/"):
			ids["{id}"] = contact.ID
		default:
			ids["{id}"] = jobID
			ids["{file}"] = "invoice.xml"
		}
		for w, id := range ids {
			path = strings.ReplaceAll(path, w, id)
		}
		if strings.Contains(path, "{") {
			t.Fatalf("route %q has a wildcard the isolation test does not know: add it", pattern)
		}
		return method, path
	}
	leaks := func(what, body string) {
		t.Helper()
		for _, m := range markers {
			if strings.Contains(body, m) {
				t.Errorf("%s shows acme's %q", what, m)
			}
		}
	}
	// The pages anyone may open, logged out too: the login and the start
	// and return of single sign-on. They hold no tenant data.
	open := map[string]bool{"/panel/login": true, "/panel/oidc/start": true, "/panel/oidc/callback": true, "/login": true}

	bb := f.english(t)
	bb.login("beta", "owner@beta.test")
	send := func(b *browser, method, path string) (*http.Response, string) {
		if method == "POST" {
			b.get(strings.SplitN(path, "/panel/", 2)[0] + "/panel/") // a fresh token
			return b.post(path, nil)
		}
		req, _ := http.NewRequest(method, b.f.URL+path, nil)
		return b.do(req)
	}

	routes := f.pn.Routes()
	if len(routes) < 20 {
		t.Fatalf("only %d panel routes: %v", len(routes), routes)
	}
	for _, rt := range routes {
		method, path := fill(rt)
		if path == "/panel/logout" {
			continue // ends beta's session; it is checked at acme's address below
		}
		// beta's session at beta's address with acme's ids.
		resp, body := send(bb, method, "/beta"+path)
		leaks("beta at "+rt, body)
		if strings.Contains(strings.TrimSuffix(rt, "{$}"), "{") && resp.StatusCode != http.StatusNotFound {
			t.Errorf("beta at %s (%s): %s, want 404", rt, path, resp.Status)
		}
		// beta's session at acme's address.
		resp, body = send(bb, method, "/acme"+path)
		leaks("beta's session at acme's "+rt, body)
		if !open[path] && resp.StatusCode < 300 {
			t.Errorf("beta's session at acme's %s: %s", rt, resp.Status)
		}
	}
	// What beta's POSTs at beta's address with acme's ids must not have
	// changed.
	if u, err := f.db.User(ctx, acme.ID, f.users["member@acme.test"].ID); err != nil || !u.Enabled {
		t.Errorf("acme's user after beta's requests: %+v %v", u, err)
	}
	if k, _ := f.db.APIKeys(ctx, acme.ID); len(k) == 0 || k[0].RevokedAt != nil {
		t.Errorf("acme's key after beta's requests: %+v", k)
	}
	if _, err := f.db.Job(ctx, acme.ID, jobID); err != nil {
		t.Errorf("acme's job after beta's requests: %v", err)
	}

	// The API, with beta's key.
	apiRoutes := api.Routes(api.Options{Jobs: f.jobs, Callbacks: f.cb, Batch: batches.Limits{MaxFiles: 1}, Shares: f.db, ShareURL: ShareURL(testConfig(nil)),
		Notify: &notify.Notifier{}, ReportMails: f.db, SubmitLinks: f.db, SellerContacts: f.db, Handled: f.db})
	if len(apiRoutes) < 5 {
		t.Fatalf("only %d API routes", len(apiRoutes))
	}
	client := *f.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	apiDo := func(method, path, key string) (int, string) {
		req, _ := http.NewRequest(method, f.URL+path, strings.NewReader("<Invoice/>"))
		req.Header.Set("Content-Type", "application/xml")
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	for _, rt := range apiRoutes {
		method, path := fill(rt)
		status, body := apiDo(method, "/acme"+path, f.keys["beta"])
		leaks("beta's key at acme's "+rt, body)
		if status != http.StatusNotFound {
			t.Errorf("beta's key at acme's %s: %d, want 404", rt, status)
		}
		status, body = apiDo(method, "/beta"+path, f.keys["beta"])
		leaks("beta's key at beta's "+rt, body)
		if strings.Contains(rt, "{id}") && status != http.StatusNotFound {
			t.Errorf("beta's key at beta's %s with acme's job: %d, want 404", rt, status)
		}
		// The shared API takes the tenant from the key; naming acme is 404.
		status, body = apiDo(method, "/shared"+path+"?tenant=acme", f.keys["beta"])
		leaks("beta's key at the shared "+rt, body)
		if status != http.StatusNotFound {
			t.Errorf("beta's key at the shared %s naming acme: %d, want 404", rt, status)
		}
	}
	if _, err := f.db.Job(ctx, acme.ID, jobID); err != nil {
		t.Errorf("acme's job after beta's API requests: %v", err)
	}

	// The admin panel: neither a tenant's session nor a tenant's key.
	adminRoutes := f.admin.Routes()
	if len(adminRoutes) < 10 {
		t.Fatalf("only %d admin routes", len(adminRoutes))
	}
	for _, rt := range adminRoutes {
		method, path := fill(rt)
		resp, body := send(bb, method, "/admin"+path)
		leaks("beta's session at the admin "+rt, body)
		if !open[path] && resp.StatusCode < 300 {
			t.Errorf("beta's session at the admin %s: %s", rt, resp.Status)
		}
		status, body := apiDo(method, "/admin"+path, f.keys["beta"])
		leaks("beta's key at the admin "+rt, body)
		if !open[path] && status < 300 {
			t.Errorf("beta's key at the admin %s: %d\n%.300s", rt, status, body)
		}
	}
	if tn, _ := f.db.TenantBySlug(ctx, "acme"); tn == nil || !tn.Enabled {
		t.Errorf("acme after beta's admin requests: %+v", tn)
	}
}

// TestTenantIsolationSubdomain walks the tenant panel's routes in
// subdomain mode, where the test's cookie jar sends beta's session to
// acme's host too (it keys cookies by the listener's address): the server
// itself must refuse it.
func TestTenantIsolationSubdomain(t *testing.T) {
	f := newPanelServer(t, func(c *config.Config) {
		c.Tenancy = config.Tenancy{Addressing: "subdomain", BaseDomain: "example.com"}
	}, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	keys, _ := f.db.APIKeys(ctx, acme.ID)

	am := f.english(t)
	am.host = "acme.example.com"
	am.get("/panel/login")
	if resp, body := am.post("/panel/login", url.Values{"email": {"member@acme.test"}, "password": {testPassword}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("acme login: %s %.300s", resp.Status, body)
	}
	am.get("/panel/")
	jobID := uploadInvoiceAt(t, am, "")

	bb := f.english(t)
	bb.host = "beta.example.com"
	bb.get("/panel/login")
	if resp, body := bb.post("/panel/login", url.Values{"email": {"owner@beta.test"}, "password": {testPassword}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("beta login: %s %.300s", resp.Status, body)
	}
	if resp, body := bb.get("/panel/jobs"); resp.StatusCode != http.StatusOK || strings.Contains(body, jobID) {
		t.Fatalf("beta's own jobs page: %s", resp.Status)
	}
	// A share link of acme's job, which beta must not revoke.
	_, shareHash := store.NewShareToken()
	share, err := f.db.CreateShare(ctx, acme.ID, jobID, "isolationshare", shareHash, "", f.db.Now().Add(time.Hour), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if ss, _ := f.db.Shares(ctx, acme.ID, jobID); len(ss) != 1 || ss[0].ID != share.ID {
			t.Errorf("acme's share link after beta's requests: %v", ss)
		}
	})
	if _, err := f.db.AddComment(ctx, acme.ID, jobID, "isolationcomment", "member@acme.test", "acme's note"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.db.Comment(ctx, acme.ID, jobID, "isolationcomment"); err != nil {
			t.Errorf("acme's comment after beta's requests: %v", err)
		}
	})
	ids := map[string]string{"{action}": "disable", "{file}": "invoice.xml", "{share}": share.ID, "{comment}": "isolationcomment"}
	open := map[string]bool{"/panel/login": true, "/panel/oidc/start": true, "/panel/oidc/callback": true}
	for _, rt := range f.pn.Routes() {
		method, path, _ := strings.Cut(rt, " ")
		path = strings.TrimSuffix(path, "{$}")
		switch {
		case strings.HasPrefix(path, "/panel/users/"):
			ids["{id}"] = strconv.FormatInt(f.users["member@acme.test"].ID, 10)
		case strings.HasPrefix(path, "/panel/keys/"):
			ids["{id}"] = strconv.FormatInt(keys[0].ID, 10)
		case strings.HasPrefix(path, "/panel/retention/"):
			ids["{id}"] = "1"
		default:
			ids["{id}"] = jobID
		}
		for w, id := range ids {
			path = strings.ReplaceAll(path, w, id)
		}
		if strings.Contains(path, "{") {
			t.Fatalf("route %q has a wildcard the isolation test does not know: add it", rt)
		}
		if path == "/panel/logout" {
			continue
		}
		for _, host := range []string{"beta.example.com", "acme.example.com"} {
			bb.host = host
			var resp *http.Response
			var body string
			if method == "POST" {
				bb.host = "beta.example.com"
				bb.get("/panel/") // a token of beta's session
				bb.host = host
				resp, body = bb.post(path, nil)
			} else {
				resp, body = bb.get(path)
			}
			if strings.Contains(body, jobID) || strings.Contains(body, "member@acme.test") {
				t.Errorf("beta's session at %s %s shows acme's data", host, rt)
			}
			hasID := strings.Contains(strings.TrimSuffix(rt, "{$}"), "{")
			switch {
			case host == "beta.example.com" && hasID && resp.StatusCode != http.StatusNotFound:
				t.Errorf("beta at %s with acme's ids: %s, want 404", rt, resp.Status)
			case host == "acme.example.com" && !open[path] && resp.StatusCode < 300:
				t.Errorf("beta's session at acme's %s: %s", rt, resp.Status)
			}
		}
	}
	if u, err := f.db.User(ctx, acme.ID, f.users["member@acme.test"].ID); err != nil || !u.Enabled {
		t.Errorf("acme's user after beta's requests: %+v %v", u, err)
	}
	if _, err := f.db.Job(ctx, acme.ID, jobID); err != nil {
		t.Errorf("acme's job after beta's requests: %v", err)
	}
}

// uploadInvoiceAt is uploadInvoice below base ("" in subdomain mode).
func uploadInvoiceAt(t *testing.T, b *browser, base string) string {
	t.Helper()
	b.get(base + "/panel/upload")
	ct, body := multipartBody(t, map[string]string{"csrf": b.csrf, "lang": "en"}, read(t, validCase))
	req, _ := http.NewRequest("POST", b.f.URL+base+"/panel/upload", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", ct)
	resp, rb := b.do(req)
	loc := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, base+"/panel/jobs/") {
		t.Fatalf("upload: %s %s %.400s", resp.Status, loc, rb)
	}
	return strings.TrimPrefix(loc, base+"/panel/jobs/")
}
