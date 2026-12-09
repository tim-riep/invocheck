// Package mail is the e-mail ingestion of the tenants: a tenant's IMAP
// mailbox is polled, the invoices attached to its mails (XML and PDF)
// are checked as jobs, the mails are moved to a folder of their own, and
// the sender or a fixed address is answered by SMTP with the results and
// the HTML reports once every job of a mail has ended; the valid
// invoices (or all) can be forwarded to an address of the tenant then
// as well. One process polls
// (the leader lease "mail"); a mail is recorded under a hash of its
// Message-ID (or of its content), so a mail that could not be moved is
// not checked twice.
package mail

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/tim-riep/invocheck/server/callback"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/limits"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

// Lease is the leader lease of the poller.
const Lease = "mail.poll"

// Options configure a Poller.
type Options struct {
	DB     *store.DB
	Jobs   *jobs.Manager
	Limits *limits.Guard // nil: no daily quota
	Keys   *seal.Keys    // nil: secrets in the clear
	Log    *slog.Logger
	// Policy are the addresses the mail servers may have (as a
	// callback's), Resolver resolves their names (nil: net.DefaultResolver).
	Policy   callback.Policy
	Resolver callback.Resolver
	// AllowInsecure allows connections without TLS.
	AllowInsecure bool
	// RootCAs, if set, are the CAs the servers' certificates are checked
	// against (tests).
	RootCAs *x509.CertPool
	// HTTPClient fetches OAuth2 tokens (nil: a client that dials only
	// addresses the Policy allows, through no proxy and without
	// following redirects: the token URL is the tenant's).
	HTTPClient *http.Client
	// OAuth are the operator's OAuth2 providers (mail.oauth) tenants
	// connect mailboxes of in the panel; OAuthClient reaches them (nil:
	// a client of the environment, its proxy included).
	OAuth       []*Provider
	OAuthClient *http.Client
	// Tick is how often due accounts are looked for (default 15s);
	// Timeout bounds a connection (default 60s).
	Tick, Timeout time.Duration
	// MaxMessage is the largest mail taken (default 25 MiB), MaxFiles
	// the most invoices of a mail (default 20), MaxMails the most mails
	// of a poll (default 50).
	MaxMessage int64
	MaxFiles   int
	MaxMails   int
	// MinInterval is the shortest poll interval of an account (default
	// 1 minute).
	MinInterval time.Duration
}

// Poller polls the tenants' mailboxes.
type Poller struct {
	o    Options
	wake chan struct{}
	wg   sync.WaitGroup
}

// New returns a Poller.
func New(o Options) *Poller {
	if o.Tick <= 0 {
		o.Tick = 15 * time.Second
	}
	if o.Timeout <= 0 {
		o.Timeout = 60 * time.Second
	}
	if o.MaxMessage <= 0 {
		o.MaxMessage = 25 << 20
	}
	if o.MaxFiles <= 0 {
		o.MaxFiles = 20
	}
	if o.MaxMails <= 0 {
		o.MaxMails = 50
	}
	if o.MinInterval <= 0 {
		o.MinInterval = time.Minute
	}
	if o.Resolver == nil {
		o.Resolver = netResolver{}
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	p := &Poller{o: o, wake: make(chan struct{}, 1)}
	if p.o.HTTPClient == nil {
		p.o.HTTPClient = p.tokenClient()
	}
	if p.o.OAuthClient == nil {
		p.o.OAuthClient = defaultOAuthClient(p.o.Timeout)
	}
	return p
}

// MinInterval is the shortest poll interval of an account.
func (p *Poller) MinInterval() time.Duration { return p.o.MinInterval }

// Start runs the poller until ctx ends; Wait waits for it.
func (p *Poller) Start(ctx context.Context) {
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		t := time.NewTicker(p.o.Tick)
		defer t.Stop()
		for {
			if lead, err := p.o.DB.Lead(ctx, Lease, 4*p.o.Tick+p.o.Timeout); err == nil && lead {
				p.RunOnce(ctx)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			case <-p.wake:
			}
		}
	}()
}

// Wait waits for the poller to stop.
func (p *Poller) Wait() { p.wg.Wait() }

// Wake makes the poller look for due accounts now.
func (p *Poller) Wake() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// RunOnce polls the due accounts and sends the replies that are ready.
func (p *Poller) RunOnce(ctx context.Context) {
	as, err := p.o.DB.DueMailAccounts(ctx)
	if err != nil {
		p.o.Log.Error("mail: listing the due accounts", "error", err.Error())
	}
	for _, a := range as {
		if ctx.Err() != nil {
			return
		}
		n, err := p.Poll(ctx, a)
		errText := ""
		if err != nil {
			errText = err.Error()
			p.o.Log.Warn("mail: poll failed", "tenant", a.TenantSlug, "error", errText)
		} else if n > 0 {
			p.o.Log.Info("mail: mails taken", "tenant", a.TenantSlug, "mails", n)
		}
		next := p.o.DB.Now().Add(max(a.Interval, p.o.MinInterval))
		if err := p.o.DB.MailPolled(context.WithoutCancel(ctx), a.TenantID, errText, next); err != nil {
			p.o.Log.Error("mail: recording a poll", "tenant", a.TenantSlug, "error", err.Error())
		}
	}
	p.Replies(ctx)
	p.Forwards(ctx)
	if _, err := p.o.DB.DeleteExpiredMailMessages(ctx); err != nil {
		p.o.Log.Error("mail: removing expired mails", "error", err.Error())
	}
}

// open returns the opened secrets of an account.
func (p *Poller) open(ctx context.Context, a *store.MailAccount) (creds, error) {
	var c creds
	var err error
	if c.secret, err = seal.OpenSecret(ctx, p.o.Keys, a.TenantID, SecretName, a.Secret); err != nil {
		return c, fmt.Errorf("opening the mailbox secret: %w", err)
	}
	if c.clientSecret, err = seal.OpenSecret(ctx, p.o.Keys, a.TenantID, ClientSecretName, a.ClientSecret); err != nil {
		return c, fmt.Errorf("opening the OAuth2 client secret: %w", err)
	}
	if c.smtpSecret, err = seal.OpenSecret(ctx, p.o.Keys, a.TenantID, SMTPSecretName, a.SMTPSecret); err != nil {
		return c, fmt.Errorf("opening the SMTP secret: %w", err)
	}
	return c, nil
}

// Object keys the secrets are sealed under.
const (
	SecretName       = "mail/secret"
	ClientSecretName = "mail/client_secret"
	SMTPSecretName   = "mail/smtp_secret"
)

// errStop ends a poll early without an error: the queue or the daily
// quota has no room for the next mail, which stays in the mailbox.
var errStop = errors.New("stop")

// Poll takes the new mails of the account's folder and returns how many
// it took.
func (p *Poller) Poll(ctx context.Context, a *store.MailAccount) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*p.o.Timeout)
	defer cancel()
	c, err := p.open(ctx, a)
	if err != nil {
		return 0, err
	}
	cl, err := p.openIMAP(ctx, a, c)
	if err != nil {
		return 0, err
	}
	defer cl.Close()
	defer cl.Logout()
	if _, err := cl.Select(a.Folder, nil).Wait(); err != nil {
		return 0, fmt.Errorf("selecting %q: %w", a.Folder, err)
	}
	done := doneFolder(a)
	// The folder of the done mails may exist; an error to create it is
	// the move's to report.
	cl.Create(done, nil).Wait()
	sd, err := cl.UIDSearch(&imap.SearchCriteria{}, nil).Wait()
	if err != nil {
		return 0, fmt.Errorf("searching %q: %w", a.Folder, err)
	}
	uids := sd.AllUIDs()
	if len(uids) > p.o.MaxMails {
		uids = uids[:p.o.MaxMails]
	}
	taken := 0
	for _, uid := range uids {
		set := imap.UIDSetNum(uid)
		section := &imap.FetchItemBodySection{Peek: true}
		msgs, err := cl.Fetch(set, &imap.FetchOptions{UID: true, RFC822Size: true}).Collect()
		if err != nil {
			return taken, fmt.Errorf("fetching mail %d: %w", uid, err)
		}
		if len(msgs) == 0 {
			continue
		}
		var raw []byte
		if msgs[0].RFC822Size <= p.o.MaxMessage {
			raw, err = fetchBody(cl, set, section, p.o.MaxMessage)
			if err != nil {
				return taken, fmt.Errorf("fetching mail %d: %w", uid, err)
			}
			if raw == nil {
				continue
			}
		}
		err = p.take(ctx, a, raw, msgs[0].RFC822Size)
		if errors.Is(err, errStop) {
			break
		}
		if err != nil {
			return taken, err
		}
		taken++
		if _, err := cl.Move(set, done).Wait(); err != nil {
			return taken, fmt.Errorf("moving mail %d to %q: %w", uid, done, err)
		}
	}
	return taken, nil
}

// fetchBody fetches the mail set (one UID) and reads its body, nil if
// the server sends none. It reads the body as it arrives and refuses one
// larger than max, whatever size the server said the mail has before:
// Collect would hold all a server sends in memory (review BV3).
func fetchBody(cl *imapclient.Client, set imap.UIDSet, section *imap.FetchItemBodySection, max int64) ([]byte, error) {
	cmd := cl.Fetch(set, &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{section}})
	var raw []byte
	var rerr error
	for msg := cmd.Next(); msg != nil && raw == nil && rerr == nil; msg = cmd.Next() {
		for item := msg.Next(); item != nil; item = msg.Next() {
			b, ok := item.(imapclient.FetchItemDataBodySection)
			if !ok || b.Literal == nil {
				continue
			}
			if b.Literal.Size() > max {
				rerr = fmt.Errorf("the server sends %d bytes for a mail of at most %d", b.Literal.Size(), max)
				break
			}
			raw, rerr = io.ReadAll(io.LimitReader(b.Literal, max+1))
			if rerr == nil && int64(len(raw)) > max {
				raw, rerr = nil, fmt.Errorf("the server sends more than %d bytes for a mail", max)
			}
			break
		}
	}
	if rerr != nil {
		// The rest of a large literal is not read: the connection ends.
		cl.Close()
		return nil, rerr
	}
	if err := cmd.Close(); err != nil {
		return nil, err
	}
	return raw, nil
}

// doneFolder is where the account's taken mails go.
func doneFolder(a *store.MailAccount) string {
	if a.DoneFolder != "" {
		return a.DoneFolder
	}
	return DefaultDoneFolder
}

// DefaultDoneFolder is the folder of the taken mails if none is set.
const DefaultDoneFolder = "invocheck-done"

// take checks the invoices of one mail (raw; nil if it is larger than
// MaxMessage, of size bytes) and records it. A mail recorded before
// (taken, but not moved) is not checked again.
func (p *Poller) take(ctx context.Context, a *store.MailAccount, raw []byte, size int64) error {
	var m *parsed
	if raw == nil {
		m = &parsed{skipped: []string{fmt.Sprintf("the mail is larger than %d bytes (%d)", p.o.MaxMessage, size)}}
	} else {
		m = parse(raw, p.o.MaxFiles)
	}
	key := m.messageID
	if key == "" {
		key = string(raw)
	}
	sum := sha256.Sum256([]byte(key))
	hash := hex.EncodeToString(sum[:])
	if seen, err := p.o.DB.HasMailMessage(ctx, a.TenantID, hash); err != nil || seen {
		return err
	}
	// Room for all invoices of the mail, or the mail waits.
	accepted := p.o.DB.Now()
	var counted int
	refund := func() {
		for range counted {
			p.o.Limits.RefundJob(ctx, a.TenantID, accepted)
		}
	}
	for range m.files {
		ok, _, err := p.o.Limits.TakeDaily(ctx, a.TenantID, accepted)
		if err != nil || !ok {
			refund()
			if err != nil {
				return err
			}
			p.o.Log.Info("mail: the daily quota is used up; mails wait", "tenant", a.TenantSlug)
			return errStop
		}
		counted++
	}
	if len(m.files) > 0 {
		if err := p.o.Jobs.Room(a.TenantID); err != nil {
			refund()
			p.o.Log.Info("mail: the queue is full; mails wait", "tenant", a.TenantSlug)
			return errStop
		}
	}
	rec := &store.MailMessage{TenantID: a.TenantID, Key: hash, Sender: m.from, Subject: m.subject, Skipped: m.skipped}
	for i, f := range m.files {
		j, err := p.o.Jobs.Submit(ctx, jobs.Submission{TenantID: a.TenantID, TenantSlug: a.TenantSlug, Data: f.data,
			Name: f.name, HTML: true, Origin: store.OriginMail, Accepted: accepted})
		if err != nil {
			for range len(m.files) - i {
				p.o.Limits.RefundJob(ctx, a.TenantID, accepted)
			}
			rec.Skipped = append(rec.Skipped, fmt.Sprintf("%s: not checked: %v", f.name, err))
			for _, g := range m.files[i+1:] {
				rec.Skipped = append(rec.Skipped, g.name+": not checked")
			}
			break
		}
		rec.Jobs = append(rec.Jobs, j.ID)
	}
	rec.ReplyTo = replyTo(a, m)
	if len(rec.Jobs) > 0 {
		rec.ForwardTo, rec.ForwardMode = forwardTo(a, m), a.Forward
	}
	ttl, err := p.o.Jobs.TTL(ctx, a.TenantID)
	if err != nil {
		ttl = 24 * time.Hour
	}
	rec.ExpiresAt = p.o.DB.Now().Add(ttl)
	if err := p.o.DB.CreateMailMessage(ctx, rec); err != nil && !errors.Is(err, store.ErrConflict) {
		return err
	}
	return nil
}

// replyTo is where the answer to a mail goes: "" for none. No mail is
// answered to its sender that is itself automatic (Auto-Submitted, a
// list, bulk), or that came from the address the replies are sent from.
// The fixed address gets the answers of automatic mails too (an ERP's
// auto-generated invoices), but not of answers and bounces, nor of a mail
// from the replies' address: an answer that comes back to the mailbox
// (the fixed address forwards to it, or bounces) is not answered again
// (review BV2).
func replyTo(a *store.MailAccount, m *parsed) string {
	switch a.Reply {
	case store.MailReplyAddress:
		if m.answer || strings.EqualFold(m.from, fromAddress(a)) {
			return ""
		}
		return a.ReplyAddress
	case store.MailReplySender:
		if m.automatic || m.replyAddr == "" || strings.EqualFold(m.replyAddr, fromAddress(a)) {
			return ""
		}
		return m.replyAddr
	}
	return ""
}

// forwardTo is where a mail's invoices are forwarded: "" for nowhere.
// Answers, bounces and mails from the replies' own address (a forward or
// an answer that came back to the mailbox) are not forwarded; automatic
// mails are (an ERP's invoices).
func forwardTo(a *store.MailAccount, m *parsed) string {
	if a.Forward != store.MailForwardValid && a.Forward != store.MailForwardAll || a.ForwardAddress == "" {
		return ""
	}
	if m.answer || strings.EqualFold(m.from, fromAddress(a)) {
		return ""
	}
	return a.ForwardAddress
}

// fromAddress is the sender of the account's replies.
func fromAddress(a *store.MailAccount) string {
	if a.SMTPFrom != "" {
		return a.SMTPFrom
	}
	if a.SMTPUsername != "" && strings.Contains(a.SMTPUsername, "@") {
		return a.SMTPUsername
	}
	return a.Username
}

// AllowInsecure reports whether connections without TLS are allowed.
func (p *Poller) AllowInsecure() bool { return p.o.AllowInsecure }

// Keys are the keys the secrets are sealed with (nil: in the clear).
func (p *Poller) Keys() *seal.Keys { return p.o.Keys }
