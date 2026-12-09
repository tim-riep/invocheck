package notify

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	gomail "github.com/emersion/go-message/mail"

	"github.com/tim-riep/invocheck/server/store"
)

// KindDigest is the prefix of the notice key of a weekly summary.
const KindDigest = "digest"

// DigestHour is the hour (UTC) of Monday from which the summary of the
// week before is sent.
const DigestHour = 6

// digestTop is the most sellers and rules a summary names.
const digestTop = 5

// Digest is the weekly summary of a tenant's checks.
type Digest struct {
	// Week is the ISO week, From its Monday and To the Monday after.
	Week     string
	From, To time.Time
	// Tally is what the checks that finished in the week came to;
	// Before is the number of those of the week before.
	Tally  *store.Tally
	Before int
}

// Empty says nothing was checked in the week.
func (g *Digest) Empty() bool { return g.Tally.Jobs == 0 }

// digestWeek is the start of the week a summary sent at now is of: the
// week before now's week.
func digestWeek(now time.Time) time.Time { return store.WeekStart(now).AddDate(0, 0, -7) }

// digestDue says the summary of the week before is due at now.
func digestDue(now time.Time) bool {
	return !now.UTC().Before(store.WeekStart(now).Add(DigestHour * time.Hour))
}

// digestKey is the notice key of the summary of the week starting at
// from.
func digestKey(from time.Time) string { return KindDigest + ":" + store.Week(from) }

// LastDigest builds the tenant's summary of the week before now's week.
func (n *Notifier) LastDigest(ctx context.Context, t *store.Tenant) (*Digest, error) {
	from := digestWeek(n.o.DB.Now())
	g := &Digest{Week: store.Week(from), From: from, To: from.AddDate(0, 0, 7)}
	var err error
	if g.Tally, err = n.o.DB.WeeklyTally(ctx, t.ID, g.Week, digestTop); err != nil {
		return nil, err
	}
	before, err := n.o.DB.WeeklyTally(ctx, t.ID, store.Week(from.AddDate(0, 0, -7)), 1)
	if err != nil {
		return nil, err
	}
	g.Before = before.Jobs
	return g, nil
}

// digest sends the tenant's weekly summary when it is due and not sent
// yet; sent are the notice keys sent, current collects the keys to keep.
func (n *Notifier) digest(ctx context.Context, t *store.Tenant, sent, current map[string]bool) error {
	if !t.Settings.Digest || t.Settings.Notify == store.NotifyOff {
		return nil
	}
	now := n.o.DB.Now()
	key := digestKey(digestWeek(now))
	current[key] = true
	if sent[key] || !digestDue(now) {
		return nil
	}
	g, err := n.LastDigest(ctx, t)
	if err != nil {
		return err
	}
	if !g.Empty() {
		to, err := n.Recipients(ctx, t)
		if err != nil {
			return err
		}
		if len(to) == 0 {
			return nil
		}
		if err := n.SendDigest(ctx, t, to, g); err != nil {
			return err
		}
		n.o.Log.Info("notify: weekly summary sent", "tenant", t.Slug, "week", g.Week, "recipients", len(to))
	}
	return n.o.DB.AddNotices(context.WithoutCancel(ctx), t.ID, []string{key})
}

// SendDigest mails the summary g to the addresses.
func (n *Notifier) SendDigest(ctx context.Context, t *store.Tenant, to []string, g *Digest) error {
	var h gomail.Header
	h.SetDate(n.o.DB.Now())
	h.SetAddressList("From", []*gomail.Address{{Name: "invocheck", Address: n.o.SMTP.From}})
	var as []*gomail.Address
	for _, a := range to {
		as = append(as, &gomail.Address{Address: a})
	}
	h.SetAddressList("To", as)
	subject := fmt.Sprintf("invocheck: summary of %s, week %s", t.Slug, g.Week)
	if t.Language == "de" {
		subject = fmt.Sprintf("invocheck: Wochenbericht von %s, Woche %s", t.Slug, g.Week)
	}
	h.SetSubject(subject)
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
	if _, err := w.Write([]byte(n.DigestBody(t, g))); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return n.send(ctx, to, b.Bytes())
}

// verdictNames are the verdicts as the summary names them.
var verdictNames = map[string][2]string{
	"valid":           {"valid", "gültig"},
	"invalid":         {"invalid", "ungültig"},
	"reject":          {"rejected", "abgewiesen"},
	"unchecked":       {"not checked", "nicht geprüft"},
	store.TallyFailed: {"failed", "fehlgeschlagen"},
	"unknown":         {"unknown", "unbekannt"},
}

// channelNames are the channels as the summary names them.
var channelNames = map[string][2]string{
	store.ModePoll:     {"asynchronous API", "asynchrone API"},
	store.ModeCallback: {"API with callback", "API mit Callback"},
	store.ModeSync:     {"synchronous (API and panel)", "synchron (API und Panel)"},
	store.OriginMail:   {"e-mail", "E-Mail"},
	store.OriginLink:   {"submission links", "Einreichungs-Links"},
	"batch":            {"batches", "Stapel"},
}

// DigestBody is the text of the summary g.
func (n *Notifier) DigestBody(t *store.Tenant, g *Digest) string {
	de := t.Language == "de"
	pick := func(en, de2 string) string {
		if de {
			return de2
		}
		return en
	}
	name := func(m map[string][2]string, k string) string {
		if v, ok := m[k]; ok {
			return pick(v[0], v[1])
		}
		return k
	}
	tn := t.Name
	if tn == "" {
		tn = t.Slug
	}
	var b strings.Builder
	last := g.To.AddDate(0, 0, -1)
	fmt.Fprintf(&b, pick("Weekly summary of invocheck for %s, week %s (%s to %s, UTC).\n\n",
		"Wochenbericht von invocheck für %s, Woche %s (%s bis %s, UTC).\n\n"),
		tn, g.Week, g.From.Format(time.DateOnly), last.Format(time.DateOnly))
	tl := g.Tally
	fmt.Fprintf(&b, pick("Checks: %d (the week before: %d)\n", "Prüfungen: %d (Woche davor: %d)\n"), tl.Jobs, g.Before)
	if tl.Jobs > 0 {
		var parts []string
		problems := 0
		for _, v := range tl.Verdicts {
			parts = append(parts, fmt.Sprintf("%s %d", name(verdictNames, v.Name), v.Checks))
			problems += v.Problems
		}
		fmt.Fprintf(&b, "  %s\n", strings.Join(parts, ", "))
		parts = parts[:0]
		for _, c := range tl.Channels {
			parts = append(parts, fmt.Sprintf("%s %d", name(channelNames, c.Name), c.Checks))
		}
		fmt.Fprintf(&b, pick("  by channel: %s\n", "  nach Kanal: %s\n"), strings.Join(parts, ", "))
		fmt.Fprintf(&b, pick("  invalid or rejected: %d (%d %%)\n", "  ungültig oder abgewiesen: %d (%d %%)\n"), problems, problems*100/tl.Jobs)
	}
	if len(tl.Sellers) > 0 && tl.Sellers[0].Problems > 0 {
		b.WriteString(pick("\nSellers with the most invalid or rejected invoices:\n", "\nVerkäufer mit den meisten ungültigen oder abgewiesenen Rechnungen:\n"))
		for _, s := range tl.Sellers {
			if s.Problems == 0 {
				break
			}
			fmt.Fprintf(&b, pick("- %s: %d of %d\n", "- %s: %d von %d\n"), oneLine(s.Name), s.Problems, s.Checks)
		}
		fmt.Fprintf(&b, pick("(%d sellers in all)\n", "(%d Verkäufer insgesamt)\n"), tl.SellerCount)
	}
	if len(tl.Rules) > 0 {
		b.WriteString(pick("\nRules broken most often:\n", "\nAm häufigsten verletzte Regeln:\n"))
		for _, r := range tl.Rules {
			fmt.Fprintf(&b, pick("- %s: %d checks\n", "- %s: %d Prüfungen\n"), r.Name, r.Checks)
		}
	}
	if n.o.PanelURL != "" {
		base := strings.TrimRight(strings.ReplaceAll(n.o.PanelURL, "{tenant}", t.Slug), "/")
		fmt.Fprintf(&b, pick("\nSellers: %s/sellers\nStatistics: %s/stats\n", "\nVerkäufer: %s/sellers\nStatistik: %s/stats\n"), base, base)
	}
	b.WriteString(pick("\nThis summary comes each Monday to the recipients of the notifications; the owners turn it off in the panel, under Settings.\n",
		"\nDieser Bericht kommt jeden Montag an die Empfänger der Benachrichtigungen; die Inhaber schalten ihn im Panel unter „Einstellungen“ ab.\n"))
	return b.String()
}
