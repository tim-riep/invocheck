// Package notify sends the tenants' e-mail notifications: a callback that
// failed for good, an API key about to expire, a mailbox of the e-mail
// ingestion that fails, the daily quota used up, a submission that could
// not be forwarded; and, if the owners want it, a summary of the past
// week's checks each Monday (digest.go), and to each user who wants it a
// reminder of its open checks each weekday (reminder.go). A sweep (one process
// under a lease) looks for these events per tenant, mails the new ones in
// one message to the tenant's owners (or the addresses the owners chose)
// by the platform's SMTP server and records them, so each is sent once.
package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	gomail "github.com/emersion/go-message/mail"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/tim-riep/invocheck/server/store"
)

// Lease is the leader lease of the sweep.
const Lease = "notify.sweep"

// Event kinds, the prefixes of the notice keys.
const (
	KindCallback = "callback"
	KindAPIKey   = "apikey"
	KindMail     = "mail"
	KindQuota    = "quota"
	KindForward  = "forward"
)

// callbackWindow is how far back a failed callback is still notified.
const callbackWindow = 7 * 24 * time.Hour

// SMTP is the platform's SMTP server.
type SMTP struct {
	Host     string
	Port     int
	Security string // tls, starttls, plain
	Username string
	Password string
	From     string
	// RootCAs verify the server (nil: the system's).
	RootCAs *x509.CertPool
}

// Options configure a Notifier.
type Options struct {
	DB         *store.DB
	Log        *slog.Logger
	SMTP       SMTP
	Interval   time.Duration
	KeyWarning time.Duration
	Timeout    time.Duration
	// PanelURL is the address of a tenant's panel with {tenant} for its
	// slug, for the links in the mails ("" none).
	PanelURL string
}

// Notifier sends the notifications.
type Notifier struct {
	o  Options
	wg sync.WaitGroup
}

// New returns a Notifier.
func New(o Options) *Notifier {
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Interval <= 0 {
		o.Interval = 15 * time.Minute
	}
	if o.KeyWarning <= 0 {
		o.KeyWarning = 7 * 24 * time.Hour
	}
	if o.Timeout <= 0 {
		o.Timeout = 30 * time.Second
	}
	return &Notifier{o: o}
}

// Start runs the sweep every interval until ctx ends; Wait waits for it.
func (n *Notifier) Start(ctx context.Context) {
	n.wg.Add(1)
	go func() {
		defer n.wg.Done()
		t := time.NewTicker(n.o.Interval)
		defer t.Stop()
		for {
			if lead, err := n.o.DB.Lead(ctx, Lease, 2*n.o.Interval+n.o.Timeout); err == nil && lead {
				n.Sweep(ctx)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// Wait waits for the sweep to stop.
func (n *Notifier) Wait() { n.wg.Wait() }

// Event is one thing to tell a tenant.
type Event struct {
	// Key identifies the event (its kind, then what and when).
	Key string
	// Kind is KindCallback, KindAPIKey, KindMail or KindQuota.
	Kind string
	// Text is a line on it, in the tenant's language.
	Text string
}

// Sweep notifies every enabled tenant of its new events.
func (n *Notifier) Sweep(ctx context.Context) {
	ts, err := n.o.DB.Tenants(ctx)
	if err != nil {
		n.o.Log.Error("notify: listing the tenants", "error", err.Error())
		return
	}
	for _, t := range ts {
		if ctx.Err() != nil {
			return
		}
		if !t.Enabled {
			continue
		}
		if err := n.Tenant(ctx, t); err != nil {
			n.o.Log.Warn("notify: a tenant's notification failed", "tenant", t.Slug, "error", err.Error())
		}
	}
}

// Tenant notifies one tenant of its new events: those not yet notified
// are mailed, notices of events that are over are removed.
func (n *Notifier) Tenant(ctx context.Context, t *store.Tenant) error {
	evs, err := n.Events(ctx, t)
	if err != nil {
		return err
	}
	sent, err := n.o.DB.Notices(ctx, t.ID)
	if err != nil {
		return err
	}
	current := map[string]bool{}
	var fresh []Event
	for _, e := range evs {
		current[e.Key] = true
		if !sent[e.Key] {
			fresh = append(fresh, e)
		}
	}
	// The weekly summary goes in its own mail; its notice is kept while
	// it is the current week's.
	derr := n.digest(ctx, t, sent, current)
	// Each user who wants it gets its own reminder of its open checks.
	derr = errors.Join(derr, n.reminders(ctx, t, sent, current))
	var over []string
	for k := range sent {
		if !current[k] {
			over = append(over, k)
		}
	}
	if err := n.o.DB.DropNotices(ctx, t.ID, over); err != nil {
		return err
	}
	if len(fresh) == 0 || t.Settings.Notify == store.NotifyOff {
		return derr
	}
	to, err := n.Recipients(ctx, t)
	if err != nil || len(to) == 0 {
		return errors.Join(derr, err)
	}
	msg, err := n.compose(t, to, fresh)
	if err != nil {
		return errors.Join(derr, err)
	}
	if err := n.send(ctx, to, msg); err != nil {
		return errors.Join(derr, err)
	}
	keys := make([]string, len(fresh))
	for i, e := range fresh {
		keys[i] = e.Key
	}
	n.o.Log.Info("notify: sent", "tenant", t.Slug, "events", len(fresh), "recipients", len(to))
	return errors.Join(derr, n.o.DB.AddNotices(context.WithoutCancel(ctx), t.ID, keys))
}

// Recipients are the addresses of the tenant's notifications.
func (n *Notifier) Recipients(ctx context.Context, t *store.Tenant) ([]string, error) {
	switch t.Settings.Notify {
	case store.NotifyOff:
		return nil, nil
	case store.NotifyAddresses:
		return t.Settings.NotifyTo, nil
	}
	us, err := n.o.DB.Users(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	var to []string
	for _, u := range us {
		if u.Enabled && u.Role == store.RoleOwner {
			to = append(to, u.Email)
		}
	}
	return to, nil
}

// Events are the tenant's current events, sorted by key.
func (n *Notifier) Events(ctx context.Context, t *store.Tenant) ([]Event, error) {
	de := t.Language == "de"
	pick := func(en, de2 string) string {
		if de {
			return de2
		}
		return en
	}
	now := n.o.DB.Now()
	var evs []Event
	ds, err := n.o.DB.Deliveries(ctx, t.ID, store.DeliveryFailed, 0, 200)
	if err != nil {
		return nil, err
	}
	for _, d := range ds {
		if d.DoneAt == nil || now.Sub(*d.DoneAt) > callbackWindow {
			continue
		}
		what, id := pick("check", "Prüfung")+" "+d.JobID, d.JobID
		if d.BatchID != "" {
			what, id = pick("batch", "Stapel")+" "+d.BatchID, d.BatchID
		} else if d.InputName != "" {
			what += " (" + d.InputName + ")"
		}
		last := d.LastError
		if d.LastStatus != 0 {
			last = "HTTP " + strconv.Itoa(d.LastStatus)
		}
		evs = append(evs, Event{
			Key:  fmt.Sprintf("%s:%s:%d", KindCallback, id, d.DoneAt.Unix()),
			Kind: KindCallback,
			Text: fmt.Sprintf(pick("The callback of %s failed for good after %d attempts (last: %s).",
				"Der Callback der %s ist nach %d Versuchen endgültig fehlgeschlagen (zuletzt: %s)."), what, d.Attempts, oneLine(last)),
		})
	}
	fs, err := n.o.DB.FailedSubmitForwards(ctx, t.ID, now.Add(-callbackWindow), 100)
	if err != nil {
		return nil, err
	}
	for _, f := range fs {
		evs = append(evs, Event{
			Key:  fmt.Sprintf("%s:%s", KindForward, f.JobID),
			Kind: KindForward,
			Text: fmt.Sprintf(pick("The invoice of check %s, submitted through the link %q, could not be forwarded to %s (last: %s).",
				"Die Rechnung der Prüfung %s, eingereicht über den Link %q, konnte nicht an %s weitergeleitet werden (zuletzt: %s)."),
				f.JobID, oneLine(f.LinkName), f.To, oneLine(f.Error)),
		})
	}
	ks, err := n.o.DB.APIKeys(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	for _, k := range ks {
		if k.RevokedAt != nil || k.ExpiresAt == nil || !k.ExpiresAt.After(now) || k.ExpiresAt.Sub(now) > n.o.KeyWarning {
			continue
		}
		evs = append(evs, Event{
			Key:  fmt.Sprintf("%s:%d:%d", KindAPIKey, k.ID, k.ExpiresAt.Unix()),
			Kind: KindAPIKey,
			Text: fmt.Sprintf(pick("The API key %q (…%s) expires on %s UTC.", "Der API-Schlüssel %q (…%s) läuft am %s UTC ab."),
				k.Name, k.Hint, k.ExpiresAt.UTC().Format("2006-01-02 15:04")),
		})
	}
	a, err := n.o.DB.MailAccount(ctx, t.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if a != nil && a.Enabled && a.LastError != "" {
		// One event while the mailbox fails, whatever the error says: the
		// text changes from poll to poll (a client port, a server's
		// message), and each change would mail again (review BW2).
		evs = append(evs, Event{
			Key:  KindMail + ":failing",
			Kind: KindMail,
			Text: fmt.Sprintf(pick("The e-mail ingestion cannot fetch the mails of %s: %s",
				"Der E-Mail-Eingang kann die Mails von %s nicht abholen: %s"), a.Username, oneLine(a.LastError)),
		})
	}
	if q := t.Settings.Limits.DailyQuota; q > 0 {
		c, err := n.o.DB.DailyChecks(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		if c >= q {
			evs = append(evs, Event{
				Key:  KindQuota + ":" + store.Day(now),
				Kind: KindQuota,
				Text: fmt.Sprintf(pick("The daily quota of %d checks is used up; further checks are refused until midnight UTC.",
					"Das Tageskontingent von %d Prüfungen ist aufgebraucht; weitere Prüfungen werden bis Mitternacht UTC abgewiesen."), q),
			})
		}
	}
	sort.Slice(evs, func(i, j int) bool { return evs[i].Key < evs[j].Key })
	return evs, nil
}

// oneLine is s on one line, at most 300 characters.
func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300]) + "…"
	}
	return s
}

// Body is the text of the mail of the events.
func (n *Notifier) Body(t *store.Tenant, evs []Event) string {
	de := t.Language == "de"
	var b strings.Builder
	name := t.Name
	if name == "" {
		name = t.Slug
	}
	if de {
		fmt.Fprintf(&b, "Neues bei invocheck für %s:\n\n", name)
	} else {
		fmt.Fprintf(&b, "News from invocheck for %s:\n\n", name)
	}
	for _, e := range evs {
		b.WriteString("- " + e.Text + "\n")
	}
	if link := n.panelLink(t, evs); link != "" {
		b.WriteString("\n" + link + "\n")
	}
	if de {
		b.WriteString("\nJedes Ereignis wird einmal gemeldet. Wer diese Mails erhält, legen die Inhaber im Panel unter „Einstellungen“ fest.\n")
	} else {
		b.WriteString("\nEach event is notified once. The owners choose who gets these mails in the panel, under Settings.\n")
	}
	return b.String()
}

// panelLink is a link to the tenant's panel page of the events, the
// overview if they are of several kinds.
func (n *Notifier) panelLink(t *store.Tenant, evs []Event) string {
	if n.o.PanelURL == "" || len(evs) == 0 {
		return ""
	}
	page := ""
	kind := evs[0].Kind
	for _, e := range evs {
		if e.Kind != kind {
			kind = ""
		}
	}
	switch kind {
	case KindCallback:
		page = "callbacks?state=failed"
	case KindAPIKey:
		page = "keys"
	case KindMail:
		page = "mail"
	case KindForward:
		page = "jobs?origin=link"
	}
	return strings.TrimRight(strings.ReplaceAll(n.o.PanelURL, "{tenant}", t.Slug), "/") + "/" + page
}

// compose builds the mail.
func (n *Notifier) compose(t *store.Tenant, to []string, evs []Event) ([]byte, error) {
	var h gomail.Header
	h.SetDate(n.o.DB.Now())
	h.SetAddressList("From", []*gomail.Address{{Name: "invocheck", Address: n.o.SMTP.From}})
	var as []*gomail.Address
	for _, a := range to {
		as = append(as, &gomail.Address{Address: a})
	}
	h.SetAddressList("To", as)
	subject := fmt.Sprintf("invocheck: %d new event(s) of %s", len(evs), t.Slug)
	if t.Language == "de" {
		subject = fmt.Sprintf("invocheck: %d neue(s) Ereignis(se) von %s", len(evs), t.Slug)
	}
	h.SetSubject(subject)
	h.Set("Auto-Submitted", "auto-generated")
	if err := h.GenerateMessageID(); err != nil {
		return nil, err
	}
	h.SetContentType("text/plain", map[string]string{"charset": "utf-8"})
	var b bytes.Buffer
	w, err := gomail.CreateSingleInlineWriter(&b, h)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write([]byte(n.Body(t, evs))); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Test sends a test mail to the addresses.
func (n *Notifier) Test(ctx context.Context, to []string) error {
	var h gomail.Header
	h.SetDate(n.o.DB.Now())
	h.SetAddressList("From", []*gomail.Address{{Name: "invocheck", Address: n.o.SMTP.From}})
	var as []*gomail.Address
	for _, a := range to {
		as = append(as, &gomail.Address{Address: a})
	}
	h.SetAddressList("To", as)
	h.SetSubject("invocheck: test")
	h.Set("Auto-Submitted", "auto-generated")
	if err := h.GenerateMessageID(); err != nil {
		return err
	}
	h.SetContentType("text/plain", map[string]string{"charset": "utf-8"})
	var b bytes.Buffer
	w, err := gomail.CreateSingleInlineWriter(&b, h)
	if err != nil {
		return err
	}
	w.Write([]byte("The notifications of invocheck reach this address.\nDie Benachrichtigungen von invocheck erreichen diese Adresse.\n"))
	if err := w.Close(); err != nil {
		return err
	}
	return n.send(ctx, to, b.Bytes())
}

// send sends msg to the recipients by the SMTP server.
func (n *Notifier) send(ctx context.Context, to []string, msg []byte) error {
	ctx, cancel := context.WithTimeout(ctx, n.o.Timeout)
	defer cancel()
	s := n.o.SMTP
	d := net.Dialer{Timeout: n.o.Timeout}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(s.Host, strconv.Itoa(s.Port)))
	if err != nil {
		return fmt.Errorf("connecting to the SMTP server: %w", err)
	}
	conn.SetDeadline(time.Now().Add(n.o.Timeout))
	tc := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12, RootCAs: s.RootCAs}
	var cl *smtp.Client
	switch s.Security {
	case "tls":
		cl = smtp.NewClient(tls.Client(conn, tc))
	case "plain":
		cl = smtp.NewClient(conn)
	default:
		if cl, err = smtp.NewClientStartTLS(conn, tc); err != nil {
			conn.Close()
			return fmt.Errorf("SMTP STARTTLS: %w", err)
		}
	}
	defer cl.Close()
	if ok, _ := cl.Extension("AUTH"); s.Username != "" && ok {
		if err := cl.Auth(sasl.NewPlainClient("", s.Username, s.Password)); err != nil {
			return fmt.Errorf("SMTP login: %w", err)
		}
	}
	if err := cl.SendMail(s.From, to, bytes.NewReader(msg)); err != nil {
		return fmt.Errorf("SMTP: %w", err)
	}
	return cl.Quit()
}
