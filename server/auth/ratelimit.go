package auth

import (
	"sync"
	"time"
)

// Limiter is a set of token buckets by key, in memory: each key may do
// Burst attempts at once and gets one more every Every. Buckets that are
// full again are forgotten, so the map stays small.
type Limiter struct {
	Burst int
	Every time.Duration
	// Now is the clock (nil: time.Now).
	Now func() time.Time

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
	b := l.buckets[key]
	if b == nil {
		b = &bucket{tokens: float64(l.Burst), at: now}
		l.buckets[key] = b
	}
	l.refill(b, now)
	if l.seen++; l.seen%1024 == 0 {
		l.forget(now)
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// Reset fills the bucket of key again (after a successful login).
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.buckets, key)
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
