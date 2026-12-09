package app

import (
	"context"
	"encoding/csv"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/store"
)

// A member marks an invalid check as handled with a note on its page; the
// list filters open and handled checks and the CSV carries the mark; the
// check is opened again; a bad note is refused; each step is audited.
// Another tenant's user cannot touch it.
func TestPanelHandled(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	const invalid = "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml"
	id := f.checkHTML(t, "acme", invalid, true)
	other := f.checkHTML(t, "acme", invalid, false)

	b := f.english(t)
	b.login("acme", "member@acme.test")
	_, body := b.get("/acme/panel/jobs/" + id)
	if !strings.Contains(body, "nobody has marked this check") || !strings.Contains(body, `action="/acme/panel/jobs/`+id+`/handled"`) {
		t.Fatalf("page without the handling:\n%.3000s", body)
	}
	resp, body := b.post("/acme/panel/jobs/"+id+"/handled", url.Values{"note": {strings.Repeat("x", store.MaxHandledNote+1)}})
	wantStatus(t, "long note", resp, body, http.StatusBadRequest)
	resp, body = b.post("/acme/panel/jobs/"+id+"/handled", url.Values{"note": {"sent back to the supplier"}})
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/acme/panel/jobs/"+id {
		t.Fatalf("mark: %s %s", resp.Status, body)
	}
	j, _ := f.db.Job(ctx, acme.ID, id)
	if j.Handled == nil || j.Handled.By != "member@acme.test" || j.Handled.Note != "sent back to the supplier" {
		t.Fatalf("stored %+v", j.Handled)
	}
	_, body = b.get("/acme/panel/jobs/" + id)
	if !strings.Contains(body, "member@acme.test") || !strings.Contains(body, "sent back to the supplier") || !strings.Contains(body, "/reopen") {
		t.Fatalf("page after marking:\n%.3000s", body)
	}
	_, body = b.get("/acme/panel/jobs?handled=yes")
	if !strings.Contains(body, "/jobs/"+id+`">`) || strings.Contains(body, "/jobs/"+other+`">`) {
		t.Errorf("handled list:\n%.4000s", body)
	}
	_, body = b.get("/acme/panel/jobs?handled=no&verdict=invalid")
	if strings.Contains(body, "/jobs/"+id+`">`) || !strings.Contains(body, "/jobs/"+other+`">`) {
		t.Errorf("open list:\n%.4000s", body)
	}
	resp, body = b.get("/acme/panel/jobs.csv?handled=yes")
	wantStatus(t, "csv", resp, body, http.StatusOK)
	rows, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil || len(rows) != 2 || rows[0][len(rows[0])-1] != "handled_note" || rows[1][1] != id ||
		rows[1][len(rows[1])-2] != "member@acme.test" || rows[1][len(rows[1])-1] != "sent back to the supplier" {
		t.Errorf("csv %v: %q", err, body)
	}
	// From the list of open checks back to it.
	resp, _ = b.post("/acme/panel/jobs/"+other+"/handled", url.Values{"from": {"open"}})
	if resp.StatusCode != http.StatusSeeOther || !strings.Contains(resp.Header.Get("Location"), "handled=no") {
		t.Errorf("mark from the list: %s %s", resp.Status, resp.Header.Get("Location"))
	}

	// Beta's owner cannot mark or open acme's check.
	ob := f.english(t)
	ob.login("beta", "owner@beta.test")
	resp, _ = ob.post("/beta/panel/jobs/"+id+"/reopen", nil)
	wantStatus(t, "beta reopens acme's", resp, "", http.StatusNotFound)
	resp, _ = ob.post("/beta/panel/jobs/"+other+"/handled", nil)
	wantStatus(t, "beta marks acme's", resp, "", http.StatusNotFound)

	resp, _ = b.post("/acme/panel/jobs/"+id+"/reopen", nil)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("reopen: %s", resp.Status)
	}
	if j, _ := f.db.Job(ctx, acme.ID, id); j.Handled != nil {
		t.Fatalf("still handled %+v", j.Handled)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobHandled, Limit: 10})
	if len(es) != 2 || es[1].Actor != "member@acme.test" || es[1].Target != id || es[1].Detail != "sent back to the supplier" {
		t.Errorf("audit handled %+v", es)
	}
	es, _ = f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobReopen, Limit: 10})
	if len(es) != 1 || es[0].Target != id {
		t.Errorf("audit reopen %+v", es)
	}
}

// The API marks a check as handled, shows the mark in the job, filters by
// it and opens the check again; bad bodies and notes are refused, another
// tenant's key gets 404, and the audit log names the key.
func TestHandledAPI(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	id := f.checkHTML(t, "acme", "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml", false)
	other := f.checkHTML(t, "acme", "../../tests/scenarios/architect-final-fee-attachments/valid-ubl.xml", false)

	for _, bad := range []string{`{"note":1}`, `{"notes":"x"}`, `[]`, `{"note":"` + strings.Repeat("x", store.MaxHandledNote+1) + `"}`} {
		if resp := f.apiJSON(t, "PUT", "acme", "/jobs/"+id+"/handled", bad, nil); resp.StatusCode != 400 {
			t.Errorf("%.20s: %d", bad, resp.StatusCode)
		}
	}
	if resp := f.apiJSON(t, "PUT", "beta", "/jobs/"+id+"/handled", "", nil); resp.StatusCode != 404 {
		t.Errorf("beta's key: %d", resp.StatusCode)
	}
	var h api.HandledState
	if resp := f.apiJSON(t, "PUT", "acme", "/jobs/"+id+"/handled", `{"note":"credit note requested"}`, &h); resp.StatusCode != 200 ||
		h.Note != "credit note requested" || !strings.HasPrefix(h.By, "api key ") || h.At.IsZero() {
		t.Fatalf("mark: %d %+v", resp.StatusCode, h)
	}
	// An empty body marks too.
	h = api.HandledState{}
	if resp := f.apiJSON(t, "PUT", "acme", "/jobs/"+other+"/handled", "", &h); resp.StatusCode != 200 || h.Note != "" {
		t.Fatalf("mark without a body: %d %+v", resp.StatusCode, h)
	}
	var j api.JobResponse
	if resp := f.apiJSON(t, "GET", "acme", "/jobs/"+id, "", &j); resp.StatusCode != 200 || j.Handled == nil || j.Handled.Note != "credit note requested" {
		t.Fatalf("job: %d %+v", resp.StatusCode, j.Handled)
	}
	if resp := f.apiJSON(t, "DELETE", "acme", "/jobs/"+other+"/handled", "", nil); resp.StatusCode != 204 {
		t.Fatalf("reopen: %d", resp.StatusCode)
	}
	if resp := f.apiJSON(t, "DELETE", "acme", "/jobs/"+other+"/handled", "", nil); resp.StatusCode != 204 {
		t.Fatalf("reopen twice: %d", resp.StatusCode)
	}
	if resp := f.apiJSON(t, "DELETE", "beta", "/jobs/"+id+"/handled", "", nil); resp.StatusCode != 404 {
		t.Errorf("beta's key reopens: %d", resp.StatusCode)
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
	if got := list("handled=true"); len(got) != 1 || got[0] != id {
		t.Errorf("handled: %v", got)
	}
	if got := list("handled=false"); len(got) != 1 || got[0] != other {
		t.Errorf("open: %v", got)
	}
	if resp := f.apiJSON(t, "GET", "acme", "/jobs?handled=maybe", "", nil); resp.StatusCode != 400 {
		t.Errorf("bad filter: %d", resp.StatusCode)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobHandled, Limit: 10})
	if len(es) != 2 || !strings.HasPrefix(es[0].Actor, "api key ") {
		t.Errorf("audit %+v", es)
	}
	es, _ = f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobReopen, Limit: 10})
	if len(es) != 1 {
		t.Errorf("audit reopen %+v", es)
	}
}

// The supplier sends the invalid invoice again, corrected: the valid
// check marks the invalid one as handled, the API names the correcting
// check, the work list of open invalid checks drops it and its page links
// the correction; reopened, it stays open.
func TestHandledByCorrection(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	const dir = "../../tests/scenarios/architect-final-fee-attachments/"
	bad := f.checkHTML(t, "acme", dir+"invalid-attachment-filename-ubl.xml", false)
	if j, _ := f.db.Job(ctx, acme.ID, bad); j.Handled != nil {
		t.Fatalf("handled before the correction: %+v", j.Handled)
	}
	f.clock.Advance(time.Second)
	fixed := f.checkHTML(t, "acme", dir+"valid-ubl.xml", false)

	var j api.JobResponse
	if resp := f.apiJSON(t, "GET", "acme", "/jobs/"+bad, "", &j); resp.StatusCode != 200 || j.Handled == nil ||
		j.Handled.CorrectedBy != fixed || j.Handled.By != "check "+fixed {
		t.Fatalf("invalid check: %d %+v", resp.StatusCode, j.Handled)
	}
	var v api.JobResponse
	if resp := f.apiJSON(t, "GET", "acme", "/jobs/"+fixed, "", &v); resp.StatusCode != 200 || v.Handled != nil {
		t.Fatalf("valid check: %d %+v", resp.StatusCode, v.Handled)
	}
	var l api.ListResponse
	if resp := f.apiJSON(t, "GET", "acme", "/jobs?handled=false&verdict=invalid", "", &l); resp.StatusCode != 200 || len(l.Jobs) != 0 {
		t.Fatalf("open invalid: %d %+v", resp.StatusCode, l.Jobs)
	}

	b := f.english(t)
	b.login("acme", "member@acme.test")
	_, body := b.get("/acme/panel/jobs/" + bad)
	if !strings.Contains(body, "corrected by the valid check") || !strings.Contains(body, `href="/acme/panel/jobs/`+fixed+`"`) {
		t.Fatalf("page of the invalid check:\n%.3000s", body)
	}
	if resp := f.apiJSON(t, "DELETE", "acme", "/jobs/"+bad+"/handled", "", nil); resp.StatusCode != 204 {
		t.Fatalf("reopen: %d", resp.StatusCode)
	}
	l = api.ListResponse{}
	if resp := f.apiJSON(t, "GET", "acme", "/jobs?handled=false&verdict=invalid", "", &l); resp.StatusCode != 200 || len(l.Jobs) != 1 || l.Jobs[0].ID != bad {
		t.Fatalf("open invalid after reopening: %d %+v", resp.StatusCode, l.Jobs)
	}
	// verdict=problem: the invalid and the rejected checks (review CH1).
	l = api.ListResponse{}
	if resp := f.apiJSON(t, "GET", "acme", "/jobs?handled=false&verdict=problem", "", &l); resp.StatusCode != 200 || len(l.Jobs) != 1 || l.Jobs[0].ID != bad {
		t.Fatalf("open problems: %d %+v", resp.StatusCode, l.Jobs)
	}
	if _, body := b.get("/acme/panel/jobs?handled=no&verdict=problem"); !strings.Contains(body, bad) || !strings.Contains(body, `<option value="problem" selected>invalid or rejected</option>`) {
		t.Fatalf("panel's open problems:\n%.3000s", body)
	}
	if resp := f.apiJSON(t, "GET", "acme", "/jobs?verdict=problems", "", nil); resp.StatusCode != 400 {
		t.Fatalf("unknown verdict: %d", resp.StatusCode)
	}

	// The owner turns it off: the next correction leaves the check open.
	ob := f.english(t)
	ob.login("acme", "owner@acme.test")
	if _, body := ob.get("/acme/panel/settings"); !strings.Contains(body, `name="auto_handle" checked`) {
		t.Fatalf("settings without the default:\n%.3000s", body)
	}
	resp, body := ob.post("/acme/panel/settings", url.Values{"language": {"en"}})
	wantStatus(t, "settings", resp, body, http.StatusOK)
	if tn, _ := f.db.Tenant(ctx, acme.ID); !tn.Settings.NoAutoHandle {
		t.Fatalf("settings %+v", tn.Settings)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSettings, Limit: 1})
	if len(es) != 1 || !strings.Contains(es[0].Detail, "auto_handle=false") {
		t.Errorf("audit %+v", es)
	}
	f.clock.Advance(time.Second)
	f.checkHTML(t, "acme", dir+"valid-ubl.xml", false)
	if j, _ := f.db.Job(ctx, acme.ID, bad); j.Handled != nil {
		t.Errorf("marked while turned off: %+v", j.Handled)
	}
	resp, body = ob.post("/acme/panel/settings", url.Values{"language": {"en"}, "auto_handle": {"on"}})
	wantStatus(t, "settings on", resp, body, http.StatusOK)
	f.clock.Advance(time.Second)
	again := f.checkHTML(t, "acme", dir+"valid-ubl.xml", false)
	if j, _ := f.db.Job(ctx, acme.ID, bad); j.Handled.CorrectedBy() != again {
		t.Errorf("on again: %+v", j.Handled)
	}
}
