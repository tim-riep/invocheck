package measure

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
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
		// Unknown fields are ignored, not refused: a batch of a newer
		// worker must count on an older measurement server, since a
		// refused batch is dropped by the outbox (ErrRejected).
		b, err := decodeBatch(http.MaxBytesReader(w, r.Body, MaxBatchBytes))
		if err != nil {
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
		case err != nil && r.Context().Err() != nil:
			// The reporter left (its timeout, its stop): it sends the
			// batch again, and it is no error of this server (BO1).
			jsonError(w, StatusClientClosed, "request cancelled")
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
		if err != nil && r.Context().Err() != nil {
			jsonError(w, StatusClientClosed, "request cancelled")
			return
		}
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

// StatusClientClosed is the status of a request whose client left before
// its answer (nginx's 499), as httpx.StatusClientClosed.
const StatusClientClosed = 499

// errTooManyEvents: a batch with more than MaxBatchEvents events.
var errTooManyEvents = fmt.Errorf("more than %d events", MaxBatchEvents)

// decodeBatch reads a batch event by event and stops at the first event
// beyond MaxBatchEvents: decoded at once, MaxBatchBytes of "{}," would
// be millions of events, hundreds of megabytes, before Validate counted
// them. Unknown fields are skipped; the last of a repeated field wins.
func decodeBatch(r io.Reader) (Batch, error) {
	var b Batch
	dec := json.NewDecoder(r)
	if err := expectDelim(dec, '{'); err != nil {
		return b, err
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return b, err
		}
		key, _ := tok.(string)
		switch key {
		case "id":
			b.ID = ""
			err = dec.Decode(&b.ID)
		case "source":
			b.Source = ""
			err = dec.Decode(&b.Source)
		case "events":
			b.Events, err = decodeEvents(dec)
		default:
			var skip json.RawMessage
			err = dec.Decode(&skip)
		}
		if err != nil {
			return b, err
		}
	}
	return b, expectDelim(dec, '}')
}

// decodeEvents reads the array of events (or null) at the decoder.
func decodeEvents(dec *json.Decoder) ([]Event, error) {
	tok, err := dec.Token()
	if err != nil || tok == nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return nil, errors.New("events is not an array")
	}
	evs := []Event{}
	for dec.More() {
		if len(evs) == MaxBatchEvents {
			return nil, errTooManyEvents
		}
		var e Event
		if err := dec.Decode(&e); err != nil {
			return nil, err
		}
		evs = append(evs, e)
	}
	return evs, expectDelim(dec, ']')
}

func expectDelim(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != want {
		return fmt.Errorf("expected %q", want)
	}
	return nil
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

// ErrRejected is wrapped by errors of a batch the measurement server (or
// store) refused for its content (400, 413, 422): sending it again cannot
// succeed, so a sender gives it up instead of retrying it.
var ErrRejected = errors.New("measure: batch rejected")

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
		hc = defaultClient
	}
	return hc.Do(req)
}

// defaultClient is the Client's without Client.HTTP: no proxy from the
// environment (HTTP_PROXY, HTTPS_PROXY), as for the workers. The
// measurement server is internal, and a proxy for the outbound traffic
// would see the shared secret, in clear text with an http:// URL, and
// every batch.
var defaultClient = func() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	return &http.Client{Timeout: 30 * time.Second, Transport: t}
}()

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
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		return fmt.Errorf("%w: %w: %s", ErrRejected, ErrStatus, resp.Status)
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
