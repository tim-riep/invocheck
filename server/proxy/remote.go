package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/tim-riep/invocheck"
	"github.com/tim-riep/invocheck/server/checker"
	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/workerapi"
)

// ErrUnavailable marks a check that did not reach a worker or that the
// worker refused before it began (a connection error, 502, 503): it may be
// tried on another worker.
var ErrUnavailable = errors.New("worker unavailable")

// errBroken marks, next to ErrUnavailable, a check whose connection broke
// after it was made (before or in the middle of the answer): the worker
// may have begun the check, and the invoice may be what made it fail. A
// connection that could not be made, and a 502 or 503, are not broken.
var errBroken = errors.New("connection broke")

// ErrBusy marks a worker that refused a check for its upload limit
// (http.max_uploads, 503 "busy"): another worker may be tried, but the
// worker is healthy and is not marked down for it.
var ErrBusy = errors.New("worker busy")

// maxEnvelope bounds the answer of a worker: the report and the HTML of
// even a large invoice stay far below it.
const maxEnvelope = 256 << 20

// RemoteWorker checks invoices on a worker process over the internal
// protocol (package workerapi). It implements checker.Worker.
type RemoteWorker struct {
	// URL is the worker's base URL (http://worker1:8081).
	URL    string
	Secret string
	// Client defaults to a client without a timeout of its own; the
	// context of a check bounds it.
	Client *http.Client
}

// Name is the URL.
func (w *RemoteWorker) Name() string { return w.URL }

func (w *RemoteWorker) client() *http.Client {
	if w.Client != nil {
		return w.Client
	}
	return http.DefaultClient
}

func (w *RemoteWorker) url(path string) string { return strings.TrimSuffix(w.URL, "/") + path }

// Check sends req to the worker. An error wraps ErrUnavailable if another
// worker may be tried, and the context's error if ctx ended.
func (w *RemoteWorker) Check(ctx context.Context, req checker.Request) (*invocheck.Report, error) {
	payload, ctype := req.Data, "application/xml"
	if req.Profile != nil {
		// The invoice travels with the tenant's profile (workerapi.Profiled).
		b, err := json.Marshal(workerapi.Profiled{Profile: req.Profile, Invoice: req.Data})
		if err != nil {
			return nil, err
		}
		payload, ctype = b, workerapi.ProfiledType
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, w.url(workerapi.CheckPath), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Authorization", "Bearer "+w.Secret)
	hr.Header.Set("Content-Type", ctype)
	if req.TenantID > 0 {
		hr.Header.Set(workerapi.HeaderTenant, strconv.FormatInt(req.TenantID, 10))
	}
	if req.Mode != "" {
		hr.Header.Set(workerapi.HeaderMode, req.Mode)
	}
	if req.ID != "" {
		hr.Header.Set(workerapi.HeaderCheck, req.ID)
	}
	if req.Language != "" {
		hr.Header.Set(workerapi.HeaderLang, req.Language)
	}
	html := "0"
	if req.HTML {
		html = "1"
	}
	hr.Header.Set(workerapi.HeaderHTML, html)
	resp, err := w.client().Do(hr)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("worker %s: %w", w.URL, ctx.Err())
		}
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			return nil, fmt.Errorf("worker %s: %w: %v", w.URL, ErrUnavailable, err)
		}
		return nil, fmt.Errorf("worker %s: %w: %w: %v", w.URL, ErrUnavailable, errBroken, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable:
		var e httpx.ErrorBody
		json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&e)
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		if e.Error.Code == "busy" {
			return nil, fmt.Errorf("worker %s: %w: %w: %s", w.URL, ErrUnavailable, ErrBusy, resp.Status)
		}
		return nil, fmt.Errorf("worker %s: %w: %s", w.URL, ErrUnavailable, resp.Status)
	case resp.StatusCode != http.StatusOK:
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("worker %s: %s", w.URL, resp.Status)
	}
	var env workerapi.Envelope
	body := &countingReader{r: io.LimitReader(resp.Body, maxEnvelope)}
	if err := json.NewDecoder(body).Decode(&env); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("worker %s: %w", w.URL, ctx.Err())
		}
		var se *json.SyntaxError
		var te *json.UnmarshalTypeError
		if !errors.As(err, &se) && !errors.As(err, &te) && body.n < maxEnvelope {
			// The connection broke in the middle of the answer (the
			// worker died): like a reset before it, another worker may
			// check the invoice. Its measurement counts once (the check
			// id).
			return nil, fmt.Errorf("worker %s: %w: %w: reading the answer: %v", w.URL, ErrUnavailable, errBroken, err)
		}
		return nil, fmt.Errorf("worker %s: reading the answer: %v", w.URL, err)
	}
	if env.Report == nil {
		return nil, fmt.Errorf("worker %s: an answer without a report", w.URL)
	}
	env.Report.HTML = env.HTML
	return env.Report, nil
}

// Health asks the worker's health endpoint.
func (w *RemoteWorker) Health(ctx context.Context) error {
	hr, err := http.NewRequestWithContext(ctx, http.MethodGet, w.url(workerapi.HealthPath), nil)
	if err != nil {
		return err
	}
	hr.Header.Set("Authorization", "Bearer "+w.Secret)
	resp, err := w.client().Do(hr)
	if err != nil {
		return err
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health: %s", resp.Status)
	}
	return nil
}

// countingReader counts the bytes read through it.
type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
