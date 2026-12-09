package mail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	gomail "github.com/emersion/go-message/mail"

	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/store"
)

// Forwards forwards the invoices of the mails whose jobs have all ended
// to the address of their account: the valid ones, or all checked ones
// with their reports. A mail with nothing to forward is recorded as
// skipped.
func (p *Poller) Forwards(ctx context.Context) {
	ms, err := p.o.DB.PendingForwards(ctx, 100)
	if err != nil {
		p.o.Log.Error("mail: listing the pending forwards", "error", err.Error())
		return
	}
	accounts := map[int64]*store.MailAccount{}
	for _, m := range ms {
		if ctx.Err() != nil {
			return
		}
		js, ready, err := p.jobsOf(ctx, m)
		if err != nil {
			p.o.Log.Error("mail: reading a mail's jobs", "error", err.Error())
			continue
		}
		if !ready {
			continue
		}
		a, ok := accounts[m.TenantID]
		if !ok {
			if a, err = p.o.DB.MailAccount(ctx, m.TenantID); err != nil && !errors.Is(err, store.ErrNotFound) {
				p.o.Log.Error("mail: reading an account", "error", err.Error())
				continue
			}
			accounts[m.TenantID] = a
		}
		passed, hashes, err := p.passedBefore(ctx, m, js)
		if err != nil {
			p.o.Log.Error("mail: finding the invoices forwarded before", "error", err.Error())
			continue
		}
		fwd := forwarded(m, js, passed)
		state, n, errText := store.ReplySent, len(fwd), ""
		switch {
		case len(fwd) == 0:
			state = store.ForwardSkipped
		case a == nil:
			state, n, errText = store.ReplyFailed, 0, "the mail account was removed"
		default:
			if err := p.forward(ctx, a, m, js, fwd, passed); err != nil {
				errText, n = err.Error(), 0
				state = store.ReplyPending
				if m.ForwardAttempts+1 >= MaxReplyAttempts {
					state = store.ReplyFailed
				}
				p.o.Log.Warn("mail: forward failed", "tenant", a.TenantSlug, "attempt", m.ForwardAttempts+1, "error", errText)
			} else {
				sent := map[string]string{}
				for _, j := range fwd {
					if h := hashes[j.ID]; h != "" {
						sent[j.ID] = h
					}
				}
				if err := p.o.DB.MarkForwarded(context.WithoutCancel(ctx), m.TenantID, sent); err != nil {
					p.o.Log.Error("mail: recording the forwarded invoices", "error", err.Error())
				}
			}
		}
		if err := p.o.DB.MailForwardedTo(context.WithoutCancel(ctx), m.ID, state, n, errText); err != nil {
			p.o.Log.Error("mail: recording a forward", "error", err.Error())
		}
	}
}

// passedBefore returns, in a mode other than all, for each valid
// invoice of the mail whose file was forwarded before (by an earlier
// mail, or as another attachment of this one), the id of that check: the
// invoice was passed on then and is not again, so the receiver does not
// book it twice. Only the same bytes that really went out count: an
// invoice with the same seller and number but other content (a
// correction, or a forgery sent first) and one received while forwarding
// was off or failed are forwarded (review BX1). hashes are the SHA-256 of
// the invoices that may be forwarded, for MarkForwarded; an invoice that
// cannot be read has none (its forward fails and is tried again).
func (p *Poller) passedBefore(ctx context.Context, m *store.MailMessage, js []*store.Job) (passed, hashes map[string]string, err error) {
	passed, hashes = map[string]string{}, map[string]string{}
	seen := map[string]string{}
	for _, j := range js {
		if j.State != store.StateDone || m.ForwardMode != store.MailForwardAll && j.Summary.Verdict != "valid" {
			continue
		}
		data, err := p.read(ctx, j, jobs.InvoiceFile)
		if err != nil {
			continue
		}
		sum := sha256.Sum256(data)
		h := hex.EncodeToString(sum[:])
		hashes[j.ID] = h
		if m.ForwardMode == store.MailForwardAll {
			continue
		}
		if first, ok := seen[h]; ok {
			passed[j.ID] = first
			continue
		}
		seen[h] = j.ID
		id, err := p.o.DB.ForwardedBefore(ctx, m.TenantID, h, j.ID)
		if err != nil {
			return nil, nil, err
		}
		if id != "" {
			passed[j.ID] = id
		}
	}
	return passed, hashes, nil
}

// forwarded returns the jobs of a mail whose invoices are forwarded: the
// done ones, of the verdict valid unless the mode is all, and not passed
// on before (passedBefore).
func forwarded(m *store.MailMessage, js []*store.Job, passed map[string]string) []*store.Job {
	var out []*store.Job
	for _, j := range js {
		if j.State != store.StateDone || passed[j.ID] != "" {
			continue
		}
		if m.ForwardMode != store.MailForwardAll && j.Summary.Verdict != "valid" {
			continue
		}
		out = append(out, j)
	}
	return out
}

// forward sends the invoices of fwd (with their reports in the mode all)
// to the mail's forward address.
func (p *Poller) forward(ctx context.Context, a *store.MailAccount, m *store.MailMessage, js, fwd []*store.Job, passed map[string]string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*p.o.Timeout)
	defer cancel()
	c, err := p.open(ctx, a)
	if err != nil {
		return err
	}
	msg, err := p.composeForward(ctx, fromAddress(a), m, js, fwd, passed)
	if err != nil {
		return err
	}
	return p.send(ctx, a, c, fromAddress(a), m.ForwardTo, msg)
}

// composeForward builds the forward: a text naming the original sender
// and subject with a line per invoice, then the invoices as they came
// (and, in the mode all, their HTML reports). Reply-To is the original
// sender, so the receiver can answer the supplier; Auto-Submitted keeps
// robots from answering it.
func (p *Poller) composeForward(ctx context.Context, from string, m *store.MailMessage, js, fwd []*store.Job, passed map[string]string) ([]byte, error) {
	var h gomail.Header
	h.SetDate(p.o.DB.Now())
	h.SetAddressList("From", []*gomail.Address{{Name: "invocheck", Address: from}})
	h.SetAddressList("To", []*gomail.Address{{Address: m.ForwardTo}})
	if m.Sender != "" {
		h.SetAddressList("Reply-To", []*gomail.Address{{Address: m.Sender}})
	}
	subject := "Fwd: invoice"
	if m.Subject != "" {
		subject = "Fwd: " + m.Subject
	}
	h.SetSubject(subject)
	h.Set("Auto-Submitted", "auto-generated")
	if err := h.GenerateMessageID(); err != nil {
		return nil, err
	}
	type file struct {
		name, ctype string
		data        []byte
	}
	var files []file
	for _, j := range fwd {
		data, err := p.read(ctx, j, jobs.InvoiceFile)
		if err != nil {
			return nil, fmt.Errorf("reading the invoice of check %s: %w", j.ID, err)
		}
		name := j.InputName
		ctype := "application/xml"
		if bytes.HasPrefix(data, []byte("%PDF")) {
			ctype = "application/pdf"
			if name == "" {
				name = j.ID + ".pdf"
			}
		} else if name == "" {
			name = j.ID + ".xml"
		}
		files = append(files, file{name, ctype, data})
		if m.ForwardMode == store.MailForwardAll && j.HTML {
			if rep, err := p.read(ctx, j, jobs.ReportHTMLFile); err == nil {
				files = append(files, file{reportName(j), "text/html", rep})
			}
		}
	}
	var b bytes.Buffer
	w, err := gomail.CreateWriter(&b, h)
	if err != nil {
		return nil, err
	}
	var th gomail.InlineHeader
	th.SetContentType("text/plain", map[string]string{"charset": "utf-8"})
	tw, err := w.CreateSingleInline(th)
	if err != nil {
		return nil, err
	}
	io.WriteString(tw, ForwardText(m, js, fwd, passed))
	tw.Close()
	for _, f := range files {
		var ah gomail.AttachmentHeader
		params := map[string]string{}
		if f.ctype == "text/html" {
			params["charset"] = "utf-8"
		}
		ah.SetContentType(f.ctype, params)
		ah.SetFilename(f.name)
		aw, err := w.CreateAttachment(ah)
		if err != nil {
			return nil, err
		}
		aw.Write(f.data)
		aw.Close()
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// read reads a file of a job's buffer, at most 32 MiB.
func (p *Poller) read(ctx context.Context, j *store.Job, name string) ([]byte, error) {
	rc, _, err := p.o.Jobs.Open(ctx, j, name)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, 32<<20))
}

// ForwardText is the text of a forward: where the mail came from and a
// line per invoice of it, forwarded or not; passed are the invoices
// forwarded before (passedBefore), and a repeat names its first check.
func ForwardText(m *store.MailMessage, js, fwd []*store.Job, passed map[string]string) string {
	var b strings.Builder
	sent := map[string]bool{}
	for _, j := range fwd {
		sent[j.ID] = true
	}
	fmt.Fprintf(&b, "invocheck checked the invoices of a mail from %s", orDash(m.Sender))
	if m.Subject != "" {
		fmt.Fprintf(&b, " (%q)", m.Subject)
	}
	fmt.Fprintf(&b, ", received %s.\n\n", m.CreatedAt.UTC().Format("2006-01-02 15:04 MST"))
	for _, j := range js {
		name := j.InputName
		if name == "" {
			name = j.ID
		}
		verdict := string(j.State)
		if j.State == store.StateDone {
			verdict = j.Summary.Verdict
		}
		mark := "not forwarded"
		switch {
		case sent[j.ID]:
			mark = "attached"
		case passed[j.ID] != "":
			mark = "not forwarded, forwarded before with check " + passed[j.ID]
		}
		if j.RepeatOf != "" && passed[j.ID] == "" {
			mark += ", a repeat of check " + j.RepeatOf
		}
		fmt.Fprintf(&b, "- %s: %s, check %s, %s\n", name, orDash(verdict), j.ID, mark)
	}
	if m.ForwardMode == store.MailForwardAll {
		b.WriteString("\nThe HTML report of each attached invoice is attached as well.\n")
	} else {
		b.WriteString("\nOnly the valid invoices are attached.\n")
	}
	b.WriteString("Answers to this mail go to the sender of the invoices.\n")
	return b.String()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
