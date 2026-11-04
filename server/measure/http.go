package measure

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Paths of the measurement API.
const (
	BatchesPath = "/measure/v1/batches"
	StatsPath   = "/measure/v1/stats"
)

// MaxBatchBytes bounds the body of a batch.
const MaxBatchBytes = 16 << 20

// Handler serves the measurement API of store: POST BatchesPath to ingest
// a batch (200, or 409 for a known id, nothing changed) and GET StatsPath
// for statistics. Both need "Authorization: Bearer <secret>"; an empty
// secret refuses every request.
func Handler(store *Store, secret string, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+BatchesPath, func(w http.ResponseWriter, r *http.Request) {
		var b Batch
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBatchBytes))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&b); err != nil {
			var mbe *http.MaxBytesError
			if errors.As(err, &mbe) {
				jsonError(w, http.StatusRequestEntityTooLarge, "the batch is too large")
				return
			}
			jsonError(w, http.StatusBadRequest, "the body is not a batch: "+err.Error())
			return
		}
		if err := b.Validate(); err != nil {
			jsonError(w, http.StatusBadRequest, err.Error())
			return
		}
		switch err := store.Ingest(r.Context(), b); {
		case errors.Is(err, ErrKnownBatch):
			writeJSON(w, http.StatusConflict, map[string]any{"id": b.ID, "status": "known"})
		case err != nil:
			log.Error("measurement ingest", "batch", b.ID, "error", err.Error())
			jsonError(w, http.StatusInternalServerError, "the batch could not be stored")
		default:
			log.Debug("measurement batch", "batch", b.ID, "source", b.Source, "events", len(b.Events))
			writeJSON(w, http.StatusOK, map[string]any{"id": b.ID, "status": "stored", "events": len(b.Events)})
		}
	})
	mux.HandleFunc("GET "+StatsPath, func(w http.ResponseWriter, r *http.Request) {
		q, err := ParseQuery(r.URL.Query())
		if err != nil {
			jsonError(w, http.StatusBadRequest, err.Error())
			return
		}
		rows, err := store.Stats(r.Context(), q)
		if err != nil {
			log.Error("measurement stats", "error", err.Error())
			jsonError(w, http.StatusInternalServerError, "the statistics could not be read")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rows": rows})
	})
	want := []byte("Bearer " + secret)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("Authorization"))
		if secret == "" || subtle.ConstantTimeCompare(got, want) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="invocheck-measure"`)
			jsonError(w, http.StatusUnauthorized, "a valid bearer secret is required")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// ParseQuery reads from, to (YYYY-MM-DD, inclusive), tenant (an id) and
// group (see ParseGroup) of a statistics request.
func ParseQuery(v url.Values) (Query, error) {
	var q Query
	for _, p := range []struct {
		name string
		t    *time.Time
	}{{"from", &q.From}, {"to", &q.To}} {
		if s := v.Get(p.name); s != "" {
			t, err := time.Parse(time.DateOnly, s)
			if err != nil {
				return q, fmt.Errorf("%s: use YYYY-MM-DD", p.name)
			}
			*p.t = t
		}
	}
	if s := v.Get("tenant"); s != "" {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil || id <= 0 {
			return q, errors.New("tenant: a positive id")
		}
		q.TenantID = id
	}
	g, err := ParseGroup(v.Get("group"))
	if err != nil {
		return q, err
	}
	q.Group = g
	return q, nil
}

// Values is the inverse of ParseQuery.
func (q Query) Values() url.Values {
	v := url.Values{}
	if !q.From.IsZero() {
		v.Set("from", q.From.UTC().Format(time.DateOnly))
	}
	if !q.To.IsZero() {
		v.Set("to", q.To.UTC().Format(time.DateOnly))
	}
	if q.TenantID != 0 {
		v.Set("tenant", strconv.FormatInt(q.TenantID, 10))
	}
	if len(q.Group) > 0 {
		v.Set("group", strings.Join(q.Group, ","))
	}
	return v
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// Client talks to a measurement server.
type Client struct {
	// URL is the base URL of the server, for example http://measure:8082.
	URL    string
	Secret string
	HTTP   *http.Client
}

// ErrStatus is wrapped by Client errors for an answer that is not 200.
var ErrStatus = errors.New("measure: unexpected status")

func (c *Client) do(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(c.URL, "/")+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Secret)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return hc.Do(req)
}

// Send posts a batch. A batch the server knew already returns
// ErrKnownBatch, which a sender treats as delivered.
func (c *Client) Send(ctx context.Context, b Batch) error {
	body, err := json.Marshal(b)
	if err != nil {
		return err
	}
	resp, err := c.do(ctx, http.MethodPost, BatchesPath, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusConflict:
		return ErrKnownBatch
	}
	return fmt.Errorf("%w: %s", ErrStatus, resp.Status)
}

// Stats queries the server's statistics.
func (c *Client) Stats(ctx context.Context, q Query) ([]Row, error) {
	resp, err := c.do(ctx, http.MethodGet, StatsPath+"?"+q.Values().Encode(), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %s", ErrStatus, resp.Status)
	}
	var out struct {
		Rows []Row `json:"rows"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("measure: stats: %w", err)
	}
	return out.Rows, nil
}

// Sender records events by sending each as a batch of its own to a
// measurement server, in the background and at most Concurrency at once;
// an event that finds no free place, or whose send fails, is logged and
// lost. It stands in for the durable outbox of a later milestone.
type Sender struct {
	c   *Client
	log *slog.Logger
	sem chan struct{}
	wg  sync.WaitGroup
}

// NewSender returns a Sender to the server of c.
func NewSender(c *Client, concurrency int, log *slog.Logger) *Sender {
	if concurrency < 1 {
		concurrency = 1
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Sender{c: c, log: log, sem: make(chan struct{}, concurrency)}
}

// Record implements Recorder; it does not wait for the send.
func (s *Sender) Record(ctx context.Context, e Event) error {
	if err := e.Validate(); err != nil {
		return fmt.Errorf("measure: event: %w", err)
	}
	select {
	case s.sem <- struct{}{}:
	default:
		s.log.Warn("measurement dropped: too many sends at once", "tenant_id", e.TenantID)
		return nil
	}
	s.wg.Add(1)
	go func() {
		defer func() { <-s.sem; s.wg.Done() }()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		b := Batch{ID: "ev-" + randomID(), Source: e.Worker, Events: []Event{e}}
		if err := s.c.Send(ctx, b); err != nil && !errors.Is(err, ErrKnownBatch) {
			s.log.Warn("measurement lost", "tenant_id", e.TenantID, "error", err.Error())
		}
	}()
	return nil
}

// Wait waits for the sends in flight.
func (s *Sender) Wait() { s.wg.Wait() }

func randomID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
