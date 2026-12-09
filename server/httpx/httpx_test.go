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

func TestRealClient(t *testing.T) {
	h := RealClient([]string{"10.0.0.0/8", "fd00::/8"})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(ClientAddr(r)))
	}))
	for _, c := range []struct{ remote, xff, want string }{
		{"203.0.113.5:1234", "", "203.0.113.5"},
		{"203.0.113.5:1234", "198.51.100.1", "203.0.113.5"}, // not a trusted peer: the header is ignored
		{"10.1.2.3:1234", "198.51.100.1", "198.51.100.1"},
		{"10.1.2.3:1234", "1.2.3.4, 198.51.100.1, 10.9.9.9", "198.51.100.1"}, // the client cannot spoof left of the proxy
		{"10.1.2.3:1234", "", "10.1.2.3"},
		{"10.1.2.3:1234", "garbage, 10.9.9.9", "10.9.9.9"}, // the trusted hop the proxy wrote
		{"10.1.2.3:1234", "10.9.9.9, garbage", "10.1.2.3"},
		{"10.1.2.3:1234", "fe80::1%\xff", "10.1.2.3"}, // a zone is no client's address
		{"10.1.2.3:1234", "198.51.100.1, fe80::1%a\x00b", "10.1.2.3"},
		{"[fd00::1]:1234", "2001:db8::7", "2001:db8::7"},
		// Every hop trusted (clients in a trusted network, behind the
		// proxy): the right-most, not the proxy, so the clients do not
		// share the proxy's login limits (BK1); not the left-most,
		// which the client sent itself and may choose freely (BL1).
		{"10.1.2.3:1234", "10.5.5.5", "10.5.5.5"},
		{"10.1.2.3:1234", "10.5.5.5, 10.9.9.9", "10.9.9.9"},
		{"10.1.2.3:1234", "10.66.6.6, 10.5.5.5", "10.5.5.5"},
		{"10.1.2.3:1234", "garbage, 10.5.5.5, 10.9.9.9", "10.9.9.9"},
		{"[fd00::1]:1234", "::ffff:10.5.5.6", "10.5.5.6"},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = c.remote
		if c.xff != "" {
			req.Header.Set("X-Forwarded-For", c.xff)
		}
		h.ServeHTTP(rec, req)
		if rec.Body.String() != c.want {
			t.Errorf("%s via %q: %q, want %q", c.remote, c.xff, rec.Body.String(), c.want)
		}
	}
	// A trusted network written IPv4-mapped holds the IPv4 proxy: the
	// addresses are unmapped before they are checked.
	mapped := RealClient([]string{"::ffff:10.0.0.0/104"})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(ClientAddr(r)))
	}))
	for _, remote := range []string{"10.1.2.3:1234", "[::ffff:10.1.2.3]:1234"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", "198.51.100.1")
		mapped.ServeHTTP(rec, req)
		if rec.Body.String() != "198.51.100.1" {
			t.Errorf("mapped trust, %s: %q, want the client behind the proxy", remote, rec.Body.String())
		}
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "192.0.2.1:9"
	if ClientAddr(req) != "192.0.2.1" {
		t.Errorf("without the middleware: %q", ClientAddr(req))
	}
}

func TestLimitKey(t *testing.T) {
	for in, want := range map[string]string{
		"192.0.2.1": "192.0.2.1", "::ffff:192.0.2.1": "192.0.2.1",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64", "x": "x",
	} {
		if got := LimitKey(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

// Beyond n large uploads at once the next one is refused with 503 at
// once; small bodies and GETs pass; a slot is free again after the
// request.
func TestLimitUploads(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	h := LimitUploads(1)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/block" {
			entered <- struct{}{}
			<-release
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	big := strings.Repeat("x", SmallBody+1)
	done := make(chan int)
	go func() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/block", strings.NewReader(big)))
		done <- rec.Code
	}()
	<-entered
	for _, c := range []struct {
		method, body string
		chunked      bool
		want         int
	}{
		{"POST", big, false, http.StatusServiceUnavailable},
		{"PUT", "small", true, http.StatusServiceUnavailable}, // no Content-Length
		{"POST", "small", false, http.StatusNoContent},
		{"GET", "", false, http.StatusNoContent},
	} {
		req := httptest.NewRequest(c.method, "/", strings.NewReader(c.body))
		if c.chunked {
			req.ContentLength = -1
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %d bytes chunked=%v: %d, want %d", c.method, len(c.body), c.chunked, rec.Code, c.want)
		}
		if c.want == http.StatusServiceUnavailable && (rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), `"busy"`)) {
			t.Errorf("503 without Retry-After or code: %v %s", rec.Header(), rec.Body.String())
		}
	}
	close(release)
	if code := <-done; code != http.StatusNoContent {
		t.Fatalf("blocked request: %d", code)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/", strings.NewReader(big)))
	if rec.Code != http.StatusNoContent {
		t.Errorf("after release: %d", rec.Code)
	}
	if LimitUploads(0)(http.NotFoundHandler()) == nil {
		t.Error("off must pass the handler through")
	}
}

// The requests of one key hold at most UploadShare of the slots: one
// tenant's slow uploads leave a slot to the others (review BH1).
func TestLimitUploadsShare(t *testing.T) {
	for n, want := range map[int]int{1: 1, 2: 1, 3: 2, 4: 3, 8: 6, 32: 24} {
		if got := UploadShare(n); got != want {
			t.Errorf("UploadShare(%d) = %d, want %d", n, got, want)
		}
	}
	entered, release := make(chan struct{}), make(chan struct{})
	h := LimitUploadsBy(4, func(r *http.Request) string { return r.Header.Get("X-Tenant") })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/block" {
			entered <- struct{}{}
			<-release
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	big := strings.Repeat("x", SmallBody+1)
	post := func(path, tenant string) int {
		req := httptest.NewRequest("POST", path, strings.NewReader(big))
		if tenant != "" {
			req.Header.Set("X-Tenant", tenant)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	done := make(chan int, 4)
	block := func(tenant string) {
		go func() { done <- post("/block", tenant) }()
		<-entered
	}
	for range UploadShare(4) {
		block("a")
	}
	if code := post("/", "a"); code != http.StatusServiceUnavailable {
		t.Errorf("tenant a past its share: %d, want 503", code)
	}
	if code := post("/", "b"); code != http.StatusNoContent {
		t.Errorf("tenant b while a holds its share: %d, want 204", code)
	}
	// The last slot taken by b, nobody gets one: neither b nor a request
	// without a key.
	block("b")
	if code := post("/", "c"); code != http.StatusServiceUnavailable {
		t.Errorf("tenant c with every slot held: %d, want 503", code)
	}
	if code := post("/", ""); code != http.StatusServiceUnavailable {
		t.Errorf("no key with every slot held: %d, want 503", code)
	}
	close(release)
	for range UploadShare(4) + 1 {
		if code := <-done; code != http.StatusNoContent {
			t.Errorf("blocked request: %d", code)
		}
	}
	if code := post("/", "a"); code != http.StatusNoContent {
		t.Errorf("tenant a after release: %d", code)
	}
}

func TestLogPath(t *testing.T) {
	var logBuf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logBuf, nil))
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}), log, 10)
	token := "ics_abcdefghijklmnopqrstuvwxyz234567abcdefghijklmnopqrst"
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/acme/share/"+token, nil))
	if line := logBuf.String(); strings.Contains(line, token) || !strings.Contains(line, `"path":"/acme/share/ics_abcdef..."`) {
		t.Errorf("the token of a share link is logged: %s", line)
	}
	for in, want := range map[string]string{
		"/api/v1/jobs/x":         "/api/v1/jobs/x",
		"/share/ics_abc":         "/share/ics_abc",
		"/share/ics_abcdefg/x":   "/share/ics_abcdef.../x",
		"/a/share/ics_abcdefghi": "/a/share/ics_abcdef...",
		"/a/submit/icu_abcdefgh": "/a/submit/icu_abcdef...",
		"/submit/icu_abc":        "/submit/icu_abc",
	} {
		if got := LogPath(in); got != want {
			t.Errorf("LogPath(%q) = %q, want %q", in, got, want)
		}
	}
}
