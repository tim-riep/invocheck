package app

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

// submit uploads an invoice through a submission link without a cookie
// or key and returns the answer.
func (f *panelFixture) submit(t *testing.T, link string, invoice []byte) (*http.Response, string) {
	t.Helper()
	ct, body := multipartBody(t, nil, invoice)
	req, _ := http.NewRequest("POST", link, bytes.NewReader(body))
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Accept-Language", "en")
	resp, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	b.ReadFrom(resp.Body)
	resp.Body.Close()
	return resp, b.String()
}

var reportLink = regexp.MustCompile(`<a href="([^"]+)" rel="noreferrer">`)

// An owner makes a submission link; whoever has it uploads invoices to
// the tenant's checks without an account and sees the verdict and the
// report by a share link. The link works only below its tenant, counts
// its uploads, and stops when deleted or expired; members cannot manage
// links.
func TestSubmitLinks(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	b := f.english(t)
	b.login("acme", "owner@acme.test")
	resp, body := b.get("/acme/panel/links")
	wantStatus(t, "links page", resp, body, 200)
	if !strings.Contains(body, "New submission link") || !strings.Contains(body, `href="/acme/panel/links" aria-current="page"`) {
		t.Fatalf("links page: %.3000s", body)
	}
	resp, body = b.post("/acme/panel/links", url.Values{"name": {"Bolt GmbH"}, "days": {"1000"}})
	wantStatus(t, "days 1000", resp, body, http.StatusBadRequest)
	resp, body = b.post("/acme/panel/links", url.Values{"name": {""}})
	wantStatus(t, "no name", resp, body, http.StatusBadRequest)
	resp, body = b.post("/acme/panel/links", url.Values{"name": {"Bolt GmbH"}, "days": {"30"}})
	wantStatus(t, "create", resp, body, 200)
	m := secretBox.FindStringSubmatch(body)
	if m == nil || !strings.HasPrefix(m[1], f.URL+"/acme/submit/icu_") {
		t.Fatalf("created: %.4000s", body)
	}
	link := m[1]

	// The public page: the form, without the panel's navigation.
	resp, body = f.open(t, link)
	if resp.StatusCode != 200 || !strings.Contains(body, "Bolt GmbH") || !strings.Contains(body, `enctype="multipart/form-data"`) ||
		strings.Contains(body, "/panel/jobs") || resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("submit page: %s %.3000s", resp.Status, body)
	}
	// Below another tenant, or with a wrong token: not found.
	for _, bad := range []string{strings.Replace(link, "/acme/", "/beta/", 1), link + "x", f.URL + "/acme/submit/ics_x", link + "/x"} {
		if resp, _ := f.open(t, bad); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %s", bad, resp.Status)
		}
	}

	// An invalid invoice: its verdict and its report.
	resp, body = f.submit(t, link, read(t, invalidCase))
	wantStatus(t, "submit", resp, body, 200)
	if !strings.Contains(body, `<span class="verdict invalid">invalid</span>`) {
		t.Fatalf("result: %.3000s", body)
	}
	rm := reportLink.FindStringSubmatch(body)
	if rm == nil || !strings.HasPrefix(rm[1], f.URL+"/acme/share/ics_") {
		t.Fatalf("no report link: %.3000s", body)
	}
	if resp, body := f.open(t, rm[1]); resp.StatusCode != 200 || !strings.Contains(body, "BR-02") {
		t.Errorf("report: %s %.500s", resp.Status, body)
	}
	js, err := f.db.Jobs(ctx, acme.ID, store.JobFilter{Limit: 10})
	if err != nil || len(js) != 1 || js[0].Origin != store.OriginLink || js[0].InputName != "invoice.xml" || js[0].Summary.Verdict != "invalid" {
		t.Fatalf("jobs: %+v %v", js, err)
	}
	ss, _ := f.db.Shares(ctx, acme.ID, js[0].ID)
	if len(ss) != 1 || ss[0].CreatedBy != "submission link: Bolt GmbH" {
		t.Errorf("shares: %+v", ss)
	}
	resp, body = b.get("/acme/panel/jobs/" + js[0].ID)
	if !strings.Contains(body, "by a submission link") || !strings.Contains(body, "submission link: Bolt GmbH") {
		t.Errorf("job page: %.4000s", body)
	}
	// A valid one.
	resp, body = f.submit(t, link, read(t, validCase))
	if resp.StatusCode != 200 || !strings.Contains(body, `<span class="verdict valid">valid</span>`) {
		t.Fatalf("valid: %s %.3000s", resp.Status, body)
	}
	// The checks by origin, in the panel and by the API; the direct check
	// a second later, so it is the repeat.
	f.clock.Advance(time.Second)
	sync := f.syncJob(t, "acme")
	resp, body = b.get("/acme/panel/jobs?origin=link")
	// The sync check's row is not listed; a link to it as the first check
	// of a repeat may be (it can share a second with the link's checks).
	if strings.Count(body, `href="/acme/panel/jobs/`) < 2 || strings.Contains(body, `href="/acme/panel/jobs/`+sync+`">`) ||
		!strings.Contains(body, `<option value="link" selected>by a submission link</option>`) {
		t.Errorf("origin=link: %.5000s", body)
	}
	for q, want := range map[string]int{"link": 2, "direct": 1, "mail": 0, "": 3} {
		var l struct {
			Jobs []struct{ ID, Origin string }
		}
		if resp := f.apiDo(t, "GET", "acme", "/jobs?origin="+q, &l); resp.StatusCode != 200 || len(l.Jobs) != want {
			t.Errorf("API origin=%s: %s %+v", q, resp.Status, l)
		}
		for _, j := range l.Jobs {
			if (j.ID == sync) != (j.Origin == "") || (j.ID != sync && j.Origin != "link") {
				t.Errorf("API origin=%s: %+v", q, j)
			}
		}
	}
	if resp := f.apiDo(t, "GET", "acme", "/jobs?origin=x", nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("origin=x: %s", resp.Status)
	}
	// No file.
	if resp, body := f.submit(t, link, nil); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("empty: %s %.1000s", resp.Status, body)
	}

	// The list counts the uploads; a member sees no links.
	ls, _ := f.db.SubmitLinks(ctx, acme.ID)
	if len(ls) != 1 || ls[0].Uploads != 2 || ls[0].CreatedBy != "owner@acme.test" {
		t.Fatalf("links: %+v", ls)
	}
	resp, body = b.get("/acme/panel/links")
	if !strings.Contains(body, "<td>2 · ") || strings.Contains(body, link) {
		t.Errorf("list: %.4000s", body)
	}
	mb := f.english(t)
	mb.login("acme", "member@acme.test")
	if resp, _ := mb.get("/acme/panel/links"); resp.StatusCode != http.StatusForbidden {
		t.Errorf("member: %s", resp.Status)
	}
	// Another tenant's owner cannot delete it.
	ob := f.english(t)
	ob.login("beta", "owner@beta.test")
	ob.get("/beta/panel/links")
	if resp, _ := ob.post("/beta/panel/links/"+ls[0].ID+"/delete", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("beta delete: %s", resp.Status)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSubmitLinkCreate, Limit: 10})
	if len(es) != 1 || es[0].Actor != "owner@acme.test" || es[0].Target != "Bolt GmbH" {
		t.Errorf("audit: %+v", es)
	}

	// Expired: not found, listed as expired.
	f.db.Now = func() time.Time { return time.Now().Add(31 * 24 * time.Hour) }
	if resp, body := f.open(t, link); resp.StatusCode != http.StatusNotFound || !strings.Contains(body, "abgelaufen") { // the tenant's language
		t.Errorf("expired: %s %.1000s", resp.Status, body)
	}
	f.db.Now = time.Now
	resp, body = b.post("/acme/panel/links/"+ls[0].ID+"/delete", nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("delete: %s %s", resp.Status, body)
	}
	if resp, _ := f.open(t, link); resp.StatusCode != http.StatusNotFound {
		t.Errorf("deleted: %s", resp.Status)
	}
	// The audit log names the deleted link as its creation did (BY2).
	es, _ = f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSubmitLinkDelete, Limit: 10})
	if len(es) != 1 || es[0].Target != "Bolt GmbH" || es[0].Detail != "link="+ls[0].ID {
		t.Errorf("audit of the delete: %+v", es)
	}
}
