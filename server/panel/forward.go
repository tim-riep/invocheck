package panel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"github.com/tim-riep/invocheck/server/api"
	"github.com/tim-riep/invocheck/server/jobs"
	"github.com/tim-riep/invocheck/server/notify"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// Forwarding of submissions: a submission link may name an address,
// such as the tenant's accounts payable inbox. A valid invoice uploaded
// through it is mailed there (the invoice as submitted, its facts in the
// text) by the platform's SMTP server, at once and, if that fails, again
// by a sweep with backoff (forwardBackoff). An invoice whose file the
// tenant forwarded before (by a link or the e-mail ingestion) is not sent
// again, so it is not booked twice.

// forwardBackoff is the wait after each failed attempt; after the last
// the forward has failed for good.
var forwardBackoff = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 4 * time.Hour}

// forwardTimeout bounds an attempt made while the uploader waits.
const forwardTimeout = 15 * time.Second

// ForwardLease is the leader lease of the sweep of the forwards.
const ForwardLease = "panel.forwards"

// forwardsOn reports whether submissions can be forwarded (the
// platform's SMTP server is configured).
func (p *Panel) forwardsOn() bool { return p.notify != nil }

// forwardSubmission forwards the valid invoice data of job j, uploaded
// through link l, if the link names an address; it returns the forward
// (nil: none).
func (p *Panel) forwardSubmission(ctx context.Context, t *tenancy.Tenant, l *store.SubmitLink, j *store.Job, data []byte) *store.SubmitForward {
	if l.ForwardTo == "" || !p.forwardsOn() || j.State != store.StateDone || j.Summary.Verdict != "valid" {
		return nil
	}
	h := fileHash(data)
	skipped := ""
	first, err := p.o.DB.ForwardedBefore(ctx, t.ID, h, j.ID)
	if err != nil {
		p.o.Log.Error("forward: finding the invoices forwarded before", "tenant", t.Slug, "error", err.Error())
	} else if first != "" {
		skipped = "forwarded before with check " + first
	}
	f, err := p.o.DB.AddSubmitForward(ctx, t.ID, j.ID, l, l.ForwardTo, skipped)
	if err != nil {
		p.o.Log.Error("forward: recording", "tenant", t.Slug, "job_id", j.ID, "error", err.Error())
		return nil
	}
	if f.State == store.SubmitForwardPending {
		actx, cancel := context.WithTimeout(ctx, forwardTimeout)
		defer cancel()
		p.attemptForward(actx, t, f, j, data)
		if g, err := p.o.DB.SubmitForwardOf(ctx, t.ID, j.ID); err == nil {
			f = g
		}
	}
	return f
}

func fileHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// attemptForward claims the forward and tries to send it; data is the
// invoice (nil: read from the buffer). The outcome is recorded.
func (p *Panel) attemptForward(ctx context.Context, t *tenancy.Tenant, f *store.SubmitForward, j *store.Job, data []byte) {
	bg := context.WithoutCancel(ctx)
	ok, err := p.o.DB.ClaimSubmitForward(bg, t.ID, f.JobID, 2*forwardTimeout+time.Minute)
	if err != nil || !ok {
		if err != nil {
			p.o.Log.Error("forward: claiming", "tenant", t.Slug, "job_id", f.JobID, "error", err.Error())
		}
		return
	}
	attempt := f.Attempts + 1
	fail := func(reason string, final bool) {
		var next time.Time
		if !final && attempt <= len(forwardBackoff) && attempt < store.MaxSubmitForwardAttempts {
			next = p.now().Add(forwardBackoff[attempt-1])
		}
		p.o.Log.Warn("forward: failed", "tenant", t.Slug, "job_id", f.JobID, "attempt", attempt, "error", reason)
		if err := p.o.DB.SubmitForwardFailed(bg, t.ID, f.JobID, reason, next); err != nil {
			p.o.Log.Error("forward: recording a failure", "tenant", t.Slug, "error", err.Error())
		}
	}
	if j == nil || !j.ExpiresAt.After(p.now()) {
		fail("the check is no longer in the buffer", true)
		return
	}
	if data == nil {
		rc, _, err := p.o.Jobs.Open(ctx, j, jobs.InvoiceFile)
		if err != nil {
			// Not final even if the file is missing: on several gateways
			// with buffers of their own, another one may hold it.
			fail("reading the invoice: "+err.Error(), false)
			return
		}
		data, err = io.ReadAll(io.LimitReader(rc, 64<<20))
		rc.Close()
		if err != nil {
			fail("reading the invoice: "+err.Error(), false)
			return
		}
	}
	replyTo := ""
	if rep, err := api.ReadReport(ctx, p.o.Jobs, j); err == nil && rep.Document != nil && api.ValidMailAddress(rep.Document.SellerEmail) {
		replyTo = rep.Document.SellerEmail
	}
	sender := t.Name
	if sender == "" {
		sender = t.Slug
	}
	m := notify.SubmitForward(api.MailLanguage(t.Language), sender, f, j, data, replyTo)
	if err := p.notify.SendReport(ctx, m); err != nil {
		fail(err.Error(), false)
		return
	}
	if err := p.o.DB.SubmitForwardSent(bg, t.ID, f.JobID); err != nil {
		p.o.Log.Error("forward: recording", "tenant", t.Slug, "error", err.Error())
	}
	if err := p.o.DB.MarkForwarded(bg, t.ID, map[string]string{j.ID: fileHash(data)}); err != nil {
		p.o.Log.Error("forward: recording the forwarded invoice", "tenant", t.Slug, "error", err.Error())
	}
}

// Forwards tries the due forwards again.
func (p *Panel) Forwards(ctx context.Context) {
	if !p.forwardsOn() {
		return
	}
	fs, err := p.o.DB.DueSubmitForwards(ctx, 50)
	if err != nil {
		p.o.Log.Error("forward: listing the due forwards", "error", err.Error())
		return
	}
	tenants := map[int64]*tenancy.Tenant{}
	disabled := map[int64]bool{}
	for _, f := range fs {
		if ctx.Err() != nil {
			return
		}
		t, ok := tenants[f.TenantID]
		if !ok {
			st, err := p.o.DB.Tenant(ctx, f.TenantID)
			if err != nil {
				p.o.Log.Error("forward: reading a tenant", "error", err.Error())
				continue
			}
			t = &tenancy.Tenant{ID: st.ID, Slug: st.Slug, Name: st.Name, Language: st.Language}
			tenants[f.TenantID], disabled[f.TenantID] = t, !st.Enabled
		}
		if disabled[f.TenantID] {
			// A disabled tenant's platform mails stop (review CA2).
			p.dropForward(ctx, t, f, "the tenant is disabled")
			continue
		}
		j, err := p.o.DB.Job(ctx, f.TenantID, f.JobID)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			p.o.Log.Error("forward: reading a check", "tenant", t.Slug, "error", err.Error())
			continue
		}
		actx, cancel := context.WithTimeout(ctx, 2*forwardTimeout)
		p.attemptForward(actx, t, f, j, nil)
		cancel()
	}
}

// dropForward fails a due forward for good without an attempt.
func (p *Panel) dropForward(ctx context.Context, t *tenancy.Tenant, f *store.SubmitForward, reason string) {
	ok, err := p.o.DB.ClaimSubmitForward(ctx, t.ID, f.JobID, time.Minute)
	if err == nil && ok {
		err = p.o.DB.SubmitForwardFailed(ctx, t.ID, f.JobID, reason, time.Time{})
	}
	if err != nil {
		p.o.Log.Error("forward: dropping", "tenant", t.Slug, "job_id", f.JobID, "error", err.Error())
	}
}

// ForwardLoop runs Forwards every interval until ctx ends, on one
// process of several under a lease.
func (p *Panel) ForwardLoop(ctx context.Context, interval time.Duration) {
	if !p.forwardsOn() {
		return
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if lead, err := p.o.DB.Lead(ctx, ForwardLease, 3*interval); err == nil && lead {
				p.Forwards(ctx)
			}
		}
	}
}
