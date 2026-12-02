// Package limits enforces the limits an administrator sets per tenant
// (store.Limits): checks at once, API requests a minute, upload size and
// a daily quota of checks. A Guard holds the state in memory of this
// process (the gateway, or the all-in-one server), except the daily
// counts, which are in the database so a restart does not reset them.
package limits

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/metrics"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// CacheFor is how long a Guard uses a tenant's limits before it reads
// them again: a change in the admin panel applies within this time.
const CacheFor = 5 * time.Second

// Guard enforces the tenants' limits. The zero value is not usable; use
// New. A nil *Guard enforces nothing.
type Guard struct {
	db  *store.DB
	now func() time.Time
	log *slog.Logger

	// refusals counts the refusals by limit (nil: not counted).
	refusals *metrics.Counter
	// defaults replace each limit a tenant has not set.
	defaults store.Limits
	// released, if set, is called after a slot is released.
	released func()
	// shared counts the requests a minute and the checks at once also in
	// the database (H4).
	shared bool
	// holder names this process's check slots in the database.
	holder string
	// slotsMu orders the renewal of the slots in the database
	// (KeepSlots, write lock) after or before every take and give-back
	// (read lock): a renewal sets the count from a snapshot of held, so a
	// take or give-back between the snapshot and the renewal would be
	// overwritten (a gateway then allowed a check over the limit, or
	// counted one too few, until the next renewal).
	slotsMu sync.RWMutex
	// renewHook, if set (tests), runs between the snapshot and the
	// renewal.
	renewHook func()
	// readHook, if set (tests), runs before Limits reads the database.
	readHook func()

	mu    sync.Mutex
	cache map[int64]cached
	// refreshing are the tenants whose limits ClaimSlots reads again.
	refreshing map[int64]bool
	running    map[int64]int
	// held are the slots of running taken in the database (shared).
	held    map[int64]int
	buckets map[int64]*bucket
}

type cached struct {
	l  store.Limits
	at time.Time
}

type bucket struct {
	tokens float64
	at     time.Time
}

// New returns a Guard on the tenants of db. now is the clock (nil:
// db.Now).
func New(db *store.DB, now func() time.Time, log *slog.Logger) *Guard {
	if now == nil {
		now = db.Now
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Guard{db: db, now: now, log: log, cache: map[int64]cached{}, refreshing: map[int64]bool{}, running: map[int64]int{}, held: map[int64]int{},
		buckets: map[int64]*bucket{}, holder: store.ProcessHolder()}
}

// Share counts each tenant's requests a minute also in the database
// (store.DB.TakeRate, a fixed window of a minute), so several gateways on
// one database together allow about the tenant's limit (up to twice it
// across the edge of two windows). The bucket in memory stays in front of
// it: a request it refuses costs no database round trip. A database error
// lets the request through. The checks at once (Limits.Concurrent) count
// across the gateways too: see ShareSlot and KeepSlots. Call it before the
// Guard is used.
func (g *Guard) Share() { g.shared = true }

// SlotTTL is how long the check slots a gateway took in the database stay
// live without a renewal (KeepSlots renews them every third of it): the
// slots of a gateway that died are free again after it.
const SlotTTL = 30 * time.Second

// ShareSlot takes, for a slot of the tenant this process acquired
// (Acquire is true), a slot in the database, where every gateway of a
// shared Guard counts its checks (store.DB.TakeSlot); false: the tenant
// runs Limits.Concurrent checks on all gateways together, and the caller
// releases its slot (Release) and refuses or defers the check. Without
// Share, or without a limit, it is true. A database error or a count
// slower than 2 s lets the check through (the slot in memory still
// holds), as for the shared rate. It must not be called inside a
// transaction of the database (it takes a connection of its own).
func (g *Guard) ShareSlot(ctx context.Context, tenantID int64) bool {
	if g == nil || !g.shared {
		return true
	}
	max := g.Limits(tenantID).Concurrent
	if max <= 0 {
		return true
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	g.slotsMu.RLock()
	defer g.slotsMu.RUnlock()
	ok, err := g.db.TakeSlot(ctx, tenantID, g.holder, max, SlotTTL)
	if err != nil {
		g.log.Error("limits: shared check slot", "tenant_id", tenantID, "error", err.Error())
		return true
	}
	if ok {
		g.mu.Lock()
		g.held[tenantID]++
		g.mu.Unlock()
	}
	return ok
}

// KeepSlots renews this process's check slots in the database every
// third of SlotTTL, setting them to the count it holds (which corrects a
// give-back that failed), until ctx is done; then it gives them all up.
// A shared Guard runs it for as long as it serves checks.
func (g *Guard) KeepSlots(ctx context.Context) {
	if g == nil || !g.shared {
		return
	}
	t := time.NewTicker(SlotTTL / 3)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			g.slotsMu.Lock()
			err := g.db.HoldSlots(c, g.holder, nil, SlotTTL)
			g.slotsMu.Unlock()
			if err != nil {
				g.log.Error("limits: check slots", "error", err.Error())
			}
			cancel()
			return
		case <-t.C:
		}
		g.renewSlots(ctx)
	}
}

// renewSlots sets this process's check slots in the database to the
// count it holds, renewing them for SlotTTL.
func (g *Guard) renewSlots(ctx context.Context) {
	g.slotsMu.Lock()
	defer g.slotsMu.Unlock()
	g.mu.Lock()
	held := make(map[int64]int, len(g.held))
	for id, n := range g.held {
		held[id] = min(n, g.running[id])
	}
	g.mu.Unlock()
	if g.renewHook != nil {
		g.renewHook()
	}
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := g.db.HoldSlots(c, g.holder, held, SlotTTL); err != nil && ctx.Err() == nil {
		g.log.Error("limits: check slots", "error", err.Error())
	}
}

// Instrument registers the counter of refusals by limit: rate (requests
// a minute), upload (by Content-Length; a body cut off while it is read
// is answered by the API and not counted), daily_quota and
// too_many_checks. Call it before the guard is used.
func (g *Guard) Instrument(r *metrics.Registry) {
	g.refusals = r.Counter("invocheck_tenant_limit_refusals_total",
		"Requests and checks refused by a tenant's limit, by limit: rate, upload, daily_quota, too_many_checks.", "limit")
	for _, l := range []string{"rate", "upload", "daily_quota", "too_many_checks"} {
		g.refusals.Touch(l)
	}
}

// SetDefaults sets the limits of a tenant that has not set one
// (tenant_limits of the configuration). Call it before the guard is
// used.
func (g *Guard) SetDefaults(l store.Limits) { g.defaults = l }

// Defaults are the limits of SetDefaults.
func (g *Guard) Defaults() store.Limits {
	if g == nil {
		return store.Limits{}
	}
	return g.defaults
}

// withDefaults is l with the defaults for its unset limits.
func (g *Guard) withDefaults(l store.Limits) store.Limits {
	d := g.defaults
	if l.Concurrent <= 0 {
		l.Concurrent = d.Concurrent
	}
	if l.PerMinute <= 0 {
		l.PerMinute = d.PerMinute
	}
	if l.MaxUpload <= 0 {
		l.MaxUpload = d.MaxUpload
	}
	if l.DailyQuota <= 0 {
		l.DailyQuota = d.DailyQuota
	}
	return l
}

// limitsTimeout bounds the read of a tenant's limits, as the shared
// counts are bounded: every request of the tenant and every claim of its
// jobs waits for it, and a database that does not answer (a failover, a
// partition) held them all until the connection gave up, minutes on
// PostgreSQL; past it the limits read last stay (review BG1).
const limitsTimeout = 2 * time.Second

// Limits returns the tenant's limits, cached for CacheFor, with the
// defaults for those it has not set. A tenant that cannot be read (the
// error is logged) keeps the limits read last, if any, else it has only
// the defaults: the platform's defaults in place of its own for a
// database out of reach for a moment let a tenant run more checks than
// it may, or refused one that may run more (review BF2).
func (g *Guard) Limits(tenantID int64) store.Limits {
	if g == nil {
		return store.Limits{}
	}
	now := g.now()
	g.mu.Lock()
	c, ok := g.cache[tenantID]
	g.mu.Unlock()
	if ok && now.Sub(c.at) < CacheFor && !now.Before(c.at) {
		return g.withDefaults(c.l)
	}
	var l store.Limits
	if g.readHook != nil {
		g.readHook()
	}
	ctx, cancel := context.WithTimeout(context.Background(), limitsTimeout)
	t, err := g.db.Tenant(ctx, tenantID)
	cancel()
	switch {
	case err == nil:
		l = t.Settings.Limits
	default:
		g.log.Error("tenant limits", "tenant_id", tenantID, "error", err.Error())
		if ok && !errors.Is(err, store.ErrNotFound) {
			l = c.l
		}
	}
	g.Set(tenantID, l)
	return g.withDefaults(l)
}

// Set puts the tenant's limits into the cache (after an administrator
// changed them).
func (g *Guard) Set(tenantID int64, l store.Limits) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.cache[tenantID] = cached{l, g.now()}
	g.mu.Unlock()
}

// Acquire takes a check slot of the tenant and reports whether it was
// free (fewer than Limits.Concurrent checks of the tenant run). Every
// true is followed by a Release.
func (g *Guard) Acquire(tenantID int64) bool {
	if g == nil {
		return true
	}
	return g.acquire(tenantID, g.Limits(tenantID).Concurrent)
}

// acquire takes a slot of the tenant if fewer than max (0: no limit) run.
func (g *Guard) acquire(tenantID int64, max int) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if max > 0 && g.running[tenantID] >= max {
		return false
	}
	g.running[tenantID]++
	return true
}

// Claims returns the guard's slots for the jobs manager's claims
// (jobs.Options.Slots), whose Acquire runs inside the claim's
// transaction and must not wait for the database: it takes the limits
// read last, also past CacheFor, and reads them again in the
// background. Guard.Acquire read them inside the transaction every
// CacheFor: on SQLite every writer waits for that transaction, and a
// pool whose connections all waited for it left the read none (review
// BH2). A tenant whose limits were never read (the first job of a
// tenant after a start) is passed over for this claim while they are
// read in the background, and the jobs manager is woken (OnRelease) once
// they are: read inside the transaction, as before, it held the write
// lock up to 2 s and, if the pool had no connection left, ran the
// tenant's first jobs with the platform's defaults (review BI1).
func (g *Guard) Claims() *ClaimSlots { return &ClaimSlots{g} }

// ClaimSlots are the slots of Guard.Claims; Release and ShareSlot are the
// guard's.
type ClaimSlots struct{ *Guard }

// Acquire is Guard.Acquire with the limits read last; false for a
// tenant whose limits were never read, which are read in the background.
func (c *ClaimSlots) Acquire(tenantID int64) bool {
	g := c.Guard
	if g == nil {
		return true
	}
	g.mu.Lock()
	e, ok := g.cache[tenantID]
	g.mu.Unlock()
	if !ok {
		g.refresh(tenantID, true)
		return false
	}
	if now := g.now(); now.Sub(e.at) >= CacheFor || now.Before(e.at) {
		g.refresh(tenantID, false)
	}
	return g.acquire(tenantID, g.withDefaults(e.l).Concurrent)
}

// refresh reads the tenant's limits again in the background, once at a
// time; wake calls the function of OnRelease when they are read (Limits
// caches them also when the read fails).
func (g *Guard) refresh(tenantID int64, wake bool) {
	g.mu.Lock()
	if g.refreshing[tenantID] {
		g.mu.Unlock()
		return
	}
	g.refreshing[tenantID] = true
	g.mu.Unlock()
	go func() {
		g.Limits(tenantID)
		g.mu.Lock()
		delete(g.refreshing, tenantID)
		f := g.released
		g.mu.Unlock()
		if wake && f != nil {
			f()
		}
	}()
}

// Release gives back a slot of Acquire.
func (g *Guard) Release(tenantID int64) {
	if g == nil {
		return
	}
	// Without slots in the database (no Share) there is nothing to order
	// against a renewal.
	if g.shared {
		g.slotsMu.RLock()
		defer g.slotsMu.RUnlock()
	}
	g.mu.Lock()
	if g.running[tenantID]--; g.running[tenantID] <= 0 {
		delete(g.running, tenantID)
	}
	// The slots this process holds in the database beyond the checks it
	// runs are given back: a slot ShareSlot did not take (no limit, a
	// database error) has none to give, and a release that came between
	// another check's Acquire and its ShareSlot gives that one back later.
	give := g.held[tenantID] - g.running[tenantID]
	if give > 0 {
		g.held[tenantID] -= give
		if g.held[tenantID] <= 0 {
			delete(g.held, tenantID)
		}
	}
	f := g.released
	g.mu.Unlock()
	for range give {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := g.db.GiveSlot(ctx, tenantID, g.holder); err != nil {
			// KeepSlots corrects the count at its next renewal.
			g.log.Error("limits: shared check slot", "tenant_id", tenantID, "error", err.Error())
		}
		cancel()
	}
	if f != nil {
		f()
	}
}

// OnRelease sets a function called after each Release (the jobs
// manager's Wake, so a job waiting for its tenant's slot starts when a
// sync check ends). It must not block.
func (g *Guard) OnRelease(f func()) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.released = f
	g.mu.Unlock()
}

// Running is the number of the tenant's checks running.
func (g *Guard) Running(tenantID int64) int {
	if g == nil {
		return 0
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.running[tenantID]
}

// Allow takes a request of the tenant from its bucket of
// Limits.PerMinute; if there is none, it returns false and the time until
// there is one.
func (g *Guard) Allow(tenantID int64) (bool, time.Duration) {
	if g == nil {
		return true, 0
	}
	per := g.Limits(tenantID).PerMinute
	if per <= 0 {
		return true, 0
	}
	if ok, wait := g.allowLocal(tenantID, per); !ok || !g.shared {
		return ok, wait
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ok, wait, err := g.db.TakeRate(ctx, "tenant:"+strconv.FormatInt(tenantID, 10), time.Minute, per)
	if err != nil {
		g.log.Error("limits: shared rate", "tenant_id", tenantID, "error", err.Error())
		return true, 0
	}
	return ok, wait
}

// allowLocal is Allow on the bucket in memory.
func (g *Guard) allowLocal(tenantID int64, per int) (bool, time.Duration) {
	now := g.now()
	every := time.Minute / time.Duration(per)
	g.mu.Lock()
	defer g.mu.Unlock()
	b := g.buckets[tenantID]
	if b == nil {
		b = &bucket{tokens: float64(per), at: now}
		g.buckets[tenantID] = b
	}
	if d := now.Sub(b.at); d > 0 {
		b.tokens += float64(d) / float64(every)
	}
	b.tokens = math.Min(b.tokens, float64(per))
	b.at = now
	if b.tokens < 1 {
		return false, time.Duration((1 - b.tokens) * float64(every))
	}
	b.tokens--
	return true, 0
}

// Left is the number of requests the tenant may make now, -1 if it has
// no limit a minute.
func (g *Guard) Left(tenantID int64) int {
	per := g.Limits(tenantID).PerMinute
	if g == nil || per <= 0 {
		return -1
	}
	now := g.now()
	g.mu.Lock()
	defer g.mu.Unlock()
	b := g.buckets[tenantID]
	if b == nil {
		return per
	}
	t := b.tokens + float64(now.Sub(b.at))/float64(time.Minute/time.Duration(per))
	return int(math.Min(t, float64(per)))
}

// TakeDaily counts a check of the tenant on the day of at (UTC, the
// time the check is accepted) and reports whether the daily quota
// allowed it; if not, the second value is the time until the next day.
func (g *Guard) TakeDaily(ctx context.Context, tenantID int64, at time.Time) (bool, time.Duration, error) {
	if g == nil {
		return true, 0, nil
	}
	ok, err := g.db.TakeDailyCheckOn(ctx, tenantID, g.Limits(tenantID).DailyQuota, at)
	if err != nil || ok {
		return ok, 0, err
	}
	at = at.UTC()
	next := time.Date(at.Year(), at.Month(), at.Day()+1, 0, 0, 0, 0, time.UTC)
	return false, next.Sub(at), nil
}

// RefundJob takes back the count of a check accepted at the given time
// (its CreatedAt) that the server failed to check: the count of the day
// it was accepted on, which need not be today. It is the jobs manager's
// Options.Refund. Errors are logged.
func (g *Guard) RefundJob(ctx context.Context, tenantID int64, accepted time.Time) {
	if g == nil {
		return
	}
	if err := g.db.RefundDailyCheckOn(context.WithoutCancel(ctx), tenantID, accepted); err != nil {
		g.log.Error("refunding a daily check", "tenant_id", tenantID, "error", err.Error())
	}
}

// Usage is what a tenant uses now, for the panels.
type Usage struct {
	Limits store.Limits
	// Running are the checks running (with Share and a limit of checks
	// at once: on every gateway); Today the checks counted today
	// (UTC); Left the requests the tenant may make now (-1: no limit).
	Running, Today, Left int
}

// Usage returns the tenant's usage.
func (g *Guard) Usage(ctx context.Context, tenantID int64) (Usage, error) {
	if g == nil {
		return Usage{Left: -1}, nil
	}
	today, err := g.db.DailyChecks(ctx, tenantID)
	l, running := g.Limits(tenantID), g.Running(tenantID)
	// Shared with a limit: the checks of every gateway (ShareSlot).
	if g.shared && l.Concurrent > 0 {
		if n, err := g.db.Slots(ctx, tenantID); err == nil {
			running = max(running, n)
		}
	}
	return Usage{Limits: l, Running: running, Today: today, Left: g.Left(tenantID)}, err
}

// RetryAfter is d as the seconds of a Retry-After header, at least 1.
func RetryAfter(d time.Duration) string {
	return strconv.Itoa(max(1, int(math.Ceil(d.Seconds()))))
}

// Middleware answers 429 with Retry-After to the requests of a tenant
// (tenancy.FromContext) beyond its limit a minute, and bounds the body
// of its requests by its upload limit (413 at once if Content-Length is
// larger; readers of the body see an *http.MaxBytesError otherwise).
// Requests without a tenant pass.
func (g *Guard) Middleware(next http.Handler) http.Handler {
	if g == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := tenancy.FromContext(r.Context())
		if t == nil {
			next.ServeHTTP(w, r)
			return
		}
		if ok, wait := g.Allow(t.ID); !ok {
			httpx.AddLogAttrs(r.Context(), slog.Bool("rate_limited", true))
			g.refusals.Inc("rate")
			w.Header().Set("Retry-After", RetryAfter(wait))
			httpx.Error(w, http.StatusTooManyRequests, "tenant_rate_limited",
				"too many requests of this tenant: at most "+strconv.Itoa(g.Limits(t.ID).PerMinute)+" a minute")
			return
		}
		if max := g.Limits(t.ID).MaxUpload; max > 0 && r.Body != nil && r.Body != http.NoBody {
			if r.ContentLength > max {
				g.refusals.Inc("upload")
				httpx.Error(w, http.StatusRequestEntityTooLarge, "too_large",
					"the request is larger than "+strconv.FormatInt(max, 10)+" bytes, the upload limit of this tenant")
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, max)
		}
		next.ServeHTTP(w, r)
	})
}

// Refusal is why a check was not admitted: a code for the API's error
// body, and when to try again.
type Refusal struct {
	Code    string // daily_quota or too_many_checks
	Message string
	Retry   time.Duration
}

// Admit admits a check of the tenant: it takes a check slot (refused if
// the tenant has Limits.Concurrent checks running) and counts it today
// (refused if the daily quota is used up). The slot is taken first, in
// memory, so a tenant at its limit of checks at once that keeps asking
// costs no write to the database (a count and its refund) and no check
// of another request is refused for the quota by a count taken back a
// moment later. If admitted, done must be called when the check ends;
// refund says whether the server failed to do it, which takes the count
// back from the day it was accepted.
func (g *Guard) Admit(ctx context.Context, tenantID int64, slot bool) (done func(refund bool), no *Refusal, err error) {
	if g == nil {
		return func(bool) {}, nil, nil
	}
	return g.AdmitAt(ctx, tenantID, slot, g.now())
}

// Now is the time of the guard's clock, the zero time for a nil Guard.
func (g *Guard) Now() time.Time {
	if g == nil {
		return time.Time{}
	}
	return g.now()
}

// AdmitAt is Admit of a check accepted at the given time (Now): the day
// it is counted on, and taken back from. A job keeps that time as its
// CreatedAt (jobs.Submission.Accepted), so the refund of a job the
// server failed finds the same day even if the job was stored after
// midnight.
func (g *Guard) AdmitAt(ctx context.Context, tenantID int64, slot bool, at time.Time) (done func(refund bool), no *Refusal, err error) {
	if g == nil {
		return func(bool) {}, nil, nil
	}
	if slot && !g.Acquire(tenantID) {
		g.refusals.Inc("too_many_checks")
		return nil, &Refusal{Code: "too_many_checks", Retry: time.Second,
			Message: "this tenant has " + strconv.Itoa(g.Limits(tenantID).Concurrent) + " checks running, its limit; try again in a moment"}, nil
	}
	if slot && !g.ShareSlot(ctx, tenantID) {
		g.Release(tenantID)
		g.refusals.Inc("too_many_checks")
		return nil, &Refusal{Code: "too_many_checks", Retry: time.Second,
			Message: "this tenant has " + strconv.Itoa(g.Limits(tenantID).Concurrent) + " checks running, its limit; try again in a moment"}, nil
	}
	release := func() {
		if slot {
			g.Release(tenantID)
		}
	}
	// The check is counted on the day it is accepted, and taken back
	// from that day, even if it ends after midnight.
	ok, wait, err := g.TakeDaily(ctx, tenantID, at)
	if err != nil {
		release()
		return nil, nil, err
	}
	if !ok {
		release()
		g.refusals.Inc("daily_quota")
		return nil, &Refusal{Code: "daily_quota", Retry: wait,
			Message: "the daily quota of " + strconv.Itoa(g.Limits(tenantID).DailyQuota) + " checks of this tenant is used up; try again tomorrow (UTC)"}, nil
	}
	return func(refund bool) {
		release()
		if refund {
			g.RefundJob(ctx, tenantID, at)
		}
	}, nil, nil
}
