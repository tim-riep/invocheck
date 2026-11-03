package httpx

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMiddleware(t *testing.T) {
	var logBuf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logBuf, nil))
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		AddLogAttrs(r.Context(), slog.String("tenant", "acme"))
		switch r.URL.Path {
		case "/panic":
			panic("boom")
		case "/read":
			if _, err := io.ReadAll(r.Body); err != nil {
				Error(w, http.StatusRequestEntityTooLarge, "too_large", err.Error())
				return
			}
		}
		w.Write([]byte(RequestID(r.Context())))
	}), log, 10)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/?secret=x", nil)
	req.Header.Set("X-Request-Id", "abc-123")
	h.ServeHTTP(rec, req)
	if rec.Body.String() != "abc-123" || rec.Header().Get("X-Request-Id") != "abc-123" {
		t.Errorf("request id: %q %q", rec.Body.String(), rec.Header().Get("X-Request-Id"))
	}
	line := logBuf.String()
	if !strings.Contains(line, `"tenant":"acme"`) || !strings.Contains(line, `"status":200`) || strings.Contains(line, "secret") {
		t.Errorf("log line %s", line)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Request-Id", "bad id\nwith newline")
	h.ServeHTTP(rec, req)
	if id := rec.Header().Get("X-Request-Id"); len(id) != 26 {
		t.Errorf("a bad request id is kept: %q", id)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/panic", nil))
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), `"internal"`) {
		t.Errorf("panic: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/read", strings.NewReader("more than ten bytes")))
	if rec.Code != 413 {
		t.Errorf("body limit: %d", rec.Code)
	}
}

func TestNewID(t *testing.T) {
	a, b := NewID(), NewID()
	if len(a) != 26 || a == b || strings.ToLower(a) != a {
		t.Errorf("%q %q", a, b)
	}
}
