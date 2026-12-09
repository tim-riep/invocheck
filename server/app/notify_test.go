package app

import (
	"context"
	"io"
	"net"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/emersion/go-smtp"

	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
)

// relay is an SMTP server without AUTH that keeps the recipients of
// each mail.
type relay struct {
	mu  sync.Mutex
	rcp [][]string
}

func (r *relay) NewSession(*smtp.Conn) (smtp.Session, error) { return &relaySession{r: r}, nil }

func (r *relay) mails() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][]string(nil), r.rcp...)
}

type relaySession struct {
	r  *relay
	to []string
}

func (s *relaySession) Mail(string, *smtp.MailOptions) error { return nil }
func (s *relaySession) Rcpt(to string, _ *smtp.RcptOptions) error {
	s.to = append(s.to, to)
	return nil
}
func (s *relaySession) Data(r io.Reader) error {
	io.Copy(io.Discard, r)
	s.r.mu.Lock()
	s.r.rcp = append(s.r.rcp, s.to)
	s.r.mu.Unlock()
	s.to = nil
	return nil
}
func (s *relaySession) Reset()        {}
func (s *relaySession) Logout() error { return nil }

// The owners choose who gets the notifications on the settings page and
// send a test mail there; bad addresses are refused, members cannot.
func TestPanelNotifySettings(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	b := f.browser(t)
	b.login("acme", "owner@acme.test")

	// Without notifications on the server: a note, no test button.
	_, body := b.get("/acme/panel/settings")
	if !strings.Contains(body, "notify.smtp_host") || strings.Contains(body, "notify-test") {
		t.Fatal("settings without notifications")
	}

	rl := &relay{}
	srv := smtp.NewServer(rl)
	srv.Domain = "localhost"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	f.pn.SetNotify(notify.New(notify.Options{DB: f.db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port,
		Security: "plain", From: "invocheck@platform.test"}}))

	_, body = b.get("/acme/panel/settings")
	if !strings.Contains(body, "notify-test") {
		t.Fatal("no test button")
	}
	resp, body := b.post("/acme/panel/settings/notify-test", nil)
	wantStatus(t, "test to the owners", resp, body, 200)
	if m := rl.mails(); len(m) != 1 || strings.Join(m[0], ",") != "owner@acme.test" {
		t.Fatalf("test mail to %v", m)
	}

	b.get("/acme/panel/settings")
	for _, bad := range []string{"", "not-an-address", "a@x.test, b", "1@x.test,2@x.test,3@x.test,4@x.test,5@x.test,6@x.test,7@x.test,8@x.test,9@x.test,10@x.test,11@x.test"} {
		resp, body = b.post("/acme/panel/settings", url.Values{"language": {"en"}, "notify": {"addresses"}, "notify_to": {bad}})
		wantStatus(t, "bad addresses "+bad, resp, body, 400)
	}
	resp, body = b.post("/acme/panel/settings", url.Values{"language": {"en"}, "notify": {"bogus"}})
	wantStatus(t, "bad mode", resp, body, 400)
	resp, body = b.post("/acme/panel/settings", url.Values{"language": {"en"}, "notify": {"addresses"}, "notify_to": {"Ops@Acme.test; it@acme.test ops@acme.test"}})
	wantStatus(t, "addresses", resp, body, 200)
	tn, _ := f.db.Tenant(ctx, acme.ID)
	if tn.Settings.Notify != store.NotifyAddresses || strings.Join(tn.Settings.NotifyTo, ",") != "ops@acme.test,it@acme.test" {
		t.Fatalf("settings %+v", tn.Settings)
	}
	if !strings.Contains(body, `value="ops@acme.test, it@acme.test"`) {
		t.Error("addresses not shown")
	}
	resp, body = b.post("/acme/panel/settings/notify-test", nil)
	wantStatus(t, "test to the addresses", resp, body, 200)
	if m := rl.mails(); len(m) != 2 || strings.Join(m[1], ",") != "ops@acme.test,it@acme.test" {
		t.Fatalf("test mail to %v", m)
	}
	resp, body = b.post("/acme/panel/settings", url.Values{"language": {"en"}, "notify": {"off"}})
	wantStatus(t, "off", resp, body, 200)
	resp, body = b.post("/acme/panel/settings/notify-test", nil)
	wantStatus(t, "test with notifications off", resp, body, 409)
	if tn, _ = f.db.Tenant(ctx, acme.ID); tn.Settings.Notify != store.NotifyOff || tn.Settings.NotifyTo != nil {
		t.Fatalf("settings off %+v", tn.Settings)
	}
	// Test mails are bounded per tenant (review BW3): a third one, then
	// no more.
	resp, body = b.post("/acme/panel/settings", url.Values{"language": {"en"}, "notify": {""}})
	wantStatus(t, "owners again", resp, body, 200)
	resp, body = b.post("/acme/panel/settings/notify-test", nil)
	wantStatus(t, "third test", resp, body, 200)
	resp, body = b.post("/acme/panel/settings/notify-test", nil)
	wantStatus(t, "fourth test", resp, body, 429)
	if m := rl.mails(); len(m) != 3 {
		t.Fatalf("test mails: %d", len(m))
	}
	resp, body = b.post("/acme/panel/settings", url.Values{"language": {"en"}, "notify": {"off"}})
	wantStatus(t, "off again", resp, body, 200)
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSettings, Limit: 5})
	if len(es) == 0 || !strings.Contains(es[0].Detail, "notify=off") {
		t.Errorf("audit %+v", es)
	}

	m := f.browser(t)
	m.login("acme", "member@acme.test")
	if resp, _ := m.post("/acme/panel/settings/notify-test", nil); resp.StatusCode != 403 && resp.StatusCode != 404 {
		t.Errorf("member's test mail: %s", resp.Status)
	}
}

// The owners turn the weekly summary on and off on the settings page,
// with an audit entry, and send last week's summary at once.
func TestPanelDigestSettings(t *testing.T) {
	f := newPanelServer(t, nil, true)
	ctx := context.Background()
	acme, _ := f.db.TenantBySlug(ctx, "acme")
	rl := &relay{}
	srv := smtp.NewServer(rl)
	srv.Domain = "localhost"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	f.pn.SetNotify(notify.New(notify.Options{DB: f.db, SMTP: notify.SMTP{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port,
		Security: "plain", From: "invocheck@platform.test"}}))
	b := f.browser(t)
	b.login("acme", "owner@acme.test")

	_, body := b.get("/acme/panel/settings")
	if !strings.Contains(body, `name="digest"`) || strings.Contains(body, `name="digest" checked`) || !strings.Contains(body, `value="digest"`) {
		t.Fatal("settings without the summary's box and button")
	}
	resp, body := b.post("/acme/panel/settings", url.Values{"language": {"en"}, "notify": {""}, "digest": {"on"}})
	wantStatus(t, "digest on", resp, body, 200)
	if tn, _ := f.db.Tenant(ctx, acme.ID); !tn.Settings.Digest {
		t.Fatal("digest not on")
	}
	if !strings.Contains(body, `name="digest" checked`) {
		t.Error("box not checked")
	}
	es, _ := f.db.AuditEvents(ctx, store.AuditFilter{Tenant: acme.ID, Action: store.AuditSettings, Limit: 1})
	if len(es) == 0 || !strings.Contains(es[0].Detail, "digest=true") {
		t.Errorf("audit %+v", es)
	}
	resp, body = b.post("/acme/panel/settings/notify-test", url.Values{"what": {"digest"}})
	wantStatus(t, "summary now", resp, body, 200)
	if !strings.Contains(body, "Last week&#39;s summary was sent to owner@acme.test.") {
		t.Errorf("no flash:\n%s", body)
	}
	if m := rl.mails(); len(m) != 1 || strings.Join(m[0], ",") != "owner@acme.test" {
		t.Fatalf("summary to %v", m)
	}
	resp, body = b.post("/acme/panel/settings", url.Values{"language": {"en"}, "notify": {""}})
	wantStatus(t, "digest off", resp, body, 200)
	if tn, _ := f.db.Tenant(ctx, acme.ID); tn.Settings.Digest {
		t.Fatal("digest still on")
	}
}
