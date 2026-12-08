package mail

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	gomail "github.com/emersion/go-message/mail"

	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/store"
)

// MaxReplyAttempts is how often a reply is tried before it has failed.
const MaxReplyAttempts = 5

// Replies sends the pending replies whose jobs have all ended.
func (p *Poller) Replies(ctx context.Context) {
	ms, err := p.o.DB.PendingReplies(ctx, 100)
	if err != nil {
		p.o.Log.Error("mail: listing the pending replies", "error", err.Error())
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
		state, errText := store.ReplySent, ""
		if a == nil {
			state, errText = store.ReplyFailed, "the mail account was removed"
		} else if err := p.reply(ctx, a, m, js); err != nil {
			errText = err.Error()
			state = store.ReplyPending
			if m.ReplyAttempts+1 >= MaxReplyAttempts {
				state = store.ReplyFailed
			}
			p.o.Log.Warn("mail: reply failed", "tenant", a.TenantSlug, "attempt", m.ReplyAttempts+1, "error", errText)
		}
		if err := p.o.DB.MailReplied(context.WithoutCancel(ctx), m.ID, state, errText); err != nil {
			p.o.Log.Error("mail: recording a reply", "error", err.Error())
		}
	}
}

// jobsOf returns the jobs of a mail that still exist and whether all of
// them have ended.
func (p *Poller) jobsOf(ctx context.Context, m *store.MailMessage) ([]*store.Job, bool, error) {
	var js []*store.Job
	for _, id := range m.Jobs {
		j, err := p.o.DB.Job(ctx, m.TenantID, id)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		if j.State == store.StateQueued || j.State == store.StateRunning {
			return nil, false, nil
		}
		js = append(js, j)
	}
	return js, true, nil
}

// reply sends the answer to a mail.
func (p *Poller) reply(ctx context.Context, a *store.MailAccount, m *store.MailMessage, js []*store.Job) error {
	ctx, cancel := context.WithTimeout(ctx, 2*p.o.Timeout)
	defer cancel()
	c, err := p.open(ctx, a)
	if err != nil {
		return err
	}
	msg, err := p.compose(ctx, fromAddress(a), m, js)
	if err != nil {
		return err
	}
	return p.send(ctx, a, c, fromAddress(a), m.ReplyTo, msg)
}

// compose builds the reply: a text with a line per invoice and the HTML
// report of each.
func (p *Poller) compose(ctx context.Context, from string, m *store.MailMessage, js []*store.Job) ([]byte, error) {
	var h gomail.Header
	h.SetDate(p.o.DB.Now())
	h.SetAddressList("From", []*gomail.Address{{Name: "invocheck", Address: from}})
	h.SetAddressList("To", []*gomail.Address{{Address: m.ReplyTo}})
	subject := "invocheck: results"
	if m.Subject != "" {
		subject = "invocheck: " + m.Subject
	}
	h.SetSubject(subject)
	h.Set("Auto-Submitted", "auto-replied")
	if err := h.GenerateMessageID(); err != nil {
		return nil, err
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
	io.WriteString(tw, Summary(m, js))
	tw.Close()
	for _, j := range js {
		if j.State != store.StateDone || !j.HTML {
			continue
		}
		rc, _, err := p.o.Jobs.Open(ctx, j, jobs.ReportHTMLFile)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(rc, 32<<20))
		rc.Close()
		if err != nil {
			continue
		}
		var ah gomail.AttachmentHeader
		ah.SetContentType("text/html", map[string]string{"charset": "utf-8"})
		ah.SetFilename(reportName(j))
		aw, err := w.CreateAttachment(ah)
		if err != nil {
			return nil, err
		}
		aw.Write(data)
		aw.Close()
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// reportName is the name of a job's report in the reply.
func reportName(j *store.Job) string {
	base := j.InputName
	if base == "" {
		base = j.ID
	}
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		base = base[:i]
	}
	return "report-" + base + ".html"
}

// Summary is the text of the reply to a mail.
func Summary(m *store.MailMessage, js []*store.Job) string {
	var b strings.Builder
	if len(m.Jobs) == 0 {
		b.WriteString("No invoice (XML or PDF attachment) was found in your mail.\n")
	} else {
		fmt.Fprintf(&b, "%d invoice(s) of your mail were checked:\n\n", len(m.Jobs))
	}
	for _, j := range js {
		name := j.InputName
		if name == "" {
			name = j.ID
		}
		switch j.State {
		case store.StateDone:
			verdict := j.Summary.Verdict
			if verdict == "" {
				verdict = "checked"
			}
			fmt.Fprintf(&b, "- %s: %s", name, verdict)
			if j.Summary.Format != "" {
				fmt.Fprintf(&b, " (%s)", j.Summary.Format)
			}
			fmt.Fprintf(&b, ", check %s\n", j.ID)
		default:
			fmt.Fprintf(&b, "- %s: not checked (%s)\n", name, j.State)
		}
	}
	if gone := len(m.Jobs) - len(js); gone > 0 {
		fmt.Fprintf(&b, "- %d check(s) are no longer available\n", gone)
	}
	if len(m.Skipped) > 0 {
		b.WriteString("\nNot checked:\n")
		for _, s := range m.Skipped {
			fmt.Fprintf(&b, "- %s\n", s)
		}
	}
	b.WriteString("\nThe HTML report of each checked invoice is attached.\n-- \ninvocheck, " + time.Now().UTC().Format("2006-01-02") + "\n")
	return b.String()
}
