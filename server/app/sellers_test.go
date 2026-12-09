package app

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
)

// GET /sellers groups a tenant's checked invoices by seller, counts them
// by verdict, takes q, order and limit, refuses bad ones, and shows no
// other tenant's sellers; GET /jobs?seller= lists a seller's jobs.
func TestAPISellers(t *testing.T) {
	f := newServer(t, testConfig(nil), nil)
	f.wait(t, "acme", f.submit(t, "acme", read(t, validCase), ""))
	f.wait(t, "acme", f.submit(t, "acme", read(t, invalidCase), ""))
	f.wait(t, "beta", f.submit(t, "beta", read(t, invalidCase), ""))

	type seller struct {
		Name                                      string
		Checks, Valid, Invalid, Reject, Unchecked int
		ProblemPercent                            int       `json:"problem_percent"`
		LastCheck                                 time.Time `json:"last_check"`
		TopRules                                  []struct {
			Rule   string
			Checks int
		} `json:"top_rules"`
	}
	list := func(slug, query string) ([]seller, int) {
		t.Helper()
		resp, b := f.do(t, "GET", slug, "/api/v1/sellers"+query)
		if resp.StatusCode != 200 {
			t.Fatalf("sellers %s %s: %s %s", slug, query, resp.Status, b)
		}
		var p struct {
			Sellers []seller
			Total   int
		}
		if err := json.Unmarshal(b, &p); err != nil {
			t.Fatal(err)
		}
		return p.Sellers, p.Total
	}
	ss, total := list("acme", "")
	if len(ss) != 1 || total != 1 {
		t.Fatalf("acme sellers %+v (%d)", ss, total)
	}
	if s := ss[0]; s.Name != "Seller GmbH" || s.Checks != 2 || s.Valid != 1 || s.Invalid != 1 || s.ProblemPercent != 50 ||
		s.LastCheck.IsZero() || len(s.TopRules) != 1 || s.TopRules[0].Rule != "BR-02" || s.TopRules[0].Checks != 1 {
		t.Errorf("acme seller %+v", s)
	}
	if ss, _ := list("beta", "?order=name&limit=5&q=seller"); len(ss) != 1 || ss[0].Checks != 1 || ss[0].Invalid != 1 {
		t.Errorf("beta sellers %+v", ss)
	}
	if ss, total := list("acme", "?q=nobody"); len(ss) != 0 || total != 0 {
		t.Errorf("q=nobody: %+v", ss)
	}
	for _, q := range []string{"?order=size", "?limit=0", "?limit=1001", "?q=" + strings.Repeat("x", 201)} {
		if resp, b := f.do(t, "GET", "acme", "/api/v1/sellers"+q); resp.StatusCode != 400 {
			t.Errorf("%s: %s %s", q, resp.Status, b)
		}
	}

	jobsOf := func(seller string) int {
		t.Helper()
		resp, b := f.do(t, "GET", "acme", "/api/v1/jobs?seller="+url.QueryEscape(seller))
		if resp.StatusCode != 200 {
			t.Fatalf("%s %s", resp.Status, b)
		}
		var p struct{ Jobs []json.RawMessage }
		json.Unmarshal(b, &p)
		return len(p.Jobs)
	}
	if n := jobsOf("Seller GmbH"); n != 2 {
		t.Errorf("jobs of Seller GmbH: %d", n)
	}
	if n := jobsOf("Seller"); n != 0 {
		t.Errorf("jobs of Seller (not exact): %d", n)
	}
	if resp, _ := f.do(t, "GET", "acme", "/api/v1/jobs?seller="+strings.Repeat("x", 201)); resp.StatusCode != 400 {
		t.Errorf("long seller: %s", resp.Status)
	}
}

// The panel's sellers page lists the sellers with the most problems
// first, searches, links to each seller's checks (exactly, with the
// filter kept in the checks page's form and CSV) and has a CSV file;
// another tenant's sellers are not shown.
func TestPanelSellers(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	beta, _ := f.db.TenantBySlug(ctx, "beta")
	add := func(tenant int64, seller, verdict string, rules ...string) {
		t.Helper()
		j := &store.Job{ID: httpx.NewID(), TenantID: tenant, Mode: store.ModeSync, State: store.StateDone,
			ExpiresAt: time.Now().Add(time.Hour), Summary: store.Summary{Verdict: verdict,
				Invoice: store.Invoice{Number: "N-" + verdict, Seller: seller}, Rules: rules}}
		if err := f.db.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	add(acme.ID, "Good & Sons", "valid")
	add(acme.ID, "Good & Sons", "valid")
	add(acme.ID, "Bad <Ltd>", "invalid", "BR-DE-15", "BR-CO-10")
	add(acme.ID, "Bad <Ltd>", "reject", "BR-DE-15")
	add(beta.ID, "Beta Only AG", "invalid")

	br := f.browser(t)
	br.login("acme", "member@acme.test")
	resp, body := br.get("/acme/panel/sellers")
	wantStatus(t, "sellers", resp, body, http.StatusOK)
	bad, good := strings.Index(body, "Bad &lt;Ltd&gt;"), strings.Index(body, "Good &amp; Sons")
	if bad < 0 || good < 0 || bad > good {
		t.Errorf("sellers not with the most problems first (%d, %d): %.3000s", bad, good, body)
	}
	for _, s := range []string{"/acme/panel/jobs?seller=Bad%20%3cLtd%3e", "seller=Bad%20%3cLtd%3e&amp;verdict=reject", "100 %",
		`aria-current="page"`, "/acme/panel/sellers.csv?order=problems", "<code>BR-DE-15</code> (2), <code>BR-CO-10</code> (1)"} {
		if !strings.Contains(body, s) {
			t.Errorf("sellers page lacks %q: %.3000s", s, body)
		}
	}
	if strings.Contains(body, "Beta Only") {
		t.Error("acme sees beta's seller")
	}
	// The overview shows the sellers with problems, not the good one.
	resp, body = br.get("/acme/panel/")
	wantStatus(t, "overview", resp, body, http.StatusOK)
	if !strings.Contains(body, "Bad &lt;Ltd&gt;</a></dt><dd>2 ") || strings.Contains(body, "seller=Good") {
		t.Errorf("overview sellers: %.4000s", body)
	}
	_, body = br.get("/acme/panel/sellers?order=name&q=good")
	if !strings.Contains(body, "Good &amp; Sons") || strings.Contains(body, "Bad &lt;Ltd&gt;") {
		t.Errorf("search good: %.3000s", body)
	}

	resp, body = br.get("/acme/panel/jobs?seller=" + url.QueryEscape("Bad <Ltd>"))
	wantStatus(t, "jobs of seller", resp, body, http.StatusOK)
	if !strings.Contains(body, "N-invalid") || !strings.Contains(body, "N-reject") || strings.Contains(body, "N-valid") ||
		!strings.Contains(body, `name="seller" value="Bad &lt;Ltd&gt;"`) || !strings.Contains(body, "jobs.csv?seller=Bad") {
		t.Errorf("jobs of Bad <Ltd>: %.4000s", body)
	}

	resp, body = br.get("/acme/panel/sellers.csv?order=checks")
	wantStatus(t, "sellers csv", resp, body, http.StatusOK)
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Errorf("csv type %q", ct)
	}
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil || len(rows) != 3 || rows[1][0] != "Bad <Ltd>" || rows[1][1] != "2" || rows[1][3] != "1" || rows[1][4] != "1" ||
		rows[1][6] != "100" || rows[1][8] != "BR-DE-15:2 BR-CO-10:1" || rows[2][0] != "Good & Sons" || rows[2][8] != "" {
		t.Errorf("csv %v: %q", err, body)
	}

	anon := f.browser(t)
	if resp, _ := anon.get("/acme/panel/sellers"); resp.StatusCode == 200 {
		t.Errorf("sellers logged out: %s", resp.Status)
	}
}
