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
	"net/netip"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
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

// ValidID reports whether id has the form of an id of NewID: 26
// characters of lower case base32.
func ValidID(id string) bool { return validID.MatchString(id) }

var validID = regexp.MustCompile(`^[a-z2-7]{26}$`)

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

// ShareTokenPrefix starts the tokens of share links (store.NewShareToken),
// which are a part of the link's path.
const ShareTokenPrefix = "ics_"

// SubmitTokenPrefix starts the tokens of submission links
// (store.NewSubmitToken), which are a part of the link's path too.
const SubmitTokenPrefix = "icu_"

// LogPath is path as the log shows it: a share or submission link's
// token is cut to its hint (the prefix and six characters, as the lists
// of links show it), so the log gives no working link (review BW1).
func LogPath(path string) string {
	if !strings.Contains(path, ShareTokenPrefix) && !strings.Contains(path, SubmitTokenPrefix) {
		return path
	}
	parts := strings.Split(path, "/")
	for i, s := range parts {
		for _, pre := range []string{ShareTokenPrefix, SubmitTokenPrefix} {
			if strings.HasPrefix(s, pre) && len(s) > len(pre)+6 {
				parts[i] = s[:len(pre)+6] + "..."
			}
		}
	}
	return strings.Join(parts, "/")
}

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
				slog.String("request_id", id), slog.String("method", r.Method), slog.String("path", LogPath(r.URL.Path)),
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

// StatusClientClosed is the status of a request whose client left before
// its answer (nginx's 499): it is written for the log line and the
// metrics, not for the client.
const StatusClientClosed = 499

// ClientLeft answers StatusClientClosed and reports true if the client
// of r has left (its context is cancelled): a lookup whose only reader
// was the client, failed because the client went away (the driver's
// error need not say so), is no outage of the server. Answered 503, it
// counted among the 5xx answers that alerts watch.
func ClientLeft(w http.ResponseWriter, r *http.Request) bool {
	if r.Context().Err() == nil {
		return false
	}
	Error(w, StatusClientClosed, "cancelled", "request cancelled")
	return true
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

type clientKey struct{}

// ClientAddr returns the address of the client of the request as
// RealClient found it, else the host of RemoteAddr.
func ClientAddr(r *http.Request) string {
	if s, ok := r.Context().Value(clientKey{}).(string); ok {
		return s
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// TrustedNetworks parses the CIDRs of http.trust_proxy (validated by the
// configuration; an invalid one is left out). An IPv4-mapped network
// (::ffff:10.0.0.0/104) becomes its IPv4 network: the addresses are
// unmapped before they are checked, and the mapped form would hold none,
// so the proxy would not be trusted and every client behind it would be
// the proxy, sharing its login limits.
func TrustedNetworks(cidrs []string) []netip.Prefix {
	var nets []netip.Prefix
	for _, s := range cidrs {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			continue
		}
		if p.Addr().Is4In6() && p.Bits() >= 96 {
			p = netip.PrefixFrom(p.Addr().Unmap(), p.Bits()-96)
		}
		nets = append(nets, p.Masked())
	}
	return nets
}

// RealClient finds the address of the client of each request for
// ClientAddr: the direct peer, unless the peer is in one of the trusted
// networks (http.trust_proxy); then X-Forwarded-For is read from the
// right, skipping trusted addresses, and the first other address is the
// client; if there is none (every hop trusted, or trusted hops up to a
// malformed one), the right-most hop is: the address the trusted peer saw
// connecting, which a client cannot choose. A request through a trusted
// proxy without X-Forwarded-For, or whose right-most hop is malformed, is
// the proxy's. The address is added to the request's log line as
// "client" when it differs from the peer.
func RealClient(trust []string) func(http.Handler) http.Handler {
	nets := TrustedNetworks(trust)
	trusted := func(a netip.Addr) bool {
		a = a.Unmap()
		for _, p := range nets {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			peer := r.RemoteAddr
			if host, _, err := net.SplitHostPort(peer); err == nil {
				peer = host
			}
			client := peer
			if a, err := netip.ParseAddr(peer); err == nil && len(nets) > 0 && trusted(a) {
				hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
				// nearest is the right-most hop: the address the trusted
				// peer saw connecting to it, which it wrote itself.
				nearest := ""
				found := false
				for i := len(hops) - 1; i >= 0; i-- {
					h, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
					// A zone (fe80::1%eth0) names an interface of the
					// host that wrote it, never a client on the way;
					// it is any text, and as a client address it went
					// into the sessions' rows, which PostgreSQL
					// refuses for a NUL or bytes that are not UTF-8.
					if err != nil || h.Zone() != "" {
						break // a malformed hop: trust nothing left of it
					}
					if i == len(hops)-1 {
						nearest = h.Unmap().String()
					}
					if !trusted(h) {
						// The first address that is no trusted proxy.
						client, found = h.Unmap().String(), true
						break
					}
				}
				if !found && nearest != "" {
					// Every hop is trusted (a client in a trusted
					// network, an office behind the proxy of
					// 10.0.0.0/8): the nearest hop, not the proxy, so
					// such clients do not share the proxy's login
					// limits (review BK1). Not the left-most: the hops
					// left of the nearest are what the client sent
					// itself, and taking them let a client in a trusted
					// network choose its address with every request,
					// past the login limits and into the audit log
					// (review BL1).
					client = nearest
				}
			}
			if client != peer {
				AddLogAttrs(r.Context(), slog.String("client", client))
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), clientKey{}, client)))
		})
	}
}

// LimitKey is the key of an address for rate limits: an IPv4 address
// itself, an IPv6 address by its /64, which one client usually has whole.
func LimitKey(addr string) string {
	a, err := netip.ParseAddr(addr)
	if err != nil {
		return addr
	}
	a = a.Unmap()
	if a.Is4() {
		return a.String()
	}
	p, _ := a.Prefix(64)
	return p.String()
}

// SmallBody is the largest declared body LimitUploads lets pass without a
// slot: the forms of the panels and the small JSON requests.
const SmallBody = 64 << 10

// LimitUploads lets at most n requests with a large body (POST, PUT or
// PATCH with a Content-Length over SmallBody, or none) be served at once,
// so the memory of the bodies read and waiting for a check stays bounded
// by about n times the largest body. A request beyond the limit is not
// queued: it gets 503 "busy" with Retry-After at once and its body is
// not read. n <= 0 returns h unchanged.
func LimitUploads(n int) func(http.Handler) http.Handler { return LimitUploadsBy(n, nil) }

// UploadShare is the most of n upload slots the requests of one key (a
// tenant) may hold at once: all but a quarter of them, at least one
// kept for the others, so one tenant's large uploads (slow ones held up
// to http.read_timeout) cannot leave every other tenant with 503 busy;
// one slot is all of it.
func UploadShare(n int) int {
	if n <= 1 {
		return n
	}
	return n - max(1, n/4)
}

// LimitUploadsBy is LimitUploads whose requests of one key (key of the
// request; "" for none) hold at most UploadShare(n) of the slots; a
// request of a key at its share gets 503 "busy" as one beyond n does.
// key nil: one pool for all.
func LimitUploadsBy(n int, key func(*http.Request) string) func(http.Handler) http.Handler {
	if n <= 0 {
		return func(h http.Handler) http.Handler { return h }
	}
	slots := make(chan struct{}, n)
	share := UploadShare(n)
	var mu sync.Mutex
	held := map[string]int{}
	busy := func(w http.ResponseWriter, r *http.Request) {
		AddLogAttrs(r.Context(), slog.Bool("busy", true))
		w.Header().Set("Retry-After", "5")
		w.Header().Set("Connection", "close")
		Error(w, http.StatusServiceUnavailable, "busy",
			"too many uploads at once; try again in a few seconds")
	}
	return func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPost, http.MethodPut, http.MethodPatch:
			default:
				h.ServeHTTP(w, r)
				return
			}
			if r.ContentLength >= 0 && r.ContentLength <= SmallBody {
				h.ServeHTTP(w, r)
				return
			}
			k := ""
			if key != nil {
				k = key(r)
			}
			if k != "" {
				mu.Lock()
				if held[k] >= share {
					mu.Unlock()
					busy(w, r)
					return
				}
				held[k]++
				mu.Unlock()
				defer func() {
					mu.Lock()
					if held[k]--; held[k] <= 0 {
						delete(held, k)
					}
					mu.Unlock()
				}()
			}
			select {
			case slots <- struct{}{}:
			default:
				busy(w, r)
				return
			}
			defer func() { <-slots }()
			h.ServeHTTP(w, r)
		})
	}
}
