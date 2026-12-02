package limits

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/metrics"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

func setup(t *testing.T, l store.Limits) (*Guard, *store.DB, int64, *time.Time) {
	t.Helper()
	ctx := context.Background()
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	db.Now = func() time.Time { return now }
	tn, err := db.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetTenantLimits(ctx, tn.ID, l); err != nil {
		t.Fatal(err)
	}
	return New(db, nil, nil), db, tn.ID, &now
}

func TestAllow(t *testing.T) {
	g, _, id, now := setup(t, store.Limits{PerMinute: 3})
	for range 3 {
		if ok, _ := g.Allow(id); !ok {
			t.Fatal("burst refused")
		}
	}
	ok, wait := g.Allow(id)
	if ok || wait != 20*time.Second {
		t.Fatalf("over the limit: %v %s", ok, wait)
	}
	if g.Left(id) != 0 {
		t.Fatalf("left %d", g.Left(id))
	}
	*now = now.Add(20 * time.Second)
	if ok, _ := g.Allow(id); !ok {
		t.Fatal("refilled token refused")
	}
	if ok, _ := g.Allow(id + 1); !ok { // a tenant without limits
		t.Fatal("unknown tenant refused")
	}
}

func TestAdmit(t *testing.T) {
	g, db, id, now := setup(t, store.Limits{Concurrent: 1, DailyQuota: 2})
	ctx := context.Background()
	done, no, err := g.Admit(ctx, id, true)
	if err != nil || no != nil {
		t.Fatalf("first: %v %v", no, err)
	}
	_, no, _ = g.Admit(ctx, id, true)
	if no == nil || no.Code != "too_many_checks" {
		t.Fatalf("second at once: %+v", no)
	}
	if n, _ := db.DailyChecks(ctx, id); n != 1 {
		t.Fatalf("a refused check counted: %d", n)
	}
	done(true) // the server failed: refunded
	if g.Running(id) != 0 {
		t.Fatal("slot not released")
	}
	for range 2 {
		done, no, _ := g.Admit(ctx, id, false)
		if no != nil {
			t.Fatalf("within the quota: %+v", no)
		}
		done(false)
	}
	_, no, _ = g.Admit(ctx, id, false)
	if no == nil || no.Code != "daily_quota" || no.Retry != 12*time.Hour {
		t.Fatalf("over the quota: %+v", no)
	}
	u, err := g.Usage(ctx, id)
	if err != nil || u.Today != 2 || u.Running != 0 || u.Limits.DailyQuota != 2 || u.Left != -1 {
		t.Fatalf("usage %+v %v", u, err)
	}
	// A change of the limits applies after CacheFor.
	if err := db.SetTenantLimits(ctx, id, store.Limits{DailyQuota: 3}); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(CacheFor)
	if _, no, _ = g.Admit(ctx, id, false); no != nil {
		t.Fatalf("raised quota: %+v", no)
	}
}

func TestMiddleware(t *testing.T) {
	g, _, id, _ := setup(t, store.Limits{PerMinute: 2, MaxUpload: 10})
	h := g.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			var mbe *http.MaxBytesError
			if errors.As(err, &mbe) {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				return
			}
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	req := func(body string, chunked bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/v1/check", strings.NewReader(body))
		if chunked {
			r.ContentLength = -1
		}
		r = r.WithContext(tenancy.WithTenant(r.Context(), &tenancy.Tenant{ID: id, Slug: "acme"}))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := req("01234567890", false); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("too large by Content-Length: %d", w.Code)
	}
	if w := req("01234567890", true); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("too large without Content-Length: %d", w.Code)
	}
	if w := req("x", false); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "30" {
		t.Fatalf("over the rate: %d %q", w.Code, w.Header().Get("Retry-After"))
	}
}

func TestNilGuard(t *testing.T) {
	var g *Guard
	if ok, _ := g.Allow(1); !ok || !g.Acquire(1) {
		t.Fatal("nil guard refused")
	}
	done, no, err := g.Admit(context.Background(), 1, true)
	if no != nil || err != nil {
		t.Fatal("nil guard refused a check")
	}
	done(true)
	if u, _ := g.Usage(context.Background(), 1); u.Left != -1 {
		t.Fatalf("usage %+v", u)
	}
}

func TestInstrument(t *testing.T) {
	g, _, id, _ := setup(t, store.Limits{PerMinute: 1, DailyQuota: 1})
	r := metrics.NewRegistry()
	g.Instrument(r)
	g.Allow(id)
	h := g.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	req := httptest.NewRequest("GET", "/api/v1/jobs", nil)
	h.ServeHTTP(httptest.NewRecorder(), req.WithContext(tenancy.WithTenant(req.Context(), &tenancy.Tenant{ID: id})))
	ctx := context.Background()
	g.Admit(ctx, id, false)
	g.Admit(ctx, id, false)
	var b strings.Builder
	if err := r.Write(ctx, &b); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		`invocheck_tenant_limit_refusals_total{limit="rate"} 1`,
		`invocheck_tenant_limit_refusals_total{limit="daily_quota"} 1`,
		`invocheck_tenant_limit_refusals_total{limit="upload"} 0`,
	} {
		if !strings.Contains(b.String(), s) {
			t.Errorf("no %s in\n%s", s, b.String())
		}
	}
}

// A default replaces each limit the tenant has not set.
// A check refused for want of a slot touches neither the database nor
// the quota: a closed database does not fail it, and a check refused for
// the quota gives its slot back.
func TestAdmitSlotFirst(t *testing.T) {
	g, db, id, _ := setup(t, store.Limits{Concurrent: 1, DailyQuota: 1})
	ctx := context.Background()
	done, no, err := g.Admit(ctx, id, true)
	if err != nil || no != nil {
		t.Fatalf("first: %v %v", no, err)
	}
	done(false)
	// The quota is used up: refused, and the slot is free again.
	if _, no, err = g.Admit(ctx, id, true); err != nil || no == nil || no.Code != "daily_quota" {
		t.Fatalf("over the quota: %+v %v", no, err)
	}
	if g.Running(id) != 0 {
		t.Fatal("a check refused for the quota kept its slot")
	}
	if !g.Acquire(id) {
		t.Fatal("slot not free")
	}
	db.Close()
	if _, no, err = g.Admit(ctx, id, true); err != nil || no == nil || no.Code != "too_many_checks" {
		t.Fatalf("at the limit of checks at once: %+v %v", no, err)
	}
	// A database error gives the slot back too.
	g.Release(id)
	if _, _, err = g.Admit(ctx, id, true); err == nil {
		t.Fatal("no error from a closed database")
	}
	if g.Running(id) != 0 {
		t.Fatal("a check not admitted for an error kept its slot")
	}
}

func TestDefaults(t *testing.T) {
	g, _, id, _ := setup(t, store.Limits{Concurrent: 5})
	g.SetDefaults(store.Limits{Concurrent: 2, DailyQuota: 10})
	if l := g.Limits(id); l != (store.Limits{Concurrent: 5, DailyQuota: 10}) {
		t.Fatalf("limits %+v", l)
	}
	if l := g.Limits(id + 1); l.Concurrent != 2 { // a tenant without limits (cached as none)
		t.Fatalf("defaults %+v", l)
	}
	if u, _ := g.Usage(context.Background(), id); u.Limits.DailyQuota != 10 {
		t.Fatalf("usage %+v", u)
	}
}

// A check accepted before midnight that the server fails after it is
// taken back from the day it was accepted, not from the new day.
func TestAdmitRefundAcrossMidnight(t *testing.T) {
	g, db, id, now := setup(t, store.Limits{DailyQuota: 5})
	ctx := context.Background()
	*now = time.Date(2026, 5, 1, 23, 59, 59, 0, time.UTC)
	done, no, err := g.Admit(ctx, id, true)
	if err != nil || no != nil {
		t.Fatalf("admit: %v %v", no, err)
	}
	*now = now.Add(2 * time.Second) // the next day
	other, no, err := g.Admit(ctx, id, false)
	if err != nil || no != nil {
		t.Fatalf("admit after midnight: %v %v", no, err)
	}
	other(false)
	done(true) // failed by the server: refunded from May 1
	if n, _ := db.DailyChecks(ctx, id); n != 1 {
		t.Fatalf("today's count %d, want 1 (the check of today stays counted)", n)
	}
	*now = time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	if n, _ := db.DailyChecks(ctx, id); n != 0 {
		t.Fatalf("May 1 count %d, want 0 (refunded)", n)
	}
}

// AdmitAt counts the check on the day of the time given, not of the
// clock: the API takes the time once (Now) and creates the job with it,
// so the refund of the job (RefundJob with its CreatedAt, in seconds)
// finds that day even if the job was stored after midnight.
func TestAdmitAtAcceptedTime(t *testing.T) {
	g, db, id, now := setup(t, store.Limits{DailyQuota: 5})
	ctx := context.Background()
	*now = time.Date(2026, 5, 1, 23, 59, 59, 900_000_000, time.UTC)
	at := g.Now()
	*now = now.Add(time.Second) // stored the next day
	done, no, err := g.AdmitAt(ctx, id, false, at)
	if err != nil || no != nil {
		t.Fatalf("admit: %v %v", no, err)
	}
	done(false)
	if n, _ := db.DailyChecks(ctx, id); n != 0 {
		t.Fatalf("May 2 count %d, want 0 (counted on May 1)", n)
	}
	g.RefundJob(ctx, id, at.Truncate(time.Second))
	*now = time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	if n, _ := db.DailyChecks(ctx, id); n != 0 {
		t.Fatalf("May 1 count %d, want 0 (refunded)", n)
	}
	var nilGuard *Guard
	if !nilGuard.Now().IsZero() {
		t.Error("a nil guard's Now is not the zero time")
	}
}

// Two gateways' guards on one database with Share together allow the
// tenant's requests a minute, not twice them; the next window allows
// again.
func TestAllowShared(t *testing.T) {
	g1, db, id, now := setup(t, store.Limits{PerMinute: 4})
	*now = time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC) // a window's start
	g2 := New(db, nil, nil)
	g1.Share()
	g2.Share()
	allowed := 0
	for i := range 8 {
		g := g1
		if i%2 == 1 {
			g = g2
		}
		if ok, _ := g.Allow(id); ok {
			allowed++
		}
	}
	if allowed != 4 {
		t.Fatalf("%d requests allowed by two gateways, want 4", allowed)
	}
	ok, wait := g1.Allow(id)
	if ok || wait <= 0 || wait > time.Minute {
		t.Fatalf("over the shared limit: %v %s", ok, wait)
	}
	*now = now.Add(time.Minute)
	if ok, _ := g2.Allow(id); !ok {
		t.Fatal("the next window refused")
	}
	// Without Share each gateway counts on its own.
	g3, g4 := New(db, nil, nil), New(db, nil, nil)
	allowed = 0
	for range 4 {
		for _, g := range []*Guard{g3, g4} {
			if ok, _ := g.Allow(id); ok {
				allowed++
			}
		}
	}
	if allowed != 8 {
		t.Fatalf("%d allowed by two unshared gateways, want 8", allowed)
	}
}

// Two gateways' guards on one database with Share together run the
// tenant's checks at once, not twice them; a released slot is free on
// the other gateway; KeepSlots gives a stopping gateway's slots up.
func TestAdmitShared(t *testing.T) {
	ctx := context.Background()
	g1, db, id, _ := setup(t, store.Limits{Concurrent: 2})
	g2 := New(db, nil, nil)
	g1.Share()
	g2.Share()
	g1.holder, g2.holder = "gw1", "gw2"
	d1, no, err := g1.Admit(ctx, id, true)
	if err != nil || no != nil {
		t.Fatal(no, err)
	}
	d2, no, err := g2.Admit(ctx, id, true)
	if err != nil || no != nil {
		t.Fatal(no, err)
	}
	if u, err := g1.Usage(ctx, id); err != nil || u.Running != 2 {
		t.Fatalf("usage on one gateway: %+v %v, want 2 running", u, err)
	}
	if _, no, err := g1.Admit(ctx, id, true); err != nil || no == nil || no.Code != "too_many_checks" {
		t.Fatalf("a third check at once was admitted: %v %v", no, err)
	}
	if g1.Running(id) != 1 {
		t.Fatalf("the refused check kept its slot in memory: %d", g1.Running(id))
	}
	d2(false)
	d3, no, err := g1.Admit(ctx, id, true)
	if err != nil || no != nil {
		t.Fatal("the slot given back on the other gateway is not free:", no, err)
	}
	if n, _ := db.Slots(ctx, id); n != 2 {
		t.Fatalf("%d slots in the database, want 2", n)
	}
	d1(false)
	d3(false)
	if n, _ := db.Slots(ctx, id); n != 0 {
		t.Fatalf("%d slots in the database after the checks, want 0", n)
	}
	// A gateway that stops gives its slots up.
	d4, _, _ := g2.Admit(ctx, id, true)
	kctx, stop := context.WithCancel(ctx)
	kept := make(chan struct{})
	go func() { g2.KeepSlots(kctx); close(kept) }()
	stop()
	<-kept
	if n, _ := db.Slots(ctx, id); n != 0 {
		t.Fatalf("%d slots after the stop, want 0", n)
	}
	d4(false)
	// Without a limit nothing is counted in the database.
	if err := db.SetTenantLimits(ctx, id, store.Limits{}); err != nil {
		t.Fatal(err)
	}
	g1.Set(id, store.Limits{})
	d5, no, err := g1.Admit(ctx, id, true)
	if err != nil || no != nil {
		t.Fatal(no, err)
	}
	if n, _ := db.Slots(ctx, id); n != 0 {
		t.Fatalf("%d slots without a limit", n)
	}
	d5(false)
}

// A check slot taken while a renewal of the slots is under way is not
// overwritten by the renewal's older count.
func TestRenewSlotsOrdered(t *testing.T) {
	ctx := context.Background()
	g, db, id, _ := setup(t, store.Limits{Concurrent: 3})
	g.Share()
	d1, no, err := g.Admit(ctx, id, true)
	if err != nil || no != nil {
		t.Fatal(no, err)
	}
	admitted := make(chan func(bool), 1)
	g.renewHook = func() {
		// A second check is admitted after the renewal's snapshot.
		go func() {
			d, no, err := g.Admit(ctx, id, true)
			if err != nil || no != nil {
				t.Error(no, err)
			}
			admitted <- d
		}()
		time.Sleep(50 * time.Millisecond)
	}
	g.renewSlots(ctx)
	g.renewHook = nil
	d2 := <-admitted
	if n, _ := db.Slots(ctx, id); n != 2 {
		t.Fatalf("%d slots in the database with two checks running, want 2", n)
	}
	d1(false)
	d2(false)
	if n, _ := db.Slots(ctx, id); n != 0 {
		t.Fatalf("%d slots after the checks, want 0", n)
	}
}

// A tenant's limits that cannot be read again (the database out of reach
// for a moment) stay those read last, not the platform's defaults
// (review BF2).
func TestLimitsKeptOnError(t *testing.T) {
	_, db, id, _ := setup(t, store.Limits{Concurrent: 5, DailyQuota: 100})
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	g := New(db, func() time.Time { return now }, nil)
	g.SetDefaults(store.Limits{Concurrent: 1, DailyQuota: 10})
	want := store.Limits{Concurrent: 5, DailyQuota: 100}
	if l := g.Limits(id); l != want {
		t.Fatalf("limits %+v, want %+v", l, want)
	}
	db.Close()
	now = now.Add(2 * CacheFor)
	if l := g.Limits(id); l != want {
		t.Errorf("limits with the database closed %+v, want those read last %+v", l, want)
	}
	if l := g.Limits(id + 1); l.Concurrent != 1 {
		t.Errorf("limits of a tenant never read %+v, want the defaults", l)
	}
}

// A read of the limits that the database holds up ends after
// limitsTimeout with the limits read last: every request of the tenant
// waits for it. PostgreSQL only, where a table lock holds a read up
// (SQLite's readers in WAL mode are never held up).
func TestLimitsReadBounded(t *testing.T) {
	if !storetest.Postgres() {
		t.Skip("a read held up needs PostgreSQL's table lock")
	}
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "main.db")
	db, err := storetest.Open(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	db.Now = func() time.Time { return now }
	tn, err := db.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	want := store.Limits{Concurrent: 1, MaxUpload: 1000}
	if err := db.SetTenantLimits(ctx, tn.ID, want); err != nil {
		t.Fatal(err)
	}
	g := New(db, nil, nil)
	g.SetDefaults(store.Limits{Concurrent: 5})
	if l := g.Limits(tn.ID); l != want {
		t.Fatalf("limits %+v", l)
	}
	dsn, err := storetest.DSN(t, path)
	if err != nil {
		t.Fatal(err)
	}
	other, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	tx, err := other.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `LOCK TABLE tenants IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	now = now.Add(CacheFor + time.Second)
	start := time.Now()
	l := g.Limits(tn.ID)
	if d := time.Since(start); d > limitsTimeout+3*time.Second {
		t.Fatalf("the read took %v", d)
	}
	if l != want {
		t.Fatalf("limits %+v, want those read last %+v", l, want)
	}
}

// The slots of the jobs manager's claims (Guard.Claims) take the limits
// read last without waiting for the database, inside the claim's
// transaction, and read them again in the background (review BH2).
func TestClaimSlotsReadInBackground(t *testing.T) {
	_, db, id, _ := setup(t, store.Limits{Concurrent: 1})
	var clock atomic.Int64
	clock.Store(time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC).Unix())
	g := New(db, func() time.Time { return time.Unix(clock.Load(), 0) }, nil)
	cs := g.Claims()
	woken := make(chan struct{}, 1)
	g.OnRelease(func() {
		select {
		case woken <- struct{}{}:
		default:
		}
	})
	// A tenant never read is passed over while its limits are read in
	// the background, and the jobs manager is woken once they are
	// (review BI1).
	if cs.Acquire(id) {
		t.Fatal("a slot of a tenant whose limits were never read")
	}
	select {
	case <-woken:
	case <-time.After(5 * time.Second):
		t.Fatal("not woken after the limits were read")
	}
	if !cs.Acquire(id) {
		t.Fatal("the first slot was refused")
	}
	if cs.Acquire(id) {
		t.Fatal("a second slot past the limit of 1")
	}
	cs.Release(id)
	if err := db.SetTenantLimits(context.Background(), id, store.Limits{Concurrent: 2}); err != nil {
		t.Fatal(err)
	}
	reading, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	g.readHook = func() {
		once.Do(func() { close(reading) })
		<-release
	}
	clock.Add(int64(CacheFor/time.Second) + 1)
	got := make(chan bool, 1)
	go func() { got <- cs.Acquire(id) }()
	select {
	case ok := <-got:
		if !ok {
			t.Fatal("the slot was refused")
		}
	case <-time.After(time.Second):
		close(release)
		t.Fatal("Acquire of a claim waited for the database")
	}
	// The limits read last (1) still hold until the read in the
	// background is done.
	if cs.Acquire(id) {
		t.Fatal("a second slot before the limits were read again")
	}
	<-reading
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for !cs.Acquire(id) {
		if time.Now().After(deadline) {
			t.Fatal("the limits read in the background (2) did not apply")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cs.Release(id)
	cs.Release(id)
}

// A claim does not wait for the first read of a tenant's limits either:
// the tenant is passed over until the read in the background is done
// (review BI1).
func TestClaimSlotsFirstReadInBackground(t *testing.T) {
	_, db, id, _ := setup(t, store.Limits{Concurrent: 1})
	g := New(db, nil, nil)
	reading, release := make(chan struct{}), make(chan struct{})
	g.readHook = func() {
		close(reading)
		<-release
	}
	woken := make(chan struct{}, 1)
	g.OnRelease(func() {
		select {
		case woken <- struct{}{}:
		default:
		}
	})
	cs := g.Claims()
	got := make(chan bool, 1)
	go func() { got <- cs.Acquire(id) }()
	select {
	case ok := <-got:
		if ok {
			t.Fatal("a slot before the limits were read")
		}
	case <-time.After(time.Second):
		close(release)
		t.Fatal("Acquire of a claim waited for the first read of the limits")
	}
	<-reading
	// Read once at a time: a second claim meanwhile is passed over too.
	if cs.Acquire(id) {
		t.Fatal("a slot while the limits are being read")
	}
	close(release)
	select {
	case <-woken:
	case <-time.After(5 * time.Second):
		t.Fatal("not woken after the limits were read")
	}
	if !cs.Acquire(id) {
		t.Fatal("the slot was refused after the limits were read")
	}
	if cs.Acquire(id) {
		t.Fatal("a second slot past the tenant's limit of 1")
	}
	cs.Release(id)
}
