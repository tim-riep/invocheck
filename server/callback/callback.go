// Package callback delivers the results of callback jobs: when such a job
// is done or failed, the store adds a pending row to callback_deliveries
// (in the transaction that ends the job), and the Deliverer POSTs the
// job's JSON to the job's callback URL, signed with the tenant's callback
// secret, until a 2xx answer or the end of the retry schedule. Deliveries
// are rows, so they survive a restart.
//
// Every attempt passes the SSRF guard: the URL's host is resolved before
// the attempt, every address must be public (unless allowed otherwise),
// the connection goes to the resolved address, redirects are not
// followed, no proxy from the environment is used, and at most 64 KiB of
// the answer is read.
package callback

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/metrics"
	"github.com/tim-riep/invocheck/server/store"
)

// Headers of a delivery.
const (
	HeaderJob = "X-Invocheck-Job"
	// HeaderBatch replaces HeaderJob in the delivery of a batch.
	HeaderBatch     = "X-Invocheck-Batch"
	HeaderAttempt   = "X-Invocheck-Attempt"
	HeaderTimestamp = "X-Invocheck-Timestamp"
	HeaderSignature = "X-Invocheck-Signature"
)

// MaxAnswer is the most of an answer's body that is read.
const MaxAnswer = 64 << 10

// DefaultSchedule are the waits before the retries: an attempt at once,
// then one after each wait, then the delivery has failed.
var DefaultSchedule = []time.Duration{
	30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute,
	2 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour,
}

// Sign returns the value of X-Invocheck-Signature: "v1=" and the hex
// HMAC-SHA256 of "<timestamp>.<body>" with the secret.
func Sign(secret string, timestamp int64, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(timestamp, 10)))
	m.Write([]byte("."))
	m.Write(body)
	return "v1=" + hex.EncodeToString(m.Sum(nil))
}

// Verify reports whether signature is the signature of timestamp and body
// with the secret: what a receiver does (it should also reject old
// timestamps).
func Verify(secret string, timestamp int64, body []byte, signature string) bool {
	return hmac.Equal([]byte(Sign(secret, timestamp, body)), []byte(signature))
}

// BodyFunc returns the JSON sent for a job.
type BodyFunc func(ctx context.Context, j *store.Job) ([]byte, error)

// BatchBodyFunc renders the body of a batch's delivery from the batch and
// its jobs.
type BatchBodyFunc func(ctx context.Context, b *store.Batch, js []*store.Job) ([]byte, error)

// Options configure a Deliverer.
type Options struct {
	DB *store.DB
	// Body renders the job.
	Body BodyFunc
	// BatchBody renders a batch (nil: batches have no deliveries; one
	// found fails).
	BatchBody BatchBodyFunc
	Policy    Policy
	// Schedule are the waits before the retries (DefaultSchedule if nil).
	Schedule []time.Duration
	// Timeout bounds one attempt (10 s if 0).
	Timeout time.Duration
	// Concurrency is the most attempts at once (4 if 0).
	Concurrency int
	// Poll is how often due deliveries are looked for (1 s if 0).
	Poll time.Duration
	// Resolver resolves the hosts (net.DefaultResolver if nil).
	Resolver Resolver
	// RootCAs, if set, replaces the system's roots (tests).
	RootCAs *x509.CertPool
	// TestLimit bounds the test deliveries per tenant (Test; nil: an
	// in-process limiter of TestBurst and TestEvery).
	TestLimit *auth.Limiter
	Log       *slog.Logger
}

// Deliverer runs the deliveries.
type Deliverer struct {
	o      Options
	client *http.Client
	wake   chan struct{}
	sem    chan struct{}

	mu       sync.Mutex
	inflight map[int64]bool
	// tenants counts the attempts in flight of each tenant; the loop
	// gives each tenant up to tenantMax slots first and the free ones
	// beyond, so a tenant whose receiver is slow or does not answer
	// cannot hold every slot while others wait.
	tenants   map[int64]int
	tenantMax int
	wg        sync.WaitGroup

	attempts *metrics.Counter
}

// Instrument registers the metrics of the deliveries in r: the attempts
// by result (delivered, retry, failed: the last attempt failed) and the
// pending deliveries with the age of the oldest, read from the database
// at each scrape. Call it before Start.
func (d *Deliverer) Instrument(r *metrics.Registry) {
	d.attempts = r.Counter("invocheck_callback_attempts_total",
		"Callback attempts by result: delivered, retry (another attempt follows) or failed (the delivery gave up).", "result")
	for _, res := range []string{"delivered", "retry", "failed"} {
		d.attempts.Touch(res)
	}
	r.GaugeFunc("invocheck_callback_pending", "Callback deliveries not yet delivered or given up.", nil,
		func(ctx context.Context) []metrics.Sample {
			b, err := d.o.DB.PendingDeliveries(ctx)
			if err != nil {
				return nil
			}
			return []metrics.Sample{{Value: float64(b.Count)}}
		})
	r.GaugeFunc("invocheck_callback_oldest_pending_age_seconds", "Age of the oldest pending callback delivery (0: none).", nil,
		func(ctx context.Context) []metrics.Sample {
			b, err := d.o.DB.PendingDeliveries(ctx)
			if err != nil {
				return nil
			}
			return []metrics.Sample{{Value: age(d.o.DB.Now(), b.Oldest)}}
		})
}

// age is the seconds from t to now, 0 for a zero t.
func age(now, t time.Time) float64 {
	if t.IsZero() {
		return 0
	}
	return max(now.Sub(t).Seconds(), 0)
}

type dialKey struct{}

// New returns a Deliverer; Start runs its loop.
func New(o Options) *Deliverer {
	if o.Schedule == nil {
		o.Schedule = DefaultSchedule
	}
	if o.Timeout <= 0 {
		o.Timeout = 10 * time.Second
	}
	if o.Concurrency < 1 {
		o.Concurrency = 4
	}
	if o.Poll <= 0 {
		o.Poll = time.Second
	}
	if o.Resolver == nil {
		o.Resolver = net.DefaultResolver
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	d := &Deliverer{o: o, wake: make(chan struct{}, 1), sem: make(chan struct{}, o.Concurrency), inflight: map[int64]bool{},
		tenants: map[int64]int{}, tenantMax: max(1, o.Concurrency/2)}
	dialer := &net.Dialer{Timeout: o.Timeout, KeepAlive: -1}
	tr := &http.Transport{
		Proxy: nil, // never a proxy from the environment: it would dial on our behalf
		// The address was resolved and checked; it is dialled as is, so DNS
		// cannot answer differently between the check and the connection.
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			addrs, _ := ctx.Value(dialKey{}).([]netip.AddrPort)
			if len(addrs) == 0 {
				return nil, errors.New("callback: no checked address to dial")
			}
			var errs []error
			for _, a := range addrs {
				c, err := dialer.DialContext(ctx, network, a.String())
				if err == nil {
					return c, nil
				}
				errs = append(errs, err)
			}
			return nil, errors.Join(errs...)
		},
		TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: o.RootCAs},
		TLSHandshakeTimeout:    o.Timeout,
		ResponseHeaderTimeout:  o.Timeout,
		DisableKeepAlives:      true, // every attempt resolves and dials afresh
		MaxResponseHeaderBytes: 16 << 10,
	}
	d.client = &http.Client{
		Transport: tr,
		Timeout:   o.Timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse // a redirect is an answer that is not 2xx
		},
	}
	return d
}

// Attempts is the most attempts of a delivery.
func (d *Deliverer) Attempts() int { return len(d.o.Schedule) + 1 }

// Notify makes the loop look for due deliveries now (a job just ended).
func (d *Deliverer) Notify() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

// Start runs the loop until ctx is done; Wait waits for it and the
// attempts in flight.
func (d *Deliverer) Start(ctx context.Context) {
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		t := time.NewTicker(d.o.Poll)
		defer t.Stop()
		for {
			d.dispatch(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			case <-d.wake:
			}
		}
	}()
}

// Wait waits for the loop and the attempts in flight to end.
func (d *Deliverer) Wait() { d.wg.Wait() }

// dispatch starts an attempt for every due delivery that is not in flight.
func (d *Deliverer) dispatch(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	due, err := d.o.DB.DueDeliveries(ctx, 4*d.o.Concurrency, d.o.Concurrency)
	if err != nil {
		if ctx.Err() == nil {
			d.o.Log.Error("callback deliveries", "error", err.Error())
		}
		return
	}
	// First each tenant up to its share (tenantMax), waiting for a slot;
	// then the deliveries beyond a share take the slots that are free,
	// without waiting. So a tenant alone uses every slot, and another
	// tenant's delivery waits at most for one attempt to end.
	var over []*store.Delivery
	for _, x := range due {
		d.mu.Lock()
		busy, full := d.inflight[x.ID], d.tenants[x.TenantID] >= d.tenantMax
		if !busy && !full {
			d.inflight[x.ID] = true
			d.tenants[x.TenantID]++
		}
		d.mu.Unlock()
		if busy {
			continue
		}
		if full {
			over = append(over, x)
			continue
		}
		select {
		case d.sem <- struct{}{}:
		case <-ctx.Done():
			d.done(x)
			return
		}
		d.start(ctx, x)
	}
	for _, x := range over {
		select {
		case d.sem <- struct{}{}:
		default:
			return
		}
		d.mu.Lock()
		busy := d.inflight[x.ID]
		if !busy {
			d.inflight[x.ID] = true
			d.tenants[x.TenantID]++
		}
		d.mu.Unlock()
		if busy {
			<-d.sem
			continue
		}
		d.start(ctx, x)
	}
}

// start runs the attempt of x, which holds a slot, in the background.
func (d *Deliverer) start(ctx context.Context, x *store.Delivery) {
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		defer func() { <-d.sem }()
		defer d.done(x)
		// An attempt that has started finishes even during a shutdown;
		// it is bounded by the timeout.
		d.attempt(context.WithoutCancel(ctx), x)
	}()
}

func (d *Deliverer) done(x *store.Delivery) {
	d.mu.Lock()
	delete(d.inflight, x.ID)
	if d.tenants[x.TenantID]--; d.tenants[x.TenantID] <= 0 {
		delete(d.tenants, x.TenantID)
	}
	d.mu.Unlock()
}

// RunDue makes an attempt for every due delivery and waits for them; for
// tests and tools, next to the loop.
func (d *Deliverer) RunDue(ctx context.Context) error {
	due, err := d.o.DB.DueDeliveries(ctx, 1000, 0)
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	for _, x := range due {
		d.mu.Lock()
		busy := d.inflight[x.ID]
		if !busy {
			d.inflight[x.ID] = true
			d.tenants[x.TenantID]++
		}
		d.mu.Unlock()
		if busy {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer d.done(x)
			d.attempt(ctx, x)
		}()
	}
	wg.Wait()
	return nil
}

// attempt makes one attempt of the delivery x and records it, once it
// claimed x (another gateway on the database may have taken it).
func (d *Deliverer) attempt(ctx context.Context, x *store.Delivery) {
	log := d.o.Log.With("job_id", x.JobID, "attempt", x.Attempts+1)
	if x.BatchID != "" {
		log = d.o.Log.With("batch_id", x.BatchID, "attempt", x.Attempts+1)
	}
	// The lease covers the attempt (bounded by Timeout) and its record.
	if err := d.o.DB.ClaimDelivery(ctx, x.ID, x.Attempts, 3*d.o.Timeout); err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			log.Error("callback claim", "error", err.Error())
		}
		return
	}
	start := time.Now()
	status, errText := d.send(ctx, x)
	a := store.Attempt{Status: status, Error: errText, State: store.DeliveryDelivered, Duration: time.Since(start)}
	n := x.Attempts + 1
	switch {
	case errText == "":
	case n >= d.Attempts():
		a.State = store.DeliveryFailed
	default:
		a.State = store.DeliveryPending
		a.NextAt = d.o.DB.Now().Add(d.o.Schedule[n-1])
	}
	if a.State != store.DeliveryPending {
		a.NextAt = d.o.DB.Now()
	}
	err := d.o.DB.RecordAttempt(context.WithoutCancel(ctx), x.ID, x.Attempts, a)
	if err == nil {
		res := map[string]string{store.DeliveryDelivered: "delivered", store.DeliveryFailed: "failed", store.DeliveryPending: "retry"}[a.State]
		d.attempts.Inc(res)
	}
	switch {
	case errors.Is(err, store.ErrNotFound): // the job was deleted meanwhile
	case err != nil:
		log.Error("callback record", "error", err.Error())
	case a.State == store.DeliveryDelivered:
		log.Info("callback delivered", "status", status)
	case a.State == store.DeliveryFailed:
		log.Warn("callback failed for good", "status", status, "error", errText)
	default:
		log.Info("callback attempt failed", "status", status, "error", errText, "next_at", a.NextAt)
	}
}

// send makes the request of one attempt and returns the HTTP status (0
// without an answer) and an error text, empty for a 2xx answer.
func (d *Deliverer) send(ctx context.Context, x *store.Delivery) (int, string) {
	// What is delivered: the job, or the batch with its jobs.
	var callbackURL, id, idHeader string
	var render func(ctx context.Context) ([]byte, error)
	if x.BatchID != "" {
		b, err := d.o.DB.Batch(ctx, x.TenantID, x.BatchID)
		if err != nil || d.o.BatchBody == nil {
			return 0, "the batch cannot be read"
		}
		callbackURL, id, idHeader = b.CallbackURL, b.ID, HeaderBatch
		render = func(ctx context.Context) ([]byte, error) {
			js, err := d.o.DB.BatchJobs(ctx, x.TenantID, b.ID)
			if err != nil {
				return nil, err
			}
			return d.o.BatchBody(ctx, b, js)
		}
	} else {
		j, err := d.o.DB.Job(ctx, x.TenantID, x.JobID)
		if err != nil {
			return 0, "the job cannot be read"
		}
		callbackURL, id, idHeader = j.CallbackURL, j.ID, HeaderJob
		render = func(ctx context.Context) ([]byte, error) { return d.o.Body(ctx, j) }
	}
	t, err := d.o.DB.Tenant(ctx, x.TenantID)
	if err != nil {
		return 0, "the tenant cannot be read"
	}
	if !t.Enabled {
		return 0, "the tenant is disabled"
	}
	secret, err := d.o.DB.TenantCallbackSecret(ctx, x.TenantID)
	if err != nil || secret == "" {
		return 0, "the tenant has no callback secret"
	}
	u, err := d.o.Policy.CheckURL(callbackURL, t.Settings.CallbackHosts)
	if err != nil {
		return 0, err.Error()
	}
	// The report is read within Timeout too (from a blob provider it
	// may be slow), so the attempt ends within its claim (3 Timeouts).
	bctx, bcancel := context.WithTimeout(ctx, d.o.Timeout)
	body, err := render(bctx)
	bcancel()
	if err != nil {
		d.o.Log.Error("callback body", "id", id, "error", err.Error())
		return 0, "the job's report cannot be read"
	}
	return d.post(ctx, u, secret, body, func(h http.Header) {
		h.Set(idHeader, id)
		h.Set(HeaderAttempt, strconv.Itoa(x.Attempts+1))
	})
}

// post makes one signed request with the body to u, a URL that passed
// CheckURL: it resolves and checks the host, dials the checked addresses
// and reads at most MaxAnswer of the answer. set adds the headers of what
// is sent (it sees the timestamp and the signature). It returns the HTTP status (0 without an answer) and an error
// text, empty for a 2xx answer.
func (d *Deliverer) post(ctx context.Context, u *url.URL, secret string, body []byte, set func(http.Header)) (int, string) {
	ctx, cancel := context.WithTimeout(ctx, d.o.Timeout)
	defer cancel()
	ips, err := d.o.Policy.resolve(ctx, d.o.Resolver, u.Hostname())
	if err != nil {
		return 0, err.Error()
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"https": "443", "http": "80"}[u.Scheme]
	}
	p, _ := strconv.ParseUint(port, 10, 16)
	addrs := make([]netip.AddrPort, len(ips))
	for i, ip := range ips {
		addrs[i] = netip.AddrPortFrom(ip.Unmap(), uint16(p))
	}
	ctx = context.WithValue(ctx, dialKey{}, addrs)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return 0, "the request cannot be built"
	}
	ts := d.o.DB.Now().Unix()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "invocheck-server callback")
	req.Header.Set(HeaderTimestamp, strconv.FormatInt(ts, 10))
	req.Header.Set(HeaderSignature, Sign(secret, ts, body))
	set(req.Header)
	resp, err := d.client.Do(req)
	if err != nil {
		return 0, transportError(err)
	}
	io.Copy(io.Discard, io.LimitReader(resp.Body, MaxAnswer))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp.StatusCode, fmt.Sprintf("answered %s", resp.Status)
	}
	return resp.StatusCode, ""
}

// transportError is the text of an error of the request, without the URL
// (it may carry a token of the receiver in its query).
func transportError(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "no answer in time"
	}
	s := err.Error()
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// ErrNoSecret: the tenant has no callback secret, so it cannot have
// callback jobs.
var ErrNoSecret = errors.New("the tenant has no callback secret")

// CheckSubmission checks that the tenant can have a callback job to the
// URL: it has a secret, and the URL passes CheckURL with the tenant's
// hosts. The host is resolved at every attempt, not here. The error wraps
// ErrNoSecret or ErrURL, or is one of the store.
func (d *Deliverer) CheckSubmission(ctx context.Context, tenantID int64, raw string) error {
	secret, err := d.o.DB.TenantCallbackSecret(ctx, tenantID)
	if err != nil {
		return err
	}
	if secret == "" {
		return ErrNoSecret
	}
	t, err := d.o.DB.Tenant(ctx, tenantID)
	if err != nil {
		return err
	}
	_, err = d.o.Policy.CheckURL(raw, t.Settings.CallbackHosts)
	return err
}

// Delivery returns the delivery of the tenant's job (store.ErrNotFound
// while the job has not ended).
func (d *Deliverer) Delivery(ctx context.Context, tenantID int64, jobID string) (*store.Delivery, error) {
	return d.o.DB.Delivery(ctx, tenantID, jobID)
}

// History returns the attempts of the tenant's delivery x, newest first
// (store.DB.DeliveryAttempts).
func (d *Deliverer) History(ctx context.Context, tenantID int64, x *store.Delivery) ([]*store.DeliveryAttempt, error) {
	return d.o.DB.DeliveryAttempts(ctx, tenantID, x.ID)
}

// BatchDelivery returns the delivery of the tenant's batch.
func (d *Deliverer) BatchDelivery(ctx context.Context, tenantID int64, batchID string) (*store.Delivery, error) {
	return d.o.DB.BatchDelivery(ctx, tenantID, batchID)
}

// Redeliver starts the ended delivery of the tenant's job anew, with a
// full schedule of attempts (store.DB.RedeliverJob), and wakes the loop.
func (d *Deliverer) Redeliver(ctx context.Context, tenantID int64, jobID string) error {
	if err := d.o.DB.RedeliverJob(ctx, tenantID, jobID); err != nil {
		return err
	}
	d.Notify()
	return nil
}

// RedeliverBatch is Redeliver for the delivery of a batch.
func (d *Deliverer) RedeliverBatch(ctx context.Context, tenantID int64, batchID string) error {
	if err := d.o.DB.RedeliverBatch(ctx, tenantID, batchID); err != nil {
		return err
	}
	d.Notify()
	return nil
}
