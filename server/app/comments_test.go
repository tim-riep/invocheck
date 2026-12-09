package app

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/emersion/go-smtp"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

// Comments on a check: added in the panel and by the API, listed by the
// API, shown in the history on the page, refused when empty, kept from
// another tenant, in the audit log, and mailed to the user the check is
// assigned to (not to its own author).
func TestCommentsApp(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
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
	// Not assigned: no mail.
	if resp, body := b.post("/acme/panel/jobs/"+id+"/comment", url.Values{"body": {"asked the supplier\nfor a credit note"}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("comment: %s %s", resp.Status, body)
	}
	if resp, body := b.post("/acme/panel/jobs/"+id+"/comment", url.Values{"body": {"   "}}); resp.StatusCode != http.StatusBadRequest ||
		!strings.Contains(body, "A comment is text of 1 to 2000 bytes.") {
		t.Errorf("empty comment: %s", resp.Status)
	}
	if _, err := f.db.AssignJob(ctx, acme.ID, id, "owner@acme.test", "member@acme.test"); err != nil {
		t.Fatal(err)
	}
	if n := len(mb.all()); n != 0 {
		t.Fatalf("%d mails before the comment on an assigned check", n)
	}
	if resp, body := b.post("/acme/panel/jobs/"+id+"/comment", url.Values{"body": {"credit note promised for Friday"}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("comment: %s %s", resp.Status, body)
	}
	ms := mb.all()
	if len(ms) != 1 || strings.Join(ms[0].to, ",") != "owner@acme.test" {
		t.Fatalf("mails %v", ms)
	}
	h, text, _ := readMail(t, ms[0].data)
	subject, _ := h.Subject()
	if subject != "Kommentar zur Prüfung der Rechnung HI-2026-0219" || !strings.Contains(text, "> credit note promised for Friday") ||
		!strings.Contains(text, "member@acme.test hat diese Ihnen zugewiesene Prüfung") || !strings.Contains(text, "https://panel.test/acme/panel/jobs/"+id) {
		t.Errorf("mail %q:\n%s", subject, text)
	}
	// The assignee's own comment: no mail.
	o := f.english(t)
	o.login("acme", "owner@acme.test")
	if resp, body := o.post("/acme/panel/jobs/"+id+"/comment", url.Values{"body": {"thanks"}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("own comment: %s %s", resp.Status, body)
	}
	if n := len(mb.all()); n != 1 {
		t.Errorf("%d mails after the assignee's own comment", n)
	}

	// The API.
	var c api.CommentState
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/"+id+"/comments", `{"body":"  credit note received  "}`, &c); resp.StatusCode != http.StatusCreated {
		t.Fatalf("API comment: %d", resp.StatusCode)
	}
	if c.Body != "credit note received" || !strings.HasPrefix(c.Author, "api key ") || c.ID == "" || c.At.IsZero() {
		t.Errorf("API comment %+v", c)
	}
	for _, bad := range []string{`{"body":""}`, `{"text":"x"}`, `[]`, `{"body":"` + strings.Repeat("x", 2001) + `"}`} {
		if resp := f.apiJSON(t, "POST", "acme", "/jobs/"+id+"/comments", bad, nil); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%.30s: %d", bad, resp.StatusCode)
		}
	}
	if resp := f.apiJSON(t, "POST", "beta", "/jobs/"+id+"/comments", `{"body":"beta's"}`, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("beta's key adds: %d", resp.StatusCode)
	}
	if resp := f.apiJSON(t, "GET", "beta", "/jobs/"+id+"/comments", "", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("beta's key lists: %d", resp.StatusCode)
	}
	// A disabled assignee (who may have left) hears of no comment.
	owner, _ := f.db.UserByEmail(ctx, acme.ID, "owner@acme.test")
	if err := f.db.SetUserEnabled(ctx, acme.ID, owner.ID, false); err != nil {
		t.Fatal(err)
	}
	if resp, body := b.post("/acme/panel/jobs/"+id+"/comment", url.Values{"body": {"owner is away"}}); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("comment: %s %s", resp.Status, body)
	}
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/"+id+"/comments", `{"body":"still away"}`, nil); resp.StatusCode != http.StatusCreated {
		t.Fatalf("API comment: %d", resp.StatusCode)
	}
	if n := len(mb.all()); n != 1 {
		t.Errorf("%d mails after comments to a disabled assignee", n)
	}
	if err := f.db.SetUserEnabled(ctx, acme.ID, owner.ID, true); err != nil {
		t.Fatal(err)
	}
	var list api.CommentsResponse
	if resp := f.apiJSON(t, "GET", "acme", "/jobs/"+id+"/comments", "", &list); resp.StatusCode != http.StatusOK {
		t.Fatalf("list: %d", resp.StatusCode)
	}
	var got []string
	for _, c := range list.Comments {
		got = append(got, c.Body)
	}
	if want := "asked the supplier\nfor a credit note|credit note promised for Friday|thanks|credit note received|owner is away|still away"; strings.Join(got, "|") != want {
		t.Errorf("comments %q", got)
	}
	var hist api.HistoryResponse
	if resp := f.apiJSON(t, "GET", "acme", "/jobs/"+id+"/history", "", &hist); resp.StatusCode != http.StatusOK {
		t.Fatalf("history: %d", resp.StatusCode)
	}
	n := 0
	for _, e := range hist.Events {
		if e.Kind == store.HistoryComment {
			n++
		}
	}
	if n != 6 {
		t.Errorf("%d comments in the history: %+v", n, hist.Events)
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobComment, Limit: 10})
	if len(es) != 6 || es[0].Target != id || es[2].Detail != c.ID {
		t.Errorf("audit %+v", es)
	}

	_, body := b.get("/acme/panel/jobs/" + id)
	for _, s := range []string{"<h2>History</h2>", "comment", "asked the supplier\nfor a credit note", "credit note received",
		`action="/acme/panel/jobs/` + id + `/comment"`, "Add comment"} {
		if !strings.Contains(body, s) {
			t.Errorf("page without %q", s)
		}
	}
}

// Deleting comments: the author in the panel, an owner every one, an API
// key only its own; the history and the audit log show the deletion.
func TestCommentDeleteApp(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	id := f.checkHTML(t, "acme", "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml", false)
	b := f.english(t)
	b.login("acme", "member@acme.test")
	o := f.english(t)
	o.login("acme", "owner@acme.test")
	for _, c := range []struct {
		br   *browser
		body string
	}{{b, "note of the member"}, {o, "note of the owner"}} {
		if resp, body := c.br.post("/acme/panel/jobs/"+id+"/comment", url.Values{"body": {c.body}}); resp.StatusCode != http.StatusSeeOther {
			t.Fatalf("comment: %s %s", resp.Status, body)
		}
	}
	var key api.CommentState
	if resp := f.apiJSON(t, "POST", "acme", "/jobs/"+id+"/comments", `{"body":"note of the key"}`, &key); resp.StatusCode != http.StatusCreated {
		t.Fatalf("API comment: %d", resp.StatusCode)
	}
	cs, _ := f.db.Comments(ctx, acme.ID, id)
	if len(cs) != 3 {
		t.Fatalf("%d comments", len(cs))
	}
	member, owner := cs[0].ID, cs[1].ID
	del := func(id, c string) string { return "/acme/panel/jobs/" + id + "/comments/" + c + "/delete" }

	// The member sees the button at its own comment only.
	_, page := b.get("/acme/panel/jobs/" + id)
	if !strings.Contains(page, del(id, member)) || strings.Contains(page, del(id, owner)) || strings.Contains(page, del(id, key.ID)) {
		t.Errorf("member's page: delete buttons wrong")
	}
	_, page = o.get("/acme/panel/jobs/" + id)
	for _, c := range []string{member, owner, key.ID} {
		if !strings.Contains(page, del(id, c)) {
			t.Errorf("owner's page without the button of %s", c)
		}
	}
	if resp, _ := b.post(del(id, owner), nil); resp.StatusCode != http.StatusForbidden {
		t.Errorf("member deletes the owner's comment: %s", resp.Status)
	}
	if resp, _ := b.post(del(id, "nope"), nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("member deletes no comment: %s", resp.Status)
	}
	if resp, body := b.post(del(id, member), nil); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("member deletes its comment: %s %s", resp.Status, body)
	}

	// The API key: not a user's comment, nor one of another tenant.
	if resp := f.apiJSON(t, "DELETE", "acme", "/jobs/"+id+"/comments/"+owner, "", nil); resp.StatusCode != http.StatusForbidden {
		t.Errorf("API deletes the owner's comment: %d", resp.StatusCode)
	}
	if resp := f.apiJSON(t, "DELETE", "beta", "/jobs/"+id+"/comments/"+key.ID, "", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("API of beta: %d", resp.StatusCode)
	}
	if resp := f.apiJSON(t, "DELETE", "acme", "/jobs/"+id+"/comments/"+key.ID, "", nil); resp.StatusCode != http.StatusNoContent {
		t.Errorf("API deletes its comment: %d", resp.StatusCode)
	}
	if resp := f.apiJSON(t, "DELETE", "acme", "/jobs/"+id+"/comments/"+key.ID, "", nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("API deletes it again: %d", resp.StatusCode)
	}
	// The owner deletes its own (and could any other).
	if resp, body := o.post(del(id, owner), nil); resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("owner deletes: %s %s", resp.Status, body)
	}
	if cs, _ := f.db.Comments(ctx, acme.ID, id); len(cs) != 0 {
		t.Errorf("%d comments left", len(cs))
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditJobCommentDelete, Limit: 10})
	if len(es) != 3 || es[2].Actor != "member@acme.test" || es[2].Detail != member || es[2].Target != id {
		t.Errorf("audit %+v", es)
	}
	_, page = o.get("/acme/panel/jobs/" + id)
	if strings.Count(page, "comment deleted") != 3 || strings.Contains(page, "note of the member") {
		t.Errorf("history after the deletions")
	}
}
