package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-smtp"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

// checkHTML checks an invoice of the tenant synchronously, with the HTML
// report if html, and returns the job's id.
func (f *panelFixture) checkHTML(t *testing.T, slug, path string, html bool) string {
	t.Helper()
	h := "0"
	if html {
		h = "1"
	}
	req, _ := http.NewRequest("POST", f.URL+"/"+slug+"/api/v1/check?lang=en&html="+h, bytes.NewReader(read(t, path)))
	req.Header.Set("Content-Type", "application/xml")
	req.Header.Set("Authorization", "Bearer "+f.keys[slug])
	resp, err := f.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r struct{ ID string }
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || resp.StatusCode != 200 || r.ID == "" {
		t.Fatalf("check: %s %v", resp.Status, err)
	}
	return r.ID
}

// With automatic report mails on, the sweep mails each invalid check sent
// by the API since then to the seller's address in the invoice, with a
// submission link and Reply-To as set; not a valid one, not one made
// before, not a repeat, not one without the seller's address, nothing of
// another tenant. The check's page tells the outcome, the mails are
// listed and audited. A refused mail is tried three times; turned off,
// nothing more is sent.
func TestAutoMail(t *testing.T) {
	mb := &flakyMailbox{}
	srv := smtp.NewServer(mb)
	srv.Domain = "localhost"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	var nt *notify.Notifier
	f := newPanelServerDeps(t, func(c *config.Config) { c.HTTP.PublicURL = "https://invocheck.test" }, true, nil, func(d *Deps) {
		db := d.Shares.(*store.DB)
		nt = notify.New(notify.Options{DB: db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port,
			Security: "plain", From: "invocheck@platform.test"}})
		d.Notify, d.ReportMails = nt, db
	})
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	const (
		invalid   = "../../tests/scenarios/architect-final-fee-attachments/invalid-attachment-filename-ubl.xml"
		invalid2  = "../../tests/scenarios/azores-hotel-supplier-16-9-4/invalid-discount-at-16-ubl.xml"
		noAddress = "../../tests/scenarios/advance-payment/invalid-line-category-ubl.xml"
		valid     = "../../tests/scenarios/architect-final-fee-attachments/valid-ubl.xml"
	)
	b := f.english(t)
	b.login("acme", "owner@acme.test")

	// Without the platform's SMTP server: no such settings.
	if _, body := b.get("/acme/panel/settings"); strings.Contains(body, `name="auto_mail"`) {
		t.Fatal("automatic mails offered without an SMTP server")
	}
	f.pn.SetNotify(nt)

	before := f.checkHTML(t, "acme", "../../tests/scenarios/belgian-caterer-event-12-21-6-direct-debit/invalid-breakage-charge-total-ubl.xml", true)
	f.clock.Advance(2 * time.Second)

	_, body := b.get("/acme/panel/settings")
	if !strings.Contains(body, `name="auto_mail"`) || !strings.Contains(body, `name="auto_mail_link"`) {
		t.Fatalf("settings without the automatic mails:\n%.3000s", body)
	}
	form := url.Values{"language": {"en"}, "notify": {""}, "auto_mail": {"on"}, "auto_mail_link": {"on"}, "auto_mail_reply_to": {"not an address"}}
	resp, body := b.post("/acme/panel/settings", form)
	wantStatus(t, "bad reply-to", resp, body, 400)
	form.Set("auto_mail_reply_to", " AP@Acme.test ")
	resp, body = b.post("/acme/panel/settings", form)
	wantStatus(t, "auto mail on", resp, body, 200)
	tn, _ := f.db.Tenant(ctx, acme.ID)
	a := tn.Settings.AutoMail
	if a == nil || !a.SubmitLink || a.ReplyTo != "ap@acme.test" || a.Since == 0 {
		t.Fatalf("setting %+v", a)
	}
	since := a.Since
	if _, body = b.get("/acme/panel/settings"); !strings.Contains(body, `name="auto_mail" checked`) || !strings.Contains(body, `value="ap@acme.test"`) {
		t.Fatal("the settings page does not show the setting")
	}

	sent := f.checkHTML(t, "acme", invalid, true)
	// Checks in the same second are ordered by id (repeats).
	f.clock.Advance(time.Second)
	repeat := f.checkHTML(t, "acme", invalid, false)
	textOnly := f.checkHTML(t, "acme", invalid2, false)
	none := f.checkHTML(t, "acme", noAddress, true)
	ok := f.checkHTML(t, "acme", valid, true)
	other := f.checkHTML(t, "beta", invalid, true)

	f.clock.Advance(time.Minute)
	// Saving the settings again keeps the time they were turned on.
	resp, body = b.post("/acme/panel/settings", form)
	wantStatus(t, "saved again", resp, body, 200)
	if tn, _ := f.db.Tenant(ctx, acme.ID); tn.Settings.AutoMail.Since != since {
		t.Fatalf("since moved: %d, was %d", tn.Settings.AutoMail.Since, since)
	}

	f.pn.AutoMails(ctx)
	ms := mb.all()
	if len(ms) != 2 {
		t.Fatalf("%d mails", len(ms))
	}
	h, text, att := readMail(t, ms[0].data)
	if strings.Join(ms[0].to, ",") != "buero@hollmann-ilic.example" || len(att) != 1 {
		t.Errorf("first mail to %v, %d attachments", ms[0].to, len(att))
	}
	if rt, _ := h.AddressList("Reply-To"); len(rt) != 1 || rt[0].Address != "ap@acme.test" {
		t.Errorf("reply-to %v", rt)
	}
	if h.Get("Auto-Submitted") != "auto-generated" {
		t.Errorf("Auto-Submitted %q", h.Get("Auto-Submitted"))
	}
	if !strings.Contains(text, "Errors:\n- ") || !strings.Contains(text, "https://invocheck.test/acme/submit/") {
		t.Errorf("text without the errors or the submission link:\n%s", text)
	}
	_, text2, att2 := readMail(t, ms[1].data)
	if len(att2) != 0 || strings.Contains(text2, "attached") {
		t.Errorf("the check without an HTML report mailed with %d attachments:\n%s", len(att2), text2)
	}
	want := map[string]string{sent: store.AutoMailSent, textOnly: store.AutoMailSent, repeat: store.AutoMailRepeat,
		none: store.AutoMailNoAddress, ok: "", before: ""}
	for id, w := range want {
		if got, err := f.db.AutoMailOf(ctx, acme.ID, id); got != w || err != nil {
			t.Errorf("outcome of %s: %q %v, want %q", id, got, err, w)
		}
	}
	beta, _ := f.db.TenantBySlug(ctx, "beta")
	if got, _ := f.db.AutoMailOf(ctx, beta.ID, other); got != "" {
		t.Errorf("another tenant's check: %q", got)
	}
	if ls, _ := f.db.SubmitLinks(ctx, acme.ID); len(ls) != 2 {
		t.Errorf("%d submission links", len(ls))
	}

	// The check's page and the API tell it.
	if _, body = b.get("/acme/panel/jobs/" + sent); !strings.Contains(body, "Automatic mail to the seller: sent") || !strings.Contains(body, "<td>automatic</td>") {
		t.Errorf("job page without the automatic mail:\n%.4000s", body)
	}
	if _, body = b.get("/acme/panel/jobs/" + none); !strings.Contains(body, "the invoice gives no address of the seller") {
		t.Errorf("job page without the reason")
	}
	var list api.ReportMailListResponse
	if resp := f.apiDo(t, "GET", "acme", "/jobs/"+sent+"/mails", &list); resp.StatusCode != 200 || len(list.Mails) != 1 || list.Mails[0].SentBy != store.AutoMailActor {
		t.Errorf("mails %+v", list)
	}
	for id, w := range map[string]string{sent: store.AutoMailSent, none: store.AutoMailNoAddress, ok: ""} {
		var job api.JobResponse
		if resp := f.apiDo(t, "GET", "acme", "/jobs/"+id, &job); resp.StatusCode != 200 || job.AutoMail != w {
			t.Errorf("API job %s: auto_mail %q, want %q", id, job.AutoMail, w)
		}
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditReportMail, Limit: 10})
	if len(es) != 2 || es[0].Actor != store.AutoMailActor {
		t.Errorf("audit %+v", es)
	}

	// Once handled, a check is not mailed again.
	f.pn.AutoMails(ctx)
	if n := len(mb.all()); n != 2 {
		t.Fatalf("%d mails after a second sweep", n)
	}

	// A refused mail is tried again, three times in all.
	mb.down.Store(true)
	failing := f.checkHTML(t, "acme", "../../tests/scenarios/club-membership-fees/invalid-allowance-rate-ubl.xml", true)
	for i := 1; i <= 3; i++ {
		f.pn.AutoMails(ctx)
		got, _ := f.db.AutoMailOf(ctx, acme.ID, failing)
		if want := map[bool]string{true: store.AutoMailFailed, false: ""}[i == 3]; got != want {
			t.Fatalf("after attempt %d: %q, want %q", i, got, want)
		}
	}
	if _, body = b.get("/acme/panel/jobs/" + failing); !strings.Contains(body, "failed (three attempts)") {
		t.Errorf("job page without the failure")
	}

	// A sweep stopped (a shutdown) while it mails hands the check back,
	// though it was the last attempt (review CB3).
	stopped := f.checkHTML(t, "acme", "../../tests/scenarios/car-repair-fleet-deposit/invalid-allowance-rate-zero-ubl.xml", true)
	f.pn.AutoMails(ctx)
	f.pn.AutoMails(ctx)
	sctx, stop := context.WithCancel(ctx)
	stopFn := func() { stop() }
	mb.stop.Store(&stopFn)
	f.pn.AutoMails(sctx)
	mb.stop.Store(nil)
	if got, _ := f.db.AutoMailOf(ctx, acme.ID, stopped); got != "" {
		t.Fatalf("stopped on the last attempt: %q", got)
	}
	mb.down.Store(false)
	f.pn.AutoMails(ctx)
	if got, _ := f.db.AutoMailOf(ctx, acme.ID, stopped); got != store.AutoMailSent {
		t.Fatalf("after the stop: %q", got)
	}
	sentBefore := len(mb.all())

	// Turned off: nothing more.
	form.Del("auto_mail")
	resp, body = b.post("/acme/panel/settings", form)
	wantStatus(t, "auto mail off", resp, body, 200)
	if tn, _ := f.db.Tenant(ctx, acme.ID); tn.Settings.AutoMail != nil {
		t.Fatal("still on")
	}
	late := f.checkHTML(t, "acme", "../../tests/scenarios/car-repair-fleet-deposit/invalid-allowance-rate-zero-ubl.xml", true)
	f.pn.AutoMails(ctx)
	if got, _ := f.db.AutoMailOf(ctx, acme.ID, late); got != "" || len(mb.all()) != sentBefore {
		t.Fatalf("mailed while off: %q, %d mails", got, len(mb.all()))
	}
}

// The API reads and sets the automatic report mails: refused where it is
// not an address or an unknown field, the time they were turned on kept
// while they stay on, audited with the key, per tenant.
func TestAutoMailAPI(t *testing.T) {
	f := newPanelServerDeps(t, nil, true, nil, func(d *Deps) {
		db := d.Shares.(*store.DB)
		d.Notify, d.ReportMails = notify.New(notify.Options{DB: db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: 1, Security: "plain", From: "x@platform.test"}}), db
	})
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	var s api.AutoMailSetting
	if resp := f.apiJSON(t, "GET", "acme", "/auto-mail", "", &s); resp.StatusCode != 200 || s.Enabled || s.Since != nil {
		t.Fatalf("off: %d %+v", resp.StatusCode, s)
	}
	for _, bad := range []string{`{"enabled":true,"reply_to":"not an address"}`, `{"enabled":true,"to":"x@y.test"}`, `[]`} {
		if resp := f.apiJSON(t, "PUT", "acme", "/auto-mail", bad, nil); resp.StatusCode != 400 {
			t.Errorf("%s: %d", bad, resp.StatusCode)
		}
	}
	if resp := f.apiJSON(t, "PUT", "acme", "/auto-mail", `{"enabled":true,"submit_link":true,"reply_to":"AP@acme.test"}`, &s); resp.StatusCode != 200 ||
		!s.Enabled || !s.SubmitLink || s.ReplyTo != "ap@acme.test" || s.Since == nil {
		t.Fatalf("on: %d %+v", resp.StatusCode, s)
	}
	since := *s.Since
	f.clock.Advance(time.Hour)
	if resp := f.apiJSON(t, "PUT", "acme", "/auto-mail", `{"enabled":true}`, &s); resp.StatusCode != 200 || s.SubmitLink || s.ReplyTo != "" || !s.Since.Equal(since) {
		t.Fatalf("changed: %d %+v", resp.StatusCode, s)
	}
	tn, _ := f.db.Tenant(ctx, acme.ID)
	if a := tn.Settings.AutoMail; a == nil || a.Since != since.Unix() || a.SubmitLink {
		t.Fatalf("stored %+v", a)
	}
	if resp := f.apiJSON(t, "GET", "beta", "/auto-mail", "", &s); resp.StatusCode != 200 || s.Enabled {
		t.Fatalf("another tenant: %+v", s)
	}
	if resp := f.apiJSON(t, "PUT", "acme", "/auto-mail", `{"enabled":false}`, &s); resp.StatusCode != 200 || s.Enabled {
		t.Fatalf("off again: %+v", s)
	}
	if tn, _ := f.db.Tenant(ctx, acme.ID); tn.Settings.AutoMail != nil {
		t.Fatal("still on")
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSettings, Limit: 10})
	if len(es) != 3 || !strings.HasPrefix(es[0].Actor, "api key ") || es[0].Detail != "auto_mail=off" {
		t.Errorf("audit %+v", es)
	}
}
