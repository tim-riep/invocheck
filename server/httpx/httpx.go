// Package httpx is the HTTP plumbing of the server: the http.Server with
// its timeouts, middleware for request ids, logging, panics and body
// limits, JSON errors, /healthz and graceful shutdown.
package httpx

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"runtime/debug"
	"time"

	"github.com/tim-riep/invocheck/server/config"
)

// NewServer returns an http.Server for h with the timeouts of c.
func NewServer(c config.HTTP, h http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              c.Listen,
		Handler:           h,
		ReadHeaderTimeout: c.ReadHeaderTimeout.D(),
		ReadTimeout:       c.ReadTimeout.D(),
		WriteTimeout:      c.WriteTimeout.D(),
		IdleTimeout:       c.IdleTimeout.D(),
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

// Serve serves on ln until ctx is done, then shuts down: it stops
// accepting, waits up to grace for the requests in flight, and returns.
func Serve(ctx context.Context, srv *http.Server, ln net.Listener, grace time.Duration) error {
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	err := srv.Shutdown(sctx)
	if errors.Is(err, context.DeadlineExceeded) {
		srv.Close()
	}
	if serr := <-errc; !errors.Is(serr, http.ErrServerClosed) && err == nil {
		err = serr
	}
	return err
}

// NewID returns a random id of 128 bits, 26 characters of lower case base32.
func NewID() string {
	var b [16]byte
	rand.Read(b[:])
	return idEncoding.EncodeToString(b[:])
}

var idEncoding = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

type ctxKey int

const (
	keyRequestID ctxKey = iota
	keyLogAttrs
)

// RequestID returns the id of the request of ctx.
func RequestID(ctx context.Context) string {
	s, _ := ctx.Value(keyRequestID).(string)
	return s
}

// AddLogAttrs adds attributes to the log line of the request of ctx, as the
// tenant once it is known.
func AddLogAttrs(ctx context.Context, attrs ...slog.Attr) {
	if l, ok := ctx.Value(keyLogAttrs).(*[]slog.Attr); ok {
		*l = append(*l, attrs...)
	}
}

var goodID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

type recorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (r *recorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// Middleware wraps h with, from the outside: a request id (taken from
// X-Request-Id if it looks like one, else new, and echoed in the
// response), one log line per request, recovery from panics as a 500, and
// a limit of maxBody bytes on the request body. The log line holds method,
// path, status, bytes, duration, the remote address and the request id; no
// query, headers or bodies.
func Middleware(h http.Handler, log *slog.Logger, maxBody int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		id := r.Header.Get("X-Request-Id")
		if !goodID.MatchString(id) {
			id = NewID()
		}
		w.Header().Set("X-Request-Id", id)
		var attrs []slog.Attr
		ctx := context.WithValue(r.Context(), keyRequestID, id)
		ctx = context.WithValue(ctx, keyLogAttrs, &attrs)
		r = r.WithContext(ctx)
		rec := &recorder{ResponseWriter: w}
		defer func() {
			if p := recover(); p != nil {
				if p == http.ErrAbortHandler {
					panic(p)
				}
				log.Error("panic", "request_id", id, "panic", p, "stack", string(debug.Stack()))
				if rec.status == 0 {
					Error(rec, http.StatusInternalServerError, "internal", "internal error")
				}
			}
			level := slog.LevelInfo
			if rec.status >= 500 {
				level = slog.LevelWarn
			}
			a := []slog.Attr{
				slog.String("request_id", id), slog.String("method", r.Method), slog.String("path", r.URL.Path),
				slog.Int("status", rec.status), slog.Int64("bytes", rec.bytes),
				slog.Duration("duration", time.Since(start)), slog.String("remote", r.RemoteAddr),
			}
			log.LogAttrs(context.Background(), level, "request", append(a, attrs...)...)
		}()
		if maxBody > 0 && r.Body != nil {
			r.Body = http.MaxBytesReader(rec, r.Body, maxBody)
		}
		h.ServeHTTP(rec, r)
	})
}

// ErrorBody is the JSON of an error response.
type ErrorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// Error writes {"error": {"code", "message"}} with status.
func Error(w http.ResponseWriter, status int, code, message string) {
	var b ErrorBody
	b.Error.Code, b.Error.Message = code, message
	JSON(w, status, b)
}

// JSON writes v as JSON with status.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

// Healthz answers {"status": "ok"} while ok returns nil, else 503 with the
// error.
func Healthz(ok func() error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "use GET")
			return
		}
		if ok != nil {
			if err := ok(); err != nil {
				Error(w, http.StatusServiceUnavailable, "unhealthy", err.Error())
				return
			}
		}
		JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
}
