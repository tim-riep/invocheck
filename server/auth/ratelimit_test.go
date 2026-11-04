package auth

import (
	"context"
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
