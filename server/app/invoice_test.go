package app

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// A checked job carries the facts of its invoice in the API and the
// panel, and the list of each finds it by them (q), only for its tenant.
func TestInvoiceFactsAndSearch(t *testing.T) {
	f := newServer(t, testConfig(nil), nil)
	resp, b := post(t, f.URL+"/acme/api/v1/check", "application/xml", read(t, validCase), "Authorization", f.bearer("acme"))
	if resp.StatusCode != 200 {
		t.Fatalf("%s %s", resp.Status, b)
	}
	id := resp.Header.Get("X-Invocheck-Id")
	betaID := f.wait(t, "beta", f.submit(t, "beta", read(t, invalidCase), "")).ID

	type facts struct {
		Number    string `json:"number"`
		IssueDate string `json:"issue_date"`
		TypeCode  string `json:"type_code"`
		Currency  string `json:"currency"`
		Seller    string `json:"seller"`
		Buyer     string `json:"buyer"`
		AmountDue string `json:"amount_due"`
	}
	type job struct {
		ID      string `json:"id"`
		Invoice *facts `json:"invoice"`
	}
	resp, b = f.do(t, "GET", "acme", "/api/v1/jobs/"+id)
	var j job
	if err := json.Unmarshal(b, &j); err != nil || resp.StatusCode != 200 {
		t.Fatalf("%s %s %v", resp.Status, b, err)
	}
	want := facts{Number: "RE-2026-0001", IssueDate: "2026-10-17", TypeCode: "380", Currency: "EUR", Seller: "Seller GmbH",
		Buyer: "Buyer SAS", AmountDue: "113.05"}
	if j.Invoice == nil || *j.Invoice != want {
		t.Errorf("invoice %+v, want %+v", j.Invoice, want)
	}

	list := func(slug, q string) []job {
		t.Helper()
		resp, b := f.do(t, "GET", slug, "/api/v1/jobs?q="+url.QueryEscape(q))
		if resp.StatusCode != 200 {
			t.Fatalf("list %s %q: %s %s", slug, q, resp.Status, b)
		}
		var p struct{ Jobs []job }
		json.Unmarshal(b, &p)
		return p.Jobs
	}
	for _, q := range []string{"re-2026-0001", "SELLER gmbh", "buyer sas"} {
		if js := list("acme", q); len(js) != 1 || js[0].ID != id || js[0].Invoice == nil {
			t.Errorf("acme q %q: %+v", q, js)
		}
	}
	// beta's invalid invoice has the same parties but no number: its
	// search finds its own job only.
	if js := list("beta", "RE-2026-0001"); len(js) != 0 {
		t.Errorf("beta found acme's number: %+v", js)
	}
	if js := list("beta", "seller gmbh"); len(js) != 1 || js[0].ID != betaID {
		t.Errorf("beta's seller: %+v", js)
	}
	if js := list("acme", "Factor AG"); len(js) != 0 { // not a searched term
		t.Errorf("factor: %+v", js)
	}
	if js := list("beta", ""); len(js) != 1 || js[0].ID != betaID {
		t.Errorf("beta: %+v", js)
	}
	if resp, b := f.do(t, "GET", "acme", "/api/v1/jobs?q="+strings.Repeat("x", 201)); resp.StatusCode != 400 || !strings.Contains(string(b), "q:") {
		t.Errorf("long q: %s %s", resp.Status, b)
	}
}

// The panel's list shows number, seller and amount, searches and keeps
// the search in its form; the job page shows the facts.
func TestPanelInvoiceSearch(t *testing.T) {
	f := newPanelServer(t, nil, true)
	br := f.browser(t)
	br.login("acme", "member@acme.test")
	id := uploadInvoice(t, br, "acme")
	resp, body := br.get("/acme/panel/jobs?q=" + url.QueryEscape("Seller gmbh"))
	wantStatus(t, "search", resp, body, http.StatusOK)
	for _, s := range []string{"RE-2026-0001", "Seller GmbH", "113.05 EUR", `value="Seller gmbh"`, id} {
		if !strings.Contains(body, s) {
			t.Errorf("search page lacks %q: %.1500s", s, body)
		}
	}
	resp, body = br.get("/acme/panel/jobs?q=nothing")
	wantStatus(t, "search nothing", resp, body, http.StatusOK)
	if strings.Contains(body, id) {
		t.Errorf("search for nothing found the job")
	}
	resp, body = br.get("/acme/panel/jobs/" + id)
	wantStatus(t, "job", resp, body, http.StatusOK)
	for _, s := range []string{"RE-2026-0001", "2026-10-17", "Buyer SAS", "113.05 EUR"} {
		if !strings.Contains(body, s) {
			t.Errorf("job page lacks %q", s)
		}
	}

	// The CSV of the list keeps the filters and has the facts.
	resp, body = br.get("/acme/panel/jobs?q=" + url.QueryEscape("Seller gmbh"))
	if !strings.Contains(body, "/acme/panel/jobs.csv?q=Seller&#43;gmbh") {
		t.Errorf("no CSV link with the search: %.3000s", body)
	}
	resp, body = br.get("/acme/panel/jobs.csv?q=" + url.QueryEscape("re-2026-0001"))
	wantStatus(t, "csv", resp, body, http.StatusOK)
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") ||
		!strings.Contains(resp.Header.Get("Content-Disposition"), "attachment") {
		t.Errorf("csv headers %q %q", ct, resp.Header.Get("Content-Disposition"))
	}
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("csv %v: %q", err, body)
	}
	got := map[string]string{}
	for i, h := range rows[0] {
		got[h] = rows[1][i]
	}
	for k, v := range map[string]string{"job_id": id, "verdict": "valid", "invoice_number": "RE-2026-0001", "issue_date": "2026-10-17",
		"seller": "Seller GmbH", "buyer": "Buyer SAS", "amount_due": "113.05", "currency": "EUR", "mode": "sync"} {
		if got[k] != v {
			t.Errorf("csv %s = %q, want %q", k, got[k], v)
		}
	}
	resp, body = br.get("/acme/panel/jobs.csv?q=nothing")
	if rows, _ := csv.NewReader(strings.NewReader(body)).ReadAll(); resp.StatusCode != 200 || len(rows) != 1 {
		t.Errorf("csv of nothing: %s %q", resp.Status, body)
	}
	// Logged out, there is no CSV.
	anon := f.browser(t)
	if resp, _ := anon.get("/acme/panel/jobs.csv"); resp.StatusCode == 200 {
		t.Errorf("csv logged out: %s", resp.Status)
	}
}
