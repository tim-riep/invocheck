package auth

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
)

// RateStore counts requests by key in fixed windows shared by every
// process on the database (store.DB.TakeRate, HA milestone H4).
type RateStore interface {
	TakeRate(ctx context.Context, key string, window time.Duration, limit int) (ok bool, retry time.Duration, err error)
}

// RateResetter is a RateStore that can forget the counts of a key
// (store.DB.ResetRate), for Limiter.Reset.
type RateResetter interface {
	ResetRate(ctx context.Context, key string) error
}

// rateTimeout bounds a shared count; past it, or on any error of the
// database, the request is let through (the local bucket still holds).
const rateTimeout = 2 * time.Second

// Limiter is a set of token buckets by key, in memory: each key may do
// Burst attempts at once and gets one more every Every. Buckets that are
// full again are forgotten, so the map stays small.
//
// With Shared, an attempt the local bucket allows is also counted in the
// shared store, Burst attempts in a window of Burst × Every under the key
// Name:key, so several gateways together allow about what one does (up
// to twice Burst across the edge of two windows). The local bucket stays
// in front: an abusive client is refused without a database round trip.
type Limiter struct {
	Burst int
	Every time.Duration
	// Now is the clock (nil: time.Now).
	Now func() time.Time
	// Shared, if set, counts the attempts across processes; Name
	// prefixes its keys.
	Shared RateStore
	Name   string

	mu      sync.Mutex
	buckets map[string]*bucket
	seen    int
}

type bucket struct {
	tokens float64
	at     time.Time
}

// NewLimiter returns a limiter of burst attempts that refills one every
// every.
func NewLimiter(burst int, every time.Duration) *Limiter {
	return &Limiter{Burst: burst, Every: every}
}

func (l *Limiter) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

// Allow takes a token of key and reports whether there was one.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if l.buckets == nil {
		l.buckets = map[string]*bucket{}
	}
	// The clean-up runs before the key's bucket is taken: run after, it
	// could forget that bucket (full before this attempt) and the
	// attempt would be charged to a bucket no longer in the map.
	if l.seen++; l.seen%1024 == 0 {
		l.forget(now)
	}
	b := l.buckets[key]
	if b == nil {
		b = &bucket{tokens: float64(l.Burst), at: now}
		l.buckets[key] = b
	}
	l.refill(b, now)
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	if l.Shared == nil {
		return true
	}
	l.mu.Unlock()
	defer l.mu.Lock()
	return l.shared(key)
}

// shared counts an attempt of key in the shared store; l.mu is not held.
func (l *Limiter) shared(key string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), rateTimeout)
	defer cancel()
	ok, _, err := l.Shared.TakeRate(ctx, l.Name+":"+key, time.Duration(l.Burst)*l.Every, l.Burst)
	return ok || err != nil
}

// Reset fills the bucket of key again (after a successful login), and
// forgets its counts in the shared store: without that, every login (a
// successful one too) stayed counted there for the window, so a user who
// logged in Burst times in it was refused the next time, on every
// gateway, where a single node let them in.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	delete(l.buckets, key)
	l.mu.Unlock()
	if r, ok := l.Shared.(RateResetter); ok {
		ctx, cancel := context.WithTimeout(context.Background(), rateTimeout)
		defer cancel()
		r.ResetRate(ctx, l.Name+":"+key) // an error leaves the window's count
	}
}

func (l *Limiter) refill(b *bucket, now time.Time) {
	if l.Every > 0 {
		b.tokens += float64(now.Sub(b.at)) / float64(l.Every)
	}
	if b.tokens > float64(l.Burst) {
		b.tokens = float64(l.Burst)
	}
	b.at = now
}

func (l *Limiter) forget(now time.Time) {
	for k, b := range l.buckets {
		l.refill(b, now)
		if b.tokens >= float64(l.Burst) {
			delete(l.buckets, k)
		}
	}
}

// LimitPerKey answers 429 with Retry-After to the requests of an API key
// (as RequireAPIKey put it into the context) beyond perMinute a minute,
// with a burst of perMinute at once. Buckets are by key id, in memory of
// this process. perMinute <= 0 returns next unchanged; requests without a
// key in the context pass.
func LimitPerKey(perMinute int, now func() time.Time) func(http.Handler) http.Handler {
	return LimitPerKeyShared(perMinute, now, nil)
}

// LimitPerKeyShared is LimitPerKey whose counts are also shared by the
// processes on shared (nil: in memory only), as Limiter.Shared.
func LimitPerKeyShared(perMinute int, now func() time.Time, shared RateStore) func(http.Handler) http.Handler {
	if perMinute <= 0 {
		return func(next http.Handler) http.Handler { return next }
	}
	l := NewLimiter(perMinute, time.Minute/time.Duration(perMinute))
	l.Now = now
	l.Shared, l.Name = shared, "key"
	retry := strconv.Itoa(max(1, int((time.Minute/time.Duration(perMinute)+time.Second-1)/time.Second)))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if k := KeyFromContext(r.Context()); k != nil && !l.Allow(strconv.FormatInt(k.ID, 10)) {
				httpx.AddLogAttrs(r.Context(), slog.Bool("rate_limited", true))
				w.Header().Set("Retry-After", retry)
				httpx.Error(w, http.StatusTooManyRequests, "rate_limited",
					"too many requests with this API key: at most "+strconv.Itoa(perMinute)+" a minute")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
