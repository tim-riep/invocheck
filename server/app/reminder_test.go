package app

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

// A user of a tenant turns its own reminder of its open checks on (also
// with the open invalid checks assigned to nobody) and off on its
// account page, with the change in the audit log; without the
// platform's SMTP server (notify.*) the page has no such setting and the
// form answers 404; the administrators' account page has none.
func TestReminderPanel(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	b := f.english(t)
	b.login("acme", "member@acme.test")
	if _, body := b.get("/acme/panel/account"); strings.Contains(body, "Reminder of my open checks") {
		t.Error("reminder without notify")
	}
	if resp, _ := b.post("/acme/panel/account/reminder", url.Values{"reminder": {"on"}}); resp.StatusCode != http.StatusNotFound {
		t.Errorf("reminder without notify: %s", resp.Status)
	}

	f.pn.SetNotify(notify.New(notify.Options{DB: f.db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: 25, Security: "plain", From: "invocheck@platform.test"}}))
	_, body := b.get("/acme/panel/account")
	if !strings.Contains(body, "Reminder of my open checks") || !strings.Contains(body, `name="reminder" value="off" checked`) {
		t.Fatalf("account page:\n%s", body)
	}
	resp, body := b.post("/acme/panel/account/reminder", url.Values{"reminder": {"on"}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "The reminder is on") || !strings.Contains(body, `name="reminder" value="mine" checked`) {
		t.Fatalf("turn on: %s\n%s", resp.Status, body)
	}
	member := f.users["member@acme.test"]
	if level, err := f.db.UserReminder(ctx, member.TenantID, member.ID); err != nil || level != store.ReminderMine {
		t.Fatalf("stored: %v, %v", level, err)
	}
	if level, _ := f.db.UserReminder(ctx, member.TenantID, f.users["owner@acme.test"].ID); level != store.ReminderOff {
		t.Error("the owner's reminder is on as well")
	}
	resp, body = b.post("/acme/panel/account/reminder", url.Values{"reminder": {"unassigned"}})
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "and of the open invalid or rejected checks assigned to nobody") || !strings.Contains(body, `name="reminder" value="unassigned" checked`) {
		t.Fatalf("with unassigned: %s\n%s", resp.Status, body)
	}
	if level, _ := f.db.UserReminder(ctx, member.TenantID, member.ID); level != store.ReminderUnassigned {
		t.Errorf("stored with unassigned: %v", level)
	}
	if resp, body := b.post("/acme/panel/account/reminder", nil); resp.StatusCode != http.StatusOK || !strings.Contains(body, "The reminder is off") {
		t.Fatalf("turn off: %s\n%s", resp.Status, body)
	}
	if level, _ := f.db.UserReminder(ctx, member.TenantID, member.ID); level != store.ReminderOff {
		t.Error("still on")
	}
	evs, err := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: member.TenantID, Action: store.AuditUserChange, Limit: 10})
	if err != nil || len(evs) != 3 || evs[0].Detail != "reminder off" || evs[1].Detail != "reminder on with the checks assigned to nobody" || evs[2].Detail != "reminder on" || evs[2].Actor != "member@acme.test" {
		t.Fatalf("audit %v, %v", evs, err)
	}
	if _, body := b.get("/acme/panel/jobs"); !strings.Contains(body, `jobs?assignee=none&amp;handled=no&amp;verdict=problem">without anyone responsible</a>`) {
		t.Errorf("no link to the open invalid checks without anyone responsible:\n%s", body)
	}
	o := f.english(t)
	o.login("acme", "owner@acme.test")
	if _, body := o.get("/acme/panel/account"); !strings.Contains(body, "Reminder of my open checks") {
		t.Errorf("owner's page:\n%s", body)
	}
}
