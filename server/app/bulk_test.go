package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/emersion/go-smtp"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

const bulkInvalid = "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml"

// A member ticks checks in the list and marks them as handled with a
// note, assigns them to the owner (one mail for all), opens one again and
// unassigns them; the list comes back with its filters and the count;
// another tenant's checks and unknown ids are left alone; a missing
// selection, a long note and an unknown user are refused before anything
// changes; each change is audited.
func TestPanelBulk(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	a := f.checkHTML(t, "acme", bulkInvalid, false)
	b2 := f.checkHTML(t, "acme", bulkInvalid, false)
	c := f.checkHTML(t, "acme", bulkInvalid, false)
	beta := f.checkHTML(t, "beta", bulkInvalid, false)
	mb := &mailbox{}
	srv := smtp.NewServer(mb)
	srv.Domain = "localhost"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	f.pn.SetNotify(notify.New(notify.Options{DB: f.db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port,
		Security: "plain", From: "invocheck@platform.test"}, PanelURL: "https://panel.test/{tenant}/panel"}))

	br := f.english(t)
	br.login("acme", "member@acme.test")
	_, body := br.get("/acme/panel/jobs?handled=no&verdict=invalid")
	for _, want := range []string{`<form id="bulk"`, `action="/acme/panel/jobs/bulk"`, `name="back" value="handled=no&amp;verdict=invalid"`,
		`<input type="checkbox" name="id" value="` + a + `" form="bulk"`, `<option value="handle">Mark as handled</option>`,
		`href="/acme/panel/jobs?handled=no&amp;select=all&amp;verdict=invalid">Tick all on this page`} {
		if !strings.Contains(body, want) {
			t.Fatalf("no %q in the list:\n%.6000s", want, body)
		}
	}
	if strings.Contains(body, " checked>") {
		t.Errorf("ticked without select=all")
	}
	_, body = br.get("/acme/panel/jobs?handled=no&verdict=invalid&select=all")
	if strings.Count(body, `form="bulk" aria-label="Select this check" checked>`) != 3 || !strings.Contains(body, ">Untick all<") {
		t.Errorf("select=all:\n%.6000s", body)
	}

	bulk := func(form url.Values) string {
		t.Helper()
		form.Set("back", "handled=no&verdict=invalid&evil=x")
		resp, body := br.post("/acme/panel/jobs/bulk", form)
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("bulk %v: %s %s", form, resp.Status, body)
		}
		return resp.Header.Get("Location")
	}
	loc := bulk(url.Values{"action": {"handle"}, "id": {a, b2, beta, "nope", a}, "note": {"sent back"}})
	if loc != "/acme/panel/jobs?done=2&handled=no&of=4&verdict=invalid" {
		t.Fatalf("back to %q", loc)
	}
	_, body = br.get(loc)
	if !strings.Contains(body, "2 of 4 selected checks changed.") || strings.Contains(body, "/jobs/"+a+`">`) || !strings.Contains(body, "/jobs/"+c+`">`) {
		t.Errorf("list after handling:\n%.6000s", body)
	}
	for _, id := range []string{a, b2} {
		if j, _ := f.db.Job(ctx, acme.ID, id); j.Handled == nil || j.Handled.Note != "sent back" || j.Handled.By != "member@acme.test" {
			t.Errorf("%s: %+v", id, j.Handled)
		}
	}
	betaT, _ := f.db.TenantBySlug(ctx, "beta")
	if j, _ := f.db.Job(ctx, betaT.ID, beta); j.Handled != nil {
		t.Errorf("beta's check handled by acme: %+v", j.Handled)
	}

	// Assigned to the owner: one mail for the three checks; again: none.
	if loc := bulk(url.Values{"action": {"assign"}, "id": {a, b2, c}, "email": {"owner@acme.test"}}); !strings.Contains(loc, "done=3&") {
		t.Fatalf("assign: %q", loc)
	}
	ms := mb.all()
	if len(ms) != 1 || strings.Join(ms[0].to, ",") != "owner@acme.test" {
		t.Fatalf("mails %v", ms)
	}
	h, text, _ := readMail(t, ms[0].data)
	if subject, _ := h.Subject(); subject != "3 Prüfungen Ihnen zugewiesen" || !strings.Contains(text, "member@acme.test hat Ihnen diese 3 Prüfungen von acme") ||
		!strings.Contains(text, "Prüfung "+c) || !strings.Contains(text, "https://panel.test/acme/panel/jobs?assignee=me&handled=no") {
		t.Errorf("mail %q:\n%s", subject, text)
	}
	if loc := bulk(url.Values{"action": {"assign"}, "id": {a, b2, c}, "email": {"owner@acme.test"}}); !strings.Contains(loc, "done=0&") {
		t.Errorf("assign again: %q", loc)
	}
	if n := len(mb.all()); n != 1 {
		t.Errorf("%d mails after assigning the same user again", n)
	}
	// Without an address: to the member itself, no mail.
	if loc := bulk(url.Values{"action": {"assign"}, "id": {c}}); !strings.Contains(loc, "done=1&") {
		t.Errorf("assign to me: %q", loc)
	}
	if j, _ := f.db.Job(ctx, acme.ID, c); j.Assignee == nil || j.Assignee.Email != "member@acme.test" || len(mb.all()) != 1 {
		t.Errorf("assigned to me: %+v, %d mails", j.Assignee, len(mb.all()))
	}
	if loc := bulk(url.Values{"action": {"reopen"}, "id": {a, c}}); !strings.Contains(loc, "done=1&") {
		t.Errorf("reopen: %q", loc)
	}
	if j, _ := f.db.Job(ctx, acme.ID, a); j.Handled != nil {
		t.Errorf("still handled: %+v", j.Handled)
	}
	if loc := bulk(url.Values{"action": {"unassign"}, "id": {a, b2, c}}); !strings.Contains(loc, "done=3&") {
		t.Errorf("unassign: %q", loc)
	}

	// Refused as a whole.
	for _, tc := range []struct {
		form url.Values
		code string
		text string
	}{
		{url.Values{"action": {"handle"}}, "none", "Tick at least one check."},
		{url.Values{"action": {"handle"}, "id": {"nope", a}, "note": {strings.Repeat("x", store.MaxHandledNote+1)}}, "note", "The note may have at most"},
		{url.Values{"action": {"assign"}, "id": {a}, "email": {"owner@beta.test"}}, "user", "No enabled user of the tenant has this address."},
	} {
		loc := bulk(tc.form)
		if !strings.Contains(loc, "bulk_error="+tc.code) {
			t.Errorf("%v: %q", tc.form, loc)
			continue
		}
		if _, body := br.get(loc); !strings.Contains(body, tc.text) {
			t.Errorf("%v: no %q", tc.form, tc.text)
		}
	}
	if j, _ := f.db.Job(ctx, acme.ID, a); j.Handled != nil || j.Assignee != nil {
		t.Errorf("changed by a refused change: %+v %+v", j.Handled, j.Assignee)
	}
	// All the checks of the filters (open and invalid: a and c), not the
	// ticked one of beta.
	if loc := bulk(url.Values{"action": {"handle"}, "all": {"1"}, "id": {beta}}); loc != "/acme/panel/jobs?done=2&handled=no&of=2&verdict=invalid" {
		t.Errorf("all of the filters: %q", loc)
	}
	for _, id := range []string{a, c} {
		if j, _ := f.db.Job(ctx, acme.ID, id); j.Handled == nil {
			t.Errorf("%s not handled by all of the filters", id)
		}
	}
	if loc := bulk(url.Values{"action": {"handle"}, "all": {"1"}}); !strings.Contains(loc, "bulk_error=none") {
		t.Errorf("all of an empty filter: %q", loc)
	}
	resp, body := br.post("/acme/panel/jobs/bulk", url.Values{"action": {"drop"}, "id": {a}})
	wantStatus(t, "unknown action", resp, body, http.StatusBadRequest)

	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobHandled, Limit: 10})
	if len(es) != 4 || es[len(es)-1].Actor != "member@acme.test" || es[len(es)-1].Detail != "sent back" {
		t.Errorf("audit handled %+v", es)
	}
	es, _ = f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobAssign, Limit: 10})
	if len(es) != 4 {
		t.Errorf("audit assign: %d events", len(es))
	}
	es, _ = f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobUnassign, Limit: 10})
	if len(es) != 3 {
		t.Errorf("audit unassign: %d events", len(es))
	}
}

// The API changes several checks at once and answers each one's result;
// another tenant's key changes none of them; bad bodies and unknown users
// are refused.
func TestBulkAPI(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	a := f.checkHTML(t, "acme", bulkInvalid, false)
	b := f.checkHTML(t, "acme", bulkInvalid, false)

	var res api.BulkResult
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/bulk", `{"action":"handle","ids":["`+a+`","nope","`+b+`"],"note":"ok"}`, &res); resp.StatusCode != 200 ||
		res.Done != 2 || len(res.Results) != 3 || res.Results[0] != (api.BulkItem{ID: a, Result: api.BulkDone}) ||
		res.Results[1] != (api.BulkItem{ID: "nope", Result: api.BulkNotFound}) {
		t.Fatalf("handle: %d %+v", resp.StatusCode, res)
	}
	if j, _ := f.db.Job(ctx, acme.ID, b); j.Handled == nil || j.Handled.Note != "ok" || !strings.HasPrefix(j.Handled.By, "api key ") {
		t.Errorf("handled %+v", j.Handled)
	}
	res = api.BulkResult{}
	if resp := f.apiJSON(t, "POST", "beta", "/jobs/bulk", `{"action":"reopen","ids":["`+a+`"]}`, &res); resp.StatusCode != 200 ||
		res.Done != 0 || res.Results[0].Result != api.BulkNotFound {
		t.Errorf("beta's key: %d %+v", resp.StatusCode, res)
	}
	res = api.BulkResult{}
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/bulk", `{"action":"assign","ids":["`+a+`","`+b+`"],"email":"Owner@acme.test"}`, &res); resp.StatusCode != 200 || res.Done != 2 {
		t.Errorf("assign: %d %+v", resp.StatusCode, res)
	}
	if j, _ := f.db.Job(ctx, acme.ID, a); j.Assignee == nil || j.Assignee.Email != "owner@acme.test" {
		t.Errorf("assignee %+v", j.Assignee)
	}
	res = api.BulkResult{}
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/bulk", `{"action":"reopen","ids":["`+a+`","`+a+`"]}`, &res); resp.StatusCode != 200 || res.Done != 1 || len(res.Results) != 1 {
		t.Errorf("reopen: %d %+v", resp.StatusCode, res)
	}
	many := make([]string, api.MaxBulk+1)
	for i := range many {
		many[i] = `"j` + string(rune('a'+i%26)) + strings.Repeat("x", i/26) + `"`
	}
	for _, bad := range []string{``, `{}`, `[]`, `{"action":"handle"}`, `{"action":"handle","ids":[]}`, `{"action":"drop","ids":["` + a + `"]}`,
		`{"action":"assign","ids":["` + a + `"]}`, `{"action":"handle","ids":["` + a + `"],"x":1}`,
		`{"action":"handle","ids":[` + strings.Join(many, ",") + `]}`,
		`{"action":"handle","ids":["` + a + `"],"note":"` + strings.Repeat("x", store.MaxHandledNote+1) + `"}`} {
		if resp := f.apiJSON(t, "POST", "acme", "/jobs/bulk", bad, nil); resp.StatusCode != 400 {
			t.Errorf("%.80q: %d", bad, resp.StatusCode)
		}
	}
	req, _ := http.NewRequest("POST", f.URL+"/acme/api/v1/jobs/bulk", strings.NewReader(`{"action":"assign","ids":["`+a+`"],"email":"owner@beta.test"}`))
	req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
	resp, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var e httpx.ErrorBody
	json.NewDecoder(resp.Body).Decode(&e)
	resp.Body.Close()
	if resp.StatusCode != 400 || e.Error.Code != "no_such_user" {
		t.Errorf("beta's user: %d %+v", resp.StatusCode, e)
	}
}

// A bulk change keeps the marks a check has: one handled already keeps
// who handled it and the note, and one assigned to the same user keeps
// who assigned it (the seller's contact) and when, so its history and
// the reminder's date stay (review CF1, CF2). A bad note is refused also
// when all the checks are handled already.
func TestBulkKeepsMarks(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	a := f.checkHTML(t, "acme", bulkInvalid, false)
	b := f.checkHTML(t, "acme", bulkInvalid, false)
	if _, err := f.db.SetHandled(ctx, acme.ID, a, "member@acme.test", "sent back on Monday"); err != nil {
		t.Fatal(err)
	}
	var res api.BulkResult
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/bulk", `{"action":"handle","ids":["`+a+`","`+b+`"],"note":"bulk"}`, &res); resp.StatusCode != 200 ||
		res.Done != 1 || res.Results[0] != (api.BulkItem{ID: a, Result: api.BulkUnchanged}) || res.Results[1].Result != api.BulkDone {
		t.Fatalf("handle: %d %+v", resp.StatusCode, res)
	}
	if j, _ := f.db.Job(ctx, acme.ID, a); j.Handled == nil || j.Handled.By != "member@acme.test" || j.Handled.Note != "sent back on Monday" {
		t.Errorf("handled mark overwritten: %+v", j.Handled)
	}
	long := `{"action":"handle","ids":["` + a + `"],"note":"` + strings.Repeat("x", store.MaxHandledNote+1) + `"}`
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/bulk", long, nil); resp.StatusCode != 400 {
		t.Errorf("bad note of handled checks: %d", resp.StatusCode)
	}

	seller := store.SellerAssignedPrefix + "Hans Ltd"
	first, err := f.db.AssignJob(ctx, acme.ID, b, "owner@acme.test", seller)
	if err != nil {
		t.Fatal(err)
	}
	res = api.BulkResult{}
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/bulk", `{"action":"assign","ids":["`+b+`"],"email":"owner@acme.test"}`, &res); resp.StatusCode != 200 ||
		res.Done != 0 || res.Results[0].Result != api.BulkUnchanged {
		t.Fatalf("assign: %d %+v", resp.StatusCode, res)
	}
	j, _ := f.db.Job(ctx, acme.ID, b)
	if j.Assignee == nil || j.Assignee.By != seller || !j.Assignee.At.Equal(first.At) {
		t.Errorf("assignment overwritten: %+v", j.Assignee)
	}
	hs, err := f.db.JobHistory(ctx, acme.ID, j)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range hs {
		found = found || h.Kind == store.HistorySellerAssigned
	}
	if !found {
		t.Errorf("history lost the seller's assignment: %+v", hs)
	}
}

// Bulk delete removes the ticked checks with their files, in the panel
// only with its confirmation ticked as well, each in the audit log; the
// API deletes another tenant's check as not found; a deleted check is
// gone from the list and its page.
func TestBulkDelete(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	a := f.checkHTML(t, "acme", bulkInvalid, false)
	b := f.checkHTML(t, "acme", bulkInvalid, false)
	c := f.checkHTML(t, "acme", bulkInvalid, false)
	beta := f.checkHTML(t, "beta", bulkInvalid, false)

	br := f.english(t)
	br.login("acme", "member@acme.test")
	if _, body := br.get("/acme/panel/jobs"); !strings.Contains(body, `<option value="delete">Delete (with their files)</option>`) ||
		!strings.Contains(body, `name="confirm" value="delete"`) {
		t.Fatalf("no delete in the bulk form:\n%.6000s", body)
	}
	post := func(form url.Values) string {
		t.Helper()
		form.Set("back", "verdict=invalid")
		resp, body := br.post("/acme/panel/jobs/bulk", form)
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("bulk %v: %s %s", form, resp.Status, body)
		}
		return resp.Header.Get("Location")
	}
	if loc := post(url.Values{"action": {"delete"}, "id": {a, b}}); loc != "/acme/panel/jobs?bulk_error=confirm&verdict=invalid" {
		t.Fatalf("without confirmation: %q", loc)
	}
	if _, err := f.db.Job(ctx, acme.ID, a); err != nil {
		t.Fatalf("deleted without confirmation: %v", err)
	}
	loc := post(url.Values{"action": {"delete"}, "id": {a, b, beta}, "confirm": {"delete"}})
	if loc != "/acme/panel/jobs?deleted=1&done=2&of=3&verdict=invalid" {
		t.Fatalf("delete: %q", loc)
	}
	_, body := br.get(loc)
	if !strings.Contains(body, "2 of 3 selected checks deleted.") || strings.Contains(body, "/jobs/"+a+`"`) || !strings.Contains(body, "/jobs/"+c+`"`) {
		t.Errorf("list after deleting:\n%.6000s", body)
	}
	for _, id := range []string{a, b} {
		if _, err := f.db.Job(ctx, acme.ID, id); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s still there: %v", id, err)
		}
		if resp, _ := br.get("/acme/panel/jobs/" + id); resp.StatusCode != http.StatusNotFound {
			t.Errorf("page of %s: %s", id, resp.Status)
		}
	}
	betaT, _ := f.db.TenantBySlug(ctx, "beta")
	if _, err := f.db.Job(ctx, betaT.ID, beta); err != nil {
		t.Errorf("beta's check deleted by acme: %v", err)
	}
	evs, err := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobDelete, Limit: 10})
	if err != nil || len(evs) != 2 || evs[0].Actor != "member@acme.test" {
		t.Errorf("audit %v, %v", evs, err)
	}

	var res api.BulkResult
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/bulk", `{"action":"delete","ids":["`+c+`","`+beta+`","`+a+`"]}`, &res); resp.StatusCode != 200 ||
		res.Done != 1 || len(res.Results) != 3 || res.Results[0] != (api.BulkItem{ID: c, Result: api.BulkDone}) ||
		res.Results[1].Result != api.BulkNotFound || res.Results[2].Result != api.BulkNotFound {
		t.Fatalf("API delete: %d %+v", resp.StatusCode, res)
	}
	if _, err := f.db.Job(ctx, acme.ID, c); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("%s still there: %v", c, err)
	}
}

func TestBulkComment(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	a := f.checkHTML(t, "acme", bulkInvalid, false)
	b := f.checkHTML(t, "acme", bulkInvalid, false)
	beta := f.checkHTML(t, "beta", bulkInvalid, false)

	br := f.english(t)
	br.login("acme", "member@acme.test")
	if _, body := br.get("/acme/panel/jobs"); !strings.Contains(body, `<option value="comment">Comment (the note as comment)</option>`) {
		t.Fatalf("no comment in the bulk form:\n%.6000s", body)
	}
	post := func(form url.Values) string {
		t.Helper()
		form.Set("back", "verdict=invalid")
		resp, body := br.post("/acme/panel/jobs/bulk", form)
		if resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("bulk %v: %s %s", form, resp.Status, body)
		}
		return resp.Header.Get("Location")
	}
	if loc := post(url.Values{"action": {"comment"}, "id": {a, b}, "note": {"  "}}); loc != "/acme/panel/jobs?bulk_error=comment&verdict=invalid" {
		t.Fatalf("empty comment: %q", loc)
	}
	if _, body := br.get("/acme/panel/jobs?bulk_error=comment"); !strings.Contains(body, "A comment is text of 1 to 2000 bytes.") {
		t.Errorf("no error of an empty comment:\n%.6000s", body)
	}
	loc := post(url.Values{"action": {"comment"}, "id": {a, b, beta}, "note": {"Asked the supplier for a credit note"}})
	if loc != "/acme/panel/jobs?done=2&of=3&verdict=invalid" {
		t.Fatalf("comment: %q", loc)
	}
	for _, id := range []string{a, b} {
		cs, err := f.db.Comments(ctx, acme.ID, id)
		if err != nil || len(cs) != 1 || cs[0].Body != "Asked the supplier for a credit note" || cs[0].Author != "member@acme.test" {
			t.Errorf("comments of %s: %+v, %v", id, cs, err)
		}
	}
	betaT, _ := f.db.TenantBySlug(ctx, "beta")
	if cs, err := f.db.Comments(ctx, betaT.ID, beta); err != nil || len(cs) != 0 {
		t.Errorf("beta's check commented by acme: %+v, %v", cs, err)
	}
	evs, err := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobComment, Limit: 10})
	if err != nil || len(evs) != 2 || evs[0].Actor != "member@acme.test" {
		t.Errorf("audit %v, %v", evs, err)
	}

	// A check with the most comments is reported, the others commented.
	for i := 1; i < store.MaxJobComments; i++ {
		if _, err := f.db.AddComment(ctx, acme.ID, a, fmt.Sprintf("c%d", i), "member@acme.test", "x"); err != nil {
			t.Fatal(err)
		}
	}
	var res api.BulkResult
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/bulk", `{"action":"comment","ids":["`+a+`","`+b+`","`+beta+`"],"note":"Credit note received"}`, &res); resp.StatusCode != 200 ||
		res.Done != 1 || len(res.Results) != 3 || res.Results[0].Result != api.BulkTooManyComments ||
		res.Results[1] != (api.BulkItem{ID: b, Result: api.BulkDone}) || res.Results[2].Result != api.BulkNotFound {
		t.Fatalf("API comment: %d %+v", resp.StatusCode, res)
	}
	if cs, _ := f.db.Comments(ctx, acme.ID, b); len(cs) != 2 || cs[1].Body != "Credit note received" {
		t.Errorf("comments of %s: %+v", b, cs)
	}
	for _, bad := range []string{
		`{"action":"comment","ids":["` + b + `"]}`,
		`{"action":"comment","ids":["` + b + `"],"note":"   "}`,
		`{"action":"comment","ids":["` + b + `"],"note":"` + strings.Repeat("x", store.MaxCommentBody+1) + `"}`,
	} {
		if resp := f.apiJSON(t, "POST", "acme", "/jobs/bulk", bad, nil); resp.StatusCode != 400 {
			t.Errorf("%.80s: %s", bad, resp.Status)
		}
	}
	if cs, _ := f.db.Comments(ctx, acme.ID, b); len(cs) != 2 {
		t.Errorf("a refused bulk comment changed %s: %+v", b, cs)
	}
}
