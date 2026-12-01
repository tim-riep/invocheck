package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

func TestLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(3, time.Minute)
	l.Now = func() time.Time { return now }
	for i := range 3 {
		if !l.Allow("a") {
			t.Fatalf("attempt %d refused", i)
		}
	}
	if l.Allow("a") {
		t.Fatal("fourth attempt allowed")
	}
	if !l.Allow("b") {
		t.Fatal("other key refused")
	}
	now = now.Add(time.Minute)
	if !l.Allow("a") || l.Allow("a") {
		t.Fatal("refill is not one per minute")
	}
	l.Reset("a")
	if !l.Allow("a") {
		t.Fatal("reset did not refill")
	}
}

// The periodic clean-up forgets the full buckets, but not the one of the
// attempt it runs in: a key's attempt that falls on it is charged like any
// other, and the buckets in use are kept.
func TestLimiterForget(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(1, time.Hour)
	l.Now = func() time.Time { return now }
	for i := range 1023 {
		if !l.Allow(fmt.Sprint("k", i)) {
			t.Fatalf("first attempt of k%d refused", i)
		}
	}
	// The 1024th attempt runs the clean-up.
	if !l.Allow("x") {
		t.Fatal("first attempt of x refused")
	}
	if l.Allow("x") {
		t.Fatal("second attempt of x allowed: the clean-up forgot the bucket of its own attempt")
	}
	if l.Allow("k0") {
		t.Fatal("a spent bucket was forgotten")
	}
	// An hour later every bucket is full again and the next clean-up
	// forgets them.
	now = now.Add(time.Hour)
	for i := range 1024 {
		l.Allow(fmt.Sprint("y", i%2))
	}
	l.mu.Lock()
	n := len(l.buckets)
	l.mu.Unlock()
	if n > 2 {
		t.Fatalf("%d buckets kept after the clean-up, want at most 2", n)
	}
}

func TestLimitPerKey(t *testing.T) {
	now := time.Unix(1000, 0)
	h := LimitPerKey(2, func() time.Time { return now })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	do := func(id int64) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/v1/check", nil)
		if id != 0 {
			r = r.WithContext(context.WithValue(r.Context(), keyCtx{}, &store.APIKey{ID: id}))
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	for i := range 2 {
		if c := do(1).Code; c != 204 {
			t.Fatalf("request %d: %d", i, c)
		}
	}
	rec := do(1)
	if rec.Code != 429 || rec.Header().Get("Retry-After") != "30" || !strings.Contains(rec.Body.String(), "rate_limited") {
		t.Fatalf("third request: %d %q %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body.String())
	}
	if c := do(2).Code; c != 204 {
		t.Fatalf("another key is limited: %d", c)
	}
	if c := do(0).Code; c != 204 {
		t.Fatalf("a request without key is limited: %d", c)
	}
	now = now.Add(30 * time.Second)
	if do(1).Code != 204 || do(1).Code != 429 {
		t.Fatal("the bucket does not refill one every 30s")
	}

	next := http.NotFoundHandler()
	if got := LimitPerKey(0, nil)(next); reflect.ValueOf(got).Pointer() != reflect.ValueOf(next).Pointer() {
		t.Fatal("0 does not switch the limit off")
	}
}

// rates is a RateStore in memory: fixed windows of the store's kind,
// without the clock (one window), or failing.
type rates struct {
	n    map[string]int
	fail bool
}

func (r *rates) TakeRate(_ context.Context, key string, _ time.Duration, limit int) (bool, time.Duration, error) {
	if r.fail {
		return false, 0, fmt.Errorf("database down")
	}
	if r.n[key] >= limit {
		return false, time.Second, nil
	}
	r.n[key]++
	return true, 0, nil
}

func (r *rates) ResetRate(_ context.Context, key string) error {
	delete(r.n, key)
	return nil
}

// A reset (a successful login) forgets the key's shared count too, so a
// user who logs in Burst times in a window is not refused the next time.
func TestLimiterSharedReset(t *testing.T) {
	shared := &rates{n: map[string]int{}}
	a, b := NewLimiter(2, time.Minute), NewLimiter(2, time.Minute)
	a.Shared, a.Name = shared, "login"
	b.Shared, b.Name = shared, "login"
	for i := range 5 {
		l := []*Limiter{a, b}[i%2]
		if !l.Allow("u") {
			t.Fatalf("login %d refused", i)
		}
		l.Reset("u")
	}
	if !a.Allow("u") || !b.Allow("u") || a.Allow("u") {
		t.Fatalf("without resets the burst holds across both: %v", shared.n)
	}
}

// Limiters of two gateways sharing a store allow a key's burst once
// between them; a failing store lets the local bucket decide.
func TestLimiterShared(t *testing.T) {
	shared := &rates{n: map[string]int{}}
	a, b := NewLimiter(3, time.Minute), NewLimiter(3, time.Minute)
	a.Shared, a.Name = shared, "login"
	b.Shared, b.Name = shared, "login"
	allowed := 0
	for range 3 {
		for _, l := range []*Limiter{a, b} {
			if l.Allow("x") {
				allowed++
			}
		}
	}
	if allowed != 3 {
		t.Fatalf("%d attempts allowed by two gateways, want 3", allowed)
	}
	if shared.n["login:x"] != 3 {
		t.Fatalf("shared counts %v", shared.n)
	}
	shared.fail = true
	c := NewLimiter(1, time.Minute)
	c.Shared = shared
	if !c.Allow("y") || c.Allow("y") {
		t.Fatal("with the store down the local bucket decides")
	}
}

func TestLimitPerKeyShared(t *testing.T) {
	shared := &rates{n: map[string]int{}}
	h1 := LimitPerKeyShared(2, nil, shared)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	h2 := LimitPerKeyShared(2, nil, shared)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	codes := []int{}
	for _, h := range []http.Handler{h1, h2, h1} {
		r := httptest.NewRequest("GET", "/", nil)
		r = r.WithContext(context.WithValue(r.Context(), keyCtx{}, &store.APIKey{ID: 7}))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		codes = append(codes, w.Code)
	}
	if fmt.Sprint(codes) != "[200 200 429]" {
		t.Fatalf("codes %v", codes)
	}
}
