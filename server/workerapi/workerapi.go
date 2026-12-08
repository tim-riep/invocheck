// Package workerapi is the worker side of the internal protocol between
// the gateway and its workers: POST /internal/v1/check checks one invoice,
// GET /internal/v1/healthz and GET /internal/v1/stats report the worker's
// state. Every endpoint needs the bearer workers.shared_secret.
package workerapi

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/measure"
)

// Paths and headers of the protocol.
const (
	CheckPath    = "/internal/v1/check"
	HealthPath   = "/internal/v1/healthz"
	StatsPath    = "/internal/v1/stats"
	HeaderTenant = "X-Invocheck-Tenant"
	HeaderMode   = "X-Invocheck-Mode"
	HeaderLang   = "X-Invocheck-Lang"
	HeaderHTML   = "X-Invocheck-HTML"
	// HeaderCheck is the id of the check (the job id), recorded with its
	// measurement so a check that two workers did counts once.
	HeaderCheck = "X-Invocheck-Check"
)

// ProfiledType is the content type of a check with a profile: the body
// is a Profiled as JSON instead of the invoice itself.
const ProfiledType = "application/vnd.invocheck.profiled+json"

// Profiled is the body of a check with the tenant's rule profile.
type Profiled struct {
	Profile *checker.Profile `json:"profile"`
	// Invoice is the invoice (base64 in JSON).
	Invoice []byte `json:"invoice"`
}

// Envelope is the answer of a check.
type Envelope struct {
	Report *invocheck.Report `json:"report"`
	// HTML is the HTML report, if it was asked for (base64 in JSON).
	HTML []byte `json:"html,omitempty"`
	Key  Key    `json:"key"`
}

// Key is the counting key of the checked document (see package measure):
// whether it has one and its hash for the tenant.
type Key struct {
	Countable bool   `json:"countable"`
	Hash      string `json:"hash,omitempty"`
}

// Stats is the answer of the stats endpoint.
type Stats struct {
	InFlight int       `json:"in_flight"`
	Slots    int       `json:"slots"`
	Checks   int64     `json:"checks"`
	Errors   int64     `json:"errors"`
	Started  time.Time `json:"started"`
}

// Checker is the worker's checker: a checker.Worker that counts the checks
// running now (checker.LocalWorker).
type Checker interface {
	checker.Worker
	InFlight() int
}

// Options configure the handler.
type Options struct {
	Worker Checker
	// Secret is the bearer the gateway sends.
	Secret string
	// Slots is the number of checks the worker runs at once (for stats).
	Slots int
	// MaxBody is the largest invoice.
	MaxBody int64
	// Uploads, if set, wraps the check endpoint after the secret is
	// checked (httpx.LimitUploads), so a client without the secret
	// cannot hold the upload slots.
	Uploads func(http.Handler) http.Handler
	Log     *slog.Logger
}

type handler struct {
	o              Options
	checks, errors atomic.Int64
	started        time.Time
}

// Handler returns the internal API.
func Handler(o Options) http.Handler {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	h := &handler{o: o, started: time.Now().UTC()}
	mux := http.NewServeMux()
	var check http.Handler = http.HandlerFunc(h.check)
	if o.Uploads != nil {
		check = o.Uploads(check)
	}
	mux.Handle("POST "+CheckPath, check)
	mux.HandleFunc("GET "+HealthPath, h.health)
	mux.HandleFunc("GET "+StatsPath, h.stats)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !authorised(r, o.Secret) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="invocheck-worker"`)
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "the worker secret is missing or wrong")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func authorised(r *http.Request, secret string) bool {
	got, ok := r.Header.Get("Authorization"), false
	const p = "Bearer "
	if len(got) > len(p) && got[:len(p)] == p {
		got, ok = got[len(p):], true
	}
	return ok && secret != "" && subtle.ConstantTimeCompare([]byte(got), []byte(secret)) == 1
}

func (h *handler) check(w http.ResponseWriter, r *http.Request) {
	req := checker.Request{Language: r.Header.Get(HeaderLang), HTML: r.Header.Get(HeaderHTML) == "1", Mode: r.Header.Get(HeaderMode)}
	switch req.Language {
	case "", "de", "en":
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_header", HeaderLang+": use de or en")
		return
	}
	switch req.Mode {
	case "", measure.ModeSync, measure.ModePoll, measure.ModeCallback, measure.ModeMail:
	default:
		httpx.Error(w, http.StatusBadRequest, "bad_header", HeaderMode+": use sync, poll or callback")
		return
	}
	if s := r.Header.Get(HeaderTenant); s != "" {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil || id <= 0 {
			httpx.Error(w, http.StatusBadRequest, "bad_header", HeaderTenant+": a positive number")
			return
		}
		req.TenantID = id
	}
	if s := r.Header.Get(HeaderCheck); s != "" {
		if !measure.ValidCheckID(s) {
			httpx.Error(w, http.StatusBadRequest, "bad_header", HeaderCheck+": 1 to 64 letters, digits, _ and -")
			return
		}
		req.ID = s
	}
	profiled := r.Header.Get("Content-Type") == ProfiledType
	max := h.o.MaxBody
	if profiled {
		// Base64 of the invoice and of the rules, and the settings.
		max = (h.o.MaxBody+checker.MaxRules)*4/3 + 1<<20
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, max))
	if err != nil {
		var mb *http.MaxBytesError
		if errors.As(err, &mb) {
			httpx.Error(w, http.StatusRequestEntityTooLarge, "too_large", "the invoice is too large")
			return
		}
		httpx.Error(w, http.StatusBadRequest, "bad_body", "the body could not be read")
		return
	}
	req.Data = data
	if profiled {
		var p Profiled
		if err := json.Unmarshal(data, &p); err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_body", "the profiled check could not be read")
			return
		}
		if int64(len(p.Invoice)) > h.o.MaxBody {
			httpx.Error(w, http.StatusRequestEntityTooLarge, "too_large", "the invoice is too large")
			return
		}
		req.Data, req.Profile = p.Invoice, p.Profile
	}
	h.checks.Add(1)
	rep, err := h.o.Worker.Check(r.Context(), req)
	if err != nil {
		h.errors.Add(1)
		if r.Context().Err() != nil {
			// The gateway is gone (its timeout or its client); nobody reads this.
			httpx.Error(w, http.StatusServiceUnavailable, "cancelled", "request cancelled")
			return
		}
		h.o.Log.Error("worker check", "tenant_id", req.TenantID, "mode", req.Mode, "error", err.Error())
		httpx.Error(w, http.StatusInternalServerError, "check_failed", "the check could not be done")
		return
	}
	env := Envelope{Report: rep, HTML: rep.HTML}
	if req.TenantID > 0 {
		ev := measure.FromReport(req.TenantID, measure.ModeSync, rep)
		env.Key = Key{Countable: ev.Countable, Hash: ev.KeyHash}
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(&env); err != nil {
		h.o.Log.Warn("worker answer", "error", err.Error())
	}
}

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"status": "ok", "in_flight": h.o.Worker.InFlight(), "slots": h.o.Slots})
}

func (h *handler) stats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(Stats{InFlight: h.o.Worker.InFlight(), Slots: h.o.Slots, Checks: h.checks.Load(), Errors: h.errors.Load(), Started: h.started})
}
