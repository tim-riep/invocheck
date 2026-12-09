package app

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/store"
)

// The second check of the same invoice is a repeat of the first: the API
// names it (repeat_of, links first_check and same_invoice), lists the
// repeats, the others and the checks of one invoice, and refuses a bad
// filter; another tenant's check of the invoice is not the first.
func TestAPIRepeats(t *testing.T) {
	f := newServer(t, testConfig(nil), nil)
	f.wait(t, "beta", f.submit(t, "beta", read(t, validCase), ""))
	first := f.submit(t, "acme", read(t, validCase), "")
	f.wait(t, "acme", first)
	// Checks are ordered by their second, then by their random id: a
	// second apart, the first is first.
	f.clock.Advance(time.Second)
	other := f.submit(t, "acme", read(t, invalidCase), "")
	f.wait(t, "acme", other)
	f.clock.Advance(time.Second)
	second := f.submit(t, "acme", read(t, validCase), "")
	f.wait(t, "acme", second)

	type job struct {
		ID       string
		RepeatOf string `json:"repeat_of"`
		Links    map[string]string
	}
	get := func(slug, id string) job {
		t.Helper()
		resp, b := f.do(t, "GET", slug, "/api/v1/jobs/"+id)
		if resp.StatusCode != 200 {
			t.Fatalf("%s %s", resp.Status, b)
		}
		var j job
		json.Unmarshal(b, &j)
		return j
	}
	j := get("acme", second)
	if j.RepeatOf != first || !strings.HasSuffix(j.Links["first_check"], "/acme/api/v1/jobs/"+first) ||
		!strings.HasSuffix(j.Links["same_invoice"], "/acme/api/v1/jobs?same_as="+second) {
		t.Errorf("second check %+v", j)
	}
	if j := get("acme", first); j.RepeatOf != "" || j.Links["first_check"] != "" || j.Links["same_invoice"] == "" {
		t.Errorf("first check %+v", j)
	}
	list := func(query string) []string {
		t.Helper()
		resp, b := f.do(t, "GET", "acme", "/api/v1/jobs"+query)
		if resp.StatusCode != 200 {
			t.Fatalf("%s: %s %s", query, resp.Status, b)
		}
		var p struct{ Jobs []job }
		json.Unmarshal(b, &p)
		var ids []string
		for _, j := range p.Jobs {
			ids = append(ids, j.ID)
		}
		return ids
	}
	eq := func(got []string, want ...string) bool { return strings.Join(got, ",") == strings.Join(want, ",") }
	if got := list("?repeat=true"); !eq(got, second) {
		t.Errorf("repeat=true: %v", got)
	}
	if got := list("?repeat=false"); !eq(got, other, first) && !eq(got, first, other) {
		t.Errorf("repeat=false: %v", got)
	}
	if got := list("?same_as=" + first); !eq(got, second, first) {
		t.Errorf("same_as: %v", got)
	}
	if got := list("?same_as=nosuchjob"); len(got) != 0 {
		t.Errorf("same_as of no job: %v", got)
	}
	for _, q := range []string{"?repeat=yes", "?same_as=" + strings.Repeat("x", 201)} {
		if resp, b := f.do(t, "GET", "acme", "/api/v1/jobs"+q); resp.StatusCode != 400 {
			t.Errorf("%s: %s %s", q, resp.Status, b)
		}
	}
}

// The panel marks a repeat in the list and on its page, with a link to
// the first check and to the checks of the invoice; the list filters
// repeats and the checks of one invoice; the CSV names the first check.
func TestPanelRepeats(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	t0 := time.Now().Add(-time.Hour)
	ids := map[string]string{}
	add := func(name, number, key string, age time.Duration) {
		t.Helper()
		id := httpx.NewID()
		ids[name] = id
		j := &store.Job{ID: id, TenantID: acme.ID, Mode: store.ModeSync, State: store.StateDone, CreatedAt: t0.Add(-age),
			ExpiresAt: time.Now().Add(time.Hour), Summary: store.Summary{Verdict: "valid", Key: key,
				Invoice: store.Invoice{Number: number, Seller: "Seller AG"}}}
		if err := f.db.CreateJob(ctx, j); err != nil {
			t.Fatal(err)
		}
	}
	add("first", "R-100", "key1", 3*time.Hour)
	add("again", "R-100", "key1", 2*time.Hour)
	add("other", "R-200", "key2", time.Hour)
	br := f.browser(t)
	br.login("acme", "member@acme.test")
	r := strings.NewReplacer("job-first", ids["first"], "job-again", ids["again"], "job-other", ids["other"])
	get := func(path string) (*http.Response, string) { return br.get(r.Replace(path)) }
	has := func(body, s string) bool { return strings.Contains(body, r.Replace(s)) }

	resp, body := get("/acme/panel/jobs")
	wantStatus(t, "jobs", resp, body, http.StatusOK)
	if strings.Count(body, r.Replace(`class="repeat" href="/acme/panel/jobs/job-first"`)) != 1 {
		t.Errorf("list does not mark the one repeat: %.4000s", body)
	}
	_, body = get("/acme/panel/jobs?repeat=yes")
	if !has(body, "/jobs/job-again") || has(body, "/jobs/job-other\"") || !has(body, `value="yes" selected`) {
		t.Errorf("repeat=yes: %.4000s", body)
	}
	_, body = get("/acme/panel/jobs?same_as=job-again")
	if !has(body, "R-100") || has(body, "R-200") || !has(body, `name="same_as" value="job-again"`) {
		t.Errorf("same_as: %.4000s", body)
	}
	resp, body = get("/acme/panel/jobs/job-again")
	wantStatus(t, "repeat page", resp, body, http.StatusOK)
	for _, s := range []string{`href="/acme/panel/jobs/job-first"`, `href="/acme/panel/jobs?same_as=job-again"`, `same_as=job-again">2 `} {
		if !has(body, s) {
			t.Errorf("repeat page lacks %q: %.4000s", s, body)
		}
	}
	_, body = get("/acme/panel/jobs/job-other")
	if has(body, "same_as=") {
		t.Errorf("page of a single check shows repeats: %.4000s", body)
	}
	resp, body = get("/acme/panel/jobs.csv?repeat=yes")
	wantStatus(t, "csv", resp, body, http.StatusOK)
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	// repeat_of is the 17th column (the handled ones follow it).
	if err != nil || len(rows) != 2 || len(rows[0]) < 17 || rows[0][16] != "repeat_of" || rows[1][1] != ids["again"] || rows[1][16] != ids["first"] {
		t.Errorf("csv %v: %q", err, body)
	}
}
