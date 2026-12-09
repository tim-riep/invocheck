package callback

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/store"
)

// HeaderTest names a test delivery (Deliverer.Test) in place of HeaderJob
// and HeaderBatch; its value is the id of the test.
const HeaderTest = "X-Invocheck-Test"

// A tenant sends TestBurst test deliveries at once and one every
// TestEvery after them: the receiver is the tenant's to choose, the
// connection the platform's.
const (
	TestBurst = 5
	TestEvery = time.Minute
)

// ErrTestLimit: the tenant sent too many test deliveries; try again after
// TestEvery.
var ErrTestLimit = errors.New("too many test deliveries")

// TestBody is the JSON of a test delivery.
type TestBody struct {
	// Event is "test".
	Event string `json:"event"`
	// ID is the id of the test, also in HeaderTest.
	ID string `json:"id"`
	// Tenant is the slug of the tenant.
	Tenant string `json:"tenant"`
	// SentAt is when the test was sent.
	SentAt time.Time `json:"sent_at"`
	// Message says what this is.
	Message string `json:"message"`
}

// TestResult is the outcome of a test delivery.
type TestResult struct {
	// URL is where it went.
	URL string `json:"url"`
	// ID is the id of the test (HeaderTest).
	ID string `json:"id"`
	// Delivered is true if the receiver answered 2xx.
	Delivered bool `json:"delivered"`
	// Status is the HTTP status of the answer (0 without one).
	Status int `json:"status,omitempty"`
	// Error says why it was not delivered.
	Error string `json:"error,omitempty"`
	// DurationMS is how long the attempt took.
	DurationMS int64 `json:"duration_ms"`
	// Body is what was sent, so a receiver's signature check can be
	// compared.
	Body string `json:"body"`
	// Timestamp is the value of HeaderTimestamp, Signature of
	// HeaderSignature (absent if no request was made).
	Timestamp int64  `json:"timestamp,omitempty"`
	Signature string `json:"signature,omitempty"`
}

// testLimit returns the limiter of the test deliveries.
func (d *Deliverer) testLimit() *auth.Limiter {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.o.TestLimit == nil {
		d.o.TestLimit = auth.NewLimiter(TestBurst, TestEvery)
	}
	return d.o.TestLimit
}

// Test sends one signed test delivery to raw for the tenant at once and
// waits for the answer (at most Timeout), without a job and without
// retries: a receiver can be checked before the first callback job. The
// URL passes the same checks as a job's (CheckSubmission), the request
// the same guard. The error wraps ErrNoSecret, ErrURL or ErrTestLimit,
// or is one of the store; an attempt that failed is a result with
// Delivered false, not an error.
func (d *Deliverer) Test(ctx context.Context, tenantID int64, raw string) (*TestResult, error) {
	secret, err := d.o.DB.TenantCallbackSecret(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if secret == "" {
		return nil, ErrNoSecret
	}
	t, err := d.o.DB.Tenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if !t.Enabled {
		return nil, store.ErrNotFound
	}
	u, err := d.o.Policy.CheckURL(raw, t.Settings.CallbackHosts)
	if err != nil {
		return nil, err
	}
	if !d.testLimit().Allow(strconv.FormatInt(tenantID, 10)) {
		return nil, ErrTestLimit
	}
	var rnd [8]byte
	rand.Read(rnd[:])
	tb := TestBody{Event: "test", ID: "test_" + hex.EncodeToString(rnd[:]), Tenant: t.Slug, SentAt: d.o.DB.Now().UTC().Truncate(time.Second),
		Message: "A test delivery of invocheck's callbacks; there is no job. Check its signature as for a job and answer 2xx."}
	body, err := json.Marshal(tb)
	if err != nil {
		return nil, err
	}
	res := &TestResult{URL: raw, ID: tb.ID, Body: string(body)}
	start := time.Now()
	res.Status, res.Error = d.post(ctx, u, secret, body, func(h http.Header) {
		h.Set(HeaderTest, tb.ID)
		h.Set(HeaderAttempt, "1")
		res.Timestamp, _ = strconv.ParseInt(h.Get(HeaderTimestamp), 10, 64)
		res.Signature = h.Get(HeaderSignature)
	})
	res.DurationMS = time.Since(start).Milliseconds()
	res.Delivered = res.Error == ""
	return res, nil
}
