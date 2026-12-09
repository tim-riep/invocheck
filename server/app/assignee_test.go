package app

import (
	"context"
	"encoding/csv"
	"encoding/json"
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

// A member assigns a check to the owner on its page and another to
// itself; the list filters by me, nobody, somebody and a user, links
// "My open checks", shows the assignee and the CSV carries it; an
// unknown address is refused; the check is unassigned; each step is
// audited. Another tenant's user cannot touch it.
func TestPanelAssignee(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	const invalid = "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml"
	id := f.checkHTML(t, "acme", invalid, true)
	mine := f.checkHTML(t, "acme", invalid, false)
	nobody := f.checkHTML(t, "acme", invalid, false)

	b := f.english(t)
	b.login("acme", "member@acme.test")
	_, body := b.get("/acme/panel/jobs/" + id)
	if !strings.Contains(body, "not assigned to anybody yet") || !strings.Contains(body, `action="/acme/panel/jobs/`+id+`/assign"`) ||
		!strings.Contains(body, `<option value="member@acme.test" selected>`) || !strings.Contains(body, `<option value="owner@acme.test">`) {
		t.Fatalf("page without the assignee:\n%.4000s", body)
	}
	resp, body := b.post("/acme/panel/jobs/"+id+"/assign", url.Values{"email": {"owner@beta.test"}})
	wantStatus(t, "beta's user", resp, body, http.StatusBadRequest)
	resp, body = b.post("/acme/panel/jobs/"+id+"/assign", url.Values{"email": {"owner@acme.test"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/acme/panel/jobs/"+id {
		t.Fatalf("assign: %s %s", resp.Status, body)
	}
	j, _ := f.db.Job(ctx, acme.ID, id)
	if j.Assignee == nil || j.Assignee.Email != "owner@acme.test" || j.Assignee.By != "member@acme.test" {
		t.Fatalf("stored %+v", j.Assignee)
	}
	_, body = b.get("/acme/panel/jobs/" + id)
	if !strings.Contains(body, "owner@acme.test · assigned by member@acme.test") || !strings.Contains(body, `<option value="owner@acme.test" selected>`) ||
		!strings.Contains(body, "/unassign") {
		t.Fatalf("page after assigning:\n%.4000s", body)
	}
	// Without an address: to the user itself, back to its list.
	resp, _ = b.post("/acme/panel/jobs/"+mine+"/assign", url.Values{"from": {"mine"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/acme/panel/jobs?assignee=me&handled=no" {
		t.Fatalf("assign to me: %s %s", resp.Status, resp.Header.Get("Location"))
	}
	listed := func(q string, want ...string) {
		t.Helper()
		_, body := b.get("/acme/panel/jobs?" + q)
		for _, x := range []string{id, mine, nobody} {
			in := strings.Contains(body, "/jobs/"+x+`">`)
			if in != (strings.Contains(strings.Join(want, ","), x)) {
				t.Errorf("%s: %s listed %v:\n%.3000s", q, x, in, body)
			}
		}
	}
	listed("assignee=me", mine)
	listed("assignee=none", nobody)
	listed("assignee=any", id, mine)
	listed("assignee=OWNER%40acme.test", id)
	listed("assignee=nobody%40acme.test")
	listed("assignee=bogus", id, mine, nobody) // no filter
	_, body = b.get("/acme/panel/jobs")
	if !strings.Contains(body, `href="/acme/panel/jobs?assignee=me&amp;handled=no"`) || !strings.Contains(body, `<small class="assignee"`) ||
		!strings.Contains(body, `<option value="owner@acme.test">owner@acme.test</option>`) {
		t.Errorf("list:\n%.4000s", body)
	}
	resp, body = b.get("/acme/panel/jobs.csv?assignee=me")
	wantStatus(t, "csv", resp, body, http.StatusOK)
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil || len(rows) != 2 || rows[0][17] != "assigned_to" || rows[1][1] != mine || rows[1][17] != "member@acme.test" {
		t.Errorf("csv %v: %q", err, body)
	}

	// Beta's owner cannot assign or unassign acme's check.
	ob := f.english(t)
	ob.login("beta", "owner@beta.test")
	resp, _ = ob.post("/beta/panel/jobs/"+id+"/unassign", nil)
	wantStatus(t, "beta unassigns acme's", resp, "", http.StatusNotFound)
	resp, _ = ob.post("/beta/panel/jobs/"+nobody+"/assign", url.Values{"email": {"owner@beta.test"}})
	wantStatus(t, "beta assigns acme's", resp, "", http.StatusNotFound)

	resp, _ = b.post("/acme/panel/jobs/"+id+"/unassign", nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("unassign: %s", resp.Status)
	}
	if j, _ := f.db.Job(ctx, acme.ID, id); j.Assignee != nil {
		t.Fatalf("still assigned %+v", j.Assignee)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobAssign, Limit: 10})
	if len(es) != 2 || es[1].Actor != "member@acme.test" || es[1].Target != id || es[1].Detail != "owner@acme.test" {
		t.Errorf("audit assign %+v", es)
	}
	es, _ = f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobUnassign, Limit: 10})
	if len(es) != 1 || es[0].Target != id || es[0].Detail != "owner@acme.test" {
		t.Errorf("audit unassign %+v", es)
	}
}

// The API assigns a check, shows the assignee in the job, filters by it
// and unassigns it; bad bodies and unknown users are refused, another
// tenant's key gets 404, and the audit log names the key.
func TestAssigneeAPI(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	id := f.checkHTML(t, "acme", "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml", false)
	other := f.checkHTML(t, "acme", "../../tests/scenarios/architect-final-fee-attachments/valid-ubl.xml", false)

	for _, bad := range []string{``, `{}`, `{"email":1}`, `{"mail":"owner@acme.test"}`, `[]`} {
		if resp := f.apiJSON(t, "PUT", "acme", "/jobs/"+id+"/assignee", bad, nil); resp.StatusCode != 400 {
			t.Errorf("%q: %d", bad, resp.StatusCode)
		}
	}
	for _, email := range []string{"owner@beta.test", "nobody@acme.test"} {
		req, _ := http.NewRequest("PUT", f.URL+"/acme/api/v1/jobs/"+id+"/assignee", strings.NewReader(`{"email":"`+email+`"}`))
		req.Header.Set("Authorization", "Bearer "+f.keys["acme"])
		resp, err := f.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var e httpx.ErrorBody
		json.NewDecoder(resp.Body).Decode(&e)
		resp.Body.Close()
		if resp.StatusCode != 400 || e.Error.Code != "no_such_user" {
			t.Errorf("%s: %d %+v", email, resp.StatusCode, e)
		}
	}
	if resp := f.apiJSON(t, "PUT", "beta", "/jobs/"+id+"/assignee", `{"email":"owner@beta.test"}`, nil); resp.StatusCode != 404 {
		t.Errorf("beta's key: %d", resp.StatusCode)
	}
	var a api.AssigneeState
	if resp := f.apiJSON(t, "PUT", "acme", "/jobs/"+id+"/assignee", `{"email":"Member@acme.test"}`, &a); resp.StatusCode != 200 ||
		a.Email != "member@acme.test" || !strings.HasPrefix(a.By, "api key ") || a.At.IsZero() {
		t.Fatalf("assign: %d %+v", resp.StatusCode, a)
	}
	var j api.JobResponse
	if resp := f.apiJSON(t, "GET", "acme", "/jobs/"+id, "", &j); resp.StatusCode != 200 || j.Assignee == nil || j.Assignee.Email != "member@acme.test" {
		t.Fatalf("job: %d %+v", resp.StatusCode, j.Assignee)
	}
	list := func(q string) []string {
		t.Helper()
		var l api.ListResponse
		if resp := f.apiJSON(t, "GET", "acme", "/jobs?"+q, "", &l); resp.StatusCode != 200 {
			t.Fatalf("list %s: %d", q, resp.StatusCode)
		}
		var ids []string
		for _, j := range l.Jobs {
			ids = append(ids, j.ID)
		}
		return ids
	}
	if got := list("assignee=member%40acme.test"); len(got) != 1 || got[0] != id {
		t.Errorf("member's: %v", got)
	}
	if got := list("assignee=any"); len(got) != 1 || got[0] != id {
		t.Errorf("any: %v", got)
	}
	if got := list("assignee=none"); len(got) != 1 || got[0] != other {
		t.Errorf("none: %v", got)
	}
	if resp := f.apiJSON(t, "GET", "acme", "/jobs?assignee=me", "", nil); resp.StatusCode != 400 {
		t.Errorf("bad filter: %d", resp.StatusCode)
	}
	if resp := f.apiJSON(t, "DELETE", "beta", "/jobs/"+id+"/assignee", "", nil); resp.StatusCode != 404 {
		t.Errorf("beta's key unassigns: %d", resp.StatusCode)
	}
	if resp := f.apiJSON(t, "DELETE", "acme", "/jobs/"+id+"/assignee", "", nil); resp.StatusCode != 204 {
		t.Fatalf("unassign: %d", resp.StatusCode)
	}
	if resp := f.apiJSON(t, "DELETE", "acme", "/jobs/"+id+"/assignee", "", nil); resp.StatusCode != 204 {
		t.Fatalf("unassign twice: %d", resp.StatusCode)
	}
	if got := list("assignee=any"); len(got) != 0 {
		t.Errorf("any after unassign: %v", got)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobAssign, Limit: 10})
	if len(es) != 1 || !strings.HasPrefix(es[0].Actor, "api key ") || es[0].Detail != "member@acme.test" {
		t.Errorf("audit %+v", es)
	}
	es, _ = f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobUnassign, Limit: 10})
	if len(es) != 1 || es[0].Detail != "member@acme.test" {
		t.Errorf("audit unassign %+v", es)
	}
}

// Assigning a check to another user mails it the invoice's facts and a
// link to the check; assigning it to oneself or to the same user again
// mails nothing.
func TestAssigneeMail(t *testing.T) {
	f := newPanelServer(t, nil, true)
	id := f.checkHTML(t, "acme", "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml", false)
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

	b := f.english(t)
	b.login("acme", "member@acme.test")
	if resp, body := b.post("/acme/panel/jobs/"+id+"/assign", nil); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("assign to me: %s %s", resp.Status, body)
	}
	if n := len(mb.all()); n != 0 {
		t.Fatalf("%d mails for assigning oneself", n)
	}
	if resp, body := b.post("/acme/panel/jobs/"+id+"/assign", url.Values{"email": {"owner@acme.test"}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("assign: %s %s", resp.Status, body)
	}
	ms := mb.all()
	if len(ms) != 1 || strings.Join(ms[0].to, ",") != "owner@acme.test" {
		t.Fatalf("mails %v", ms)
	}
	h, text, _ := readMail(t, ms[0].data)
	subject, _ := h.Subject()
	// In the tenant's language.
	if subject != "Prüfung der Rechnung HI-2026-0219 Ihnen zugewiesen" || !strings.Contains(text, "member@acme.test hat Ihnen diese Prüfung von acme") ||
		!strings.Contains(text, "https://panel.test/acme/panel/jobs/"+id) || !strings.Contains(text, "Ergebnis: ungültig") {
		t.Errorf("mail %q:\n%s", subject, text)
	}
	// Assigned to the same user again (a repeated PUT of an ERP, a second
	// click): no second mail (review DA1).
	if resp, body := b.post("/acme/panel/jobs/"+id+"/assign", url.Values{"email": {"owner@acme.test"}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("assign again: %s %s", resp.Status, body)
	}
	if n := len(mb.all()); n != 1 {
		t.Errorf("%d mails after assigning the same user again", n)
	}
}
