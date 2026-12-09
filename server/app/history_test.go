package app

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/store"
)

// A check's history lists its own steps and what users and API keys did
// to it, on its page (English and German) and by GET /jobs/{id}/history;
// an administrator's step names no one; another tenant's key gets 404.
func TestJobHistoryApp(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	id := f.checkHTML(t, "acme", "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml", false)

	b := f.english(t)
	b.login("acme", "member@acme.test")
	if resp, body := b.post("/acme/panel/jobs/"+id+"/assign", url.Values{"email": {"owner@acme.test"}}); resp.StatusCode != 303 {
		t.Fatalf("assign: %s %s", resp.Status, body)
	}
	if resp, body := b.post("/acme/panel/jobs/"+id+"/handled", url.Values{"note": {"sent back to the supplier"}}); resp.StatusCode != 303 {
		t.Fatalf("handled: %s %s", resp.Status, body)
	}
	if resp := f.apiJSON(t, "DELETE", "acme", "/jobs/"+id+"/handled", "", nil); resp.StatusCode != 204 {
		t.Fatalf("reopen: %d", resp.StatusCode)
	}
	if err := f.db.AddAudit(ctx, &store.AuditEvent{TenantID: acme.ID, Actor: "root@platform.test", Action: store.AuditJobUnassign, Target: id, Detail: "owner@acme.test", ByAdmin: true}); err != nil {
		t.Fatal(err)
	}

	var h api.HistoryResponse
	if resp := f.apiJSON(t, "GET", "acme", "/jobs/"+id+"/history", "", &h); resp.StatusCode != 200 {
		t.Fatalf("history: %d", resp.StatusCode)
	}
	var got []string
	for _, e := range h.Events {
		if e.At.IsZero() {
			t.Errorf("no time: %+v", e)
		}
		actor := e.Actor
		if strings.HasPrefix(actor, "api key ") {
			actor = "api key"
		}
		got = append(got, e.Kind+"|"+actor+"|"+e.Detail)
	}
	want := []string{"received||sync", "finished||invalid", "job.assign|member@acme.test|owner@acme.test",
		"job.handled|member@acme.test|sent back to the supplier", "job.reopen|api key|", "job.unassign||owner@acme.test"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("history\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !h.Events[len(h.Events)-1].Admin {
		t.Errorf("admin's step: %+v", h.Events[len(h.Events)-1])
	}
	if resp := f.apiJSON(t, "GET", "beta", "/jobs/"+id+"/history", "", nil); resp.StatusCode != 404 {
		t.Errorf("beta's key: %d", resp.StatusCode)
	}

	_, body := b.get("/acme/panel/jobs/" + id)
	for _, s := range []string{"<h2>History</h2>", "received", "synchronous", "checked", "assigned", "marked as handled",
		"sent back to the supplier", "opened again", "a platform administrator", "unassigned"} {
		if !strings.Contains(body, s) {
			t.Errorf("page without %q", s)
		}
	}
	if strings.Contains(body, "root@platform.test") {
		t.Error("page names the administrator")
	}
	de := f.browser(t)
	de.lang = "de"
	de.login("acme", "owner@acme.test")
	_, body = de.get("/acme/panel/jobs/" + id)
	for _, s := range []string{"<h2>Verlauf</h2>", "eingegangen", "ungültig", "als erledigt markiert", "wieder geöffnet"} {
		if !strings.Contains(body, s) {
			t.Errorf("German page without %q", s)
		}
	}
}
