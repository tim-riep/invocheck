package callback

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/metrics"
	"github.com/tim-riep/invocheck/server/store"
)

const secret = "s3cret-of-the-tenant"

type clock struct{ offset atomic.Int64 }

func (c *clock) Now() time.Time          { return time.Now().Add(time.Duration(c.offset.Load())) }
func (c *clock) Advance(d time.Duration) { c.offset.Add(int64(d)) }

type env struct {
	db     *store.DB
	clock  *clock
	tenant *store.Tenant
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	db, err := storetest.Open(t, filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	clk := &clock{}
	db.Now = clk.Now
	tn, err := db.CreateTenant(ctx, "acme", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetTenantCallbackSecret(ctx, tn.ID, secret); err != nil {
		t.Fatal(err)
	}
	return &env{db: db, clock: clk, tenant: tn}
}

var jobN atomic.Int64

// finished adds a callback job to url that has ended, which adds its
// pending delivery.
func (e *env) finished(t *testing.T, url string) string {
	t.Helper()
	ctx := context.Background()
	id := fmt.Sprintf("%026d", jobN.Add(1))
	j := &store.Job{ID: id, TenantID: e.tenant.ID, Mode: store.ModeCallback, State: store.StateQueued,
		ExpiresAt: e.clock.Now().Add(time.Hour), CallbackURL: url}
	if err := e.db.CreateJob(ctx, j); err != nil {
		t.Fatal(err)
	}
	if err := e.db.StartJob(ctx, e.tenant.ID, id); err != nil {
		t.Fatal(err)
	}
	if err := e.db.FinishJob(ctx, e.tenant.ID, id, "", store.Summary{Verdict: "valid"}, "", e.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) delivery(t *testing.T, id string) *store.Delivery {
	t.Helper()
	d, err := e.db.Delivery(context.Background(), e.tenant.ID, id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func body(_ context.Context, j *store.Job) ([]byte, error) {
	return json.Marshal(map[string]string{"id": j.ID, "status": j.State})
}

func (e *env) deliverer(o Options) *Deliverer {
	o.DB, o.Body = e.db, body
	return New(o)
}

var insecureLocal = Policy{AllowInsecure: true, AllowPrivate: true}

// receiver records the requests and answers with the statuses in turn
// (the last one repeated).
type receiver struct {
	*httptest.Server
	mu       sync.Mutex
	reqs     []*http.Request
	bodies   [][]byte
	statuses []int
}

func newReceiver(t *testing.T, statuses ...int) *receiver {
	r := &receiver{statuses: statuses}
	r.Server = httptest.NewServer(http.HandlerFunc(r.serve))
	t.Cleanup(r.Close)
	return r
}

func (r *receiver) serve(w http.ResponseWriter, req *http.Request) {
	b, _ := io.ReadAll(req.Body)
	r.mu.Lock()
	r.reqs, r.bodies = append(r.reqs, req), append(r.bodies, b)
	st := r.statuses[min(len(r.reqs), len(r.statuses))-1]
	r.mu.Unlock()
	w.WriteHeader(st)
	io.WriteString(w, strings.Repeat("x", 200<<10)) // more than is read
}

func (r *receiver) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.reqs)
}

func TestSignatureAndHeaders(t *testing.T) {
	e := newEnv(t)
	rc := newReceiver(t, 200)
	id := e.finished(t, rc.URL+"/hook?token=abc")
	d := e.deliverer(Options{Policy: insecureLocal})
	if err := d.RunDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rc.count() != 1 {
		t.Fatalf("%d requests", rc.count())
	}
	req, b := rc.reqs[0], rc.bodies[0]
	if req.Method != "POST" || req.URL.Path != "/hook" || req.URL.Query().Get("token") != "abc" ||
		req.Header.Get("Content-Type") != "application/json" || req.Header.Get(HeaderJob) != id || req.Header.Get(HeaderAttempt) != "1" {
		t.Errorf("request %s %s %v", req.Method, req.URL, req.Header)
	}
	ts, err := strconv.ParseInt(req.Header.Get(HeaderTimestamp), 10, 64)
	if err != nil || time.Since(time.Unix(ts, 0)).Abs() > time.Minute {
		t.Errorf("timestamp %q", req.Header.Get(HeaderTimestamp))
	}
	sig := req.Header.Get(HeaderSignature)
	if !strings.HasPrefix(sig, "v1=") || !Verify(secret, ts, b, sig) {
		t.Errorf("signature %q does not verify", sig)
	}
	if Verify("other secret", ts, b, sig) || Verify(secret, ts+1, b, sig) || Verify(secret, ts, append(b, ' '), sig) {
		t.Error("a signature verifies what it does not sign")
	}
	var got map[string]string
	if json.Unmarshal(b, &got) != nil || got["id"] != id {
		t.Errorf("body %s", b)
	}
	x := e.delivery(t, id)
	if x.State != store.DeliveryDelivered || x.Attempts != 1 || x.LastStatus != 200 || x.LastError != "" || x.DoneAt == nil {
		t.Errorf("delivery %+v", x)
	}
	// Delivered is final.
	d.RunDue(context.Background())
	if rc.count() != 1 {
		t.Errorf("delivered twice")
	}
}

func TestRetryThenDelivered(t *testing.T) {
	e := newEnv(t)
	rc := newReceiver(t, 500, 200)
	id := e.finished(t, rc.URL)
	d := e.deliverer(Options{Policy: insecureLocal, Schedule: []time.Duration{time.Minute, time.Hour}})
	ctx := context.Background()
	d.RunDue(ctx)
	x := e.delivery(t, id)
	if x.State != store.DeliveryPending || x.Attempts != 1 || x.LastStatus != 500 || !strings.Contains(x.LastError, "500") {
		t.Fatalf("after the first attempt: %+v", x)
	}
	if wait := x.NextAt.Sub(e.clock.Now()); wait < 55*time.Second || wait > 61*time.Second {
		t.Errorf("next attempt in %s, want a minute", wait)
	}
	d.RunDue(ctx) // not due yet
	if rc.count() != 1 {
		t.Fatalf("retried before it was due")
	}
	e.clock.Advance(time.Minute)
	d.RunDue(ctx)
	x = e.delivery(t, id)
	if x.State != store.DeliveryDelivered || x.Attempts != 2 || x.LastStatus != 200 || rc.reqs[1].Header.Get(HeaderAttempt) != "2" {
		t.Errorf("after the second attempt: %+v", x)
	}
	// Both attempts are in the history, newest first.
	h, err := d.History(ctx, x.TenantID, x)
	if err != nil || len(h) != 2 {
		t.Fatalf("history: %v %v", h, err)
	}
	if h[0].Attempt != 2 || h[0].Status != 200 || h[0].State != store.DeliveryDelivered || h[0].Error != "" {
		t.Errorf("second attempt: %+v", h[0])
	}
	if h[1].Attempt != 1 || h[1].Status != 500 || h[1].State != store.DeliveryPending || !strings.Contains(h[1].Error, "500") || h[1].Duration < 0 {
		t.Errorf("first attempt: %+v", h[1])
	}
}

func TestFailsAfterSchedule(t *testing.T) {
	e := newEnv(t)
	rc := newReceiver(t, 503)
	id := e.finished(t, rc.URL)
	sched := make([]time.Duration, 7)
	for i := range sched {
		sched[i] = time.Duration(i+1) * time.Second
	}
	d := e.deliverer(Options{Policy: insecureLocal, Schedule: sched})
	if d.Attempts() != 8 {
		t.Fatalf("Attempts %d", d.Attempts())
	}
	for range 10 {
		d.RunDue(context.Background())
		e.clock.Advance(time.Minute)
	}
	x := e.delivery(t, id)
	if rc.count() != 8 || x.State != store.DeliveryFailed || x.Attempts != 8 || x.LastStatus != 503 || x.DoneAt == nil {
		t.Errorf("%d requests, delivery %+v", rc.count(), x)
	}
}

type fakeResolver map[string][]netip.Addr

func (f fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if a, ok := f[host]; ok {
		return a, nil
	}
	return nil, fmt.Errorf("no such host %s", host)
}

func TestPrivateRefused(t *testing.T) {
	e := newEnv(t)
	rc := newReceiver(t, 200)
	port := rc.URL[strings.LastIndex(rc.URL, ":"):]
	res := fakeResolver{
		"hook.example":  {netip.MustParseAddr("127.0.0.1")},
		"mixed.example": {netip.MustParseAddr("93.184.215.14"), netip.MustParseAddr("10.0.0.1")},
	}
	ids := []string{
		e.finished(t, rc.URL),
		e.finished(t, "http://hook.example"+port),
		e.finished(t, "http://mixed.example"+port),
	}
	d := e.deliverer(Options{Policy: Policy{AllowInsecure: true}, Resolver: res})
	d.RunDue(context.Background())
	if rc.count() != 0 {
		t.Fatalf("a private address was called")
	}
	for i, id := range ids {
		x := e.delivery(t, id)
		if x.State != store.DeliveryPending || x.LastStatus != 0 || !strings.Contains(x.LastError, "not a public address") {
			t.Errorf("%+v", x)
		}
		// A name's internal address is not shown to the tenant.
		if i > 0 && (strings.Contains(x.LastError, "10.0.0.1") || strings.Contains(x.LastError, "127.0.0.1")) {
			t.Errorf("the error names the address: %s", x.LastError)
		}
	}
	// With allow_private, the name is dialled at the resolved address.
	e.clock.Advance(time.Minute)
	// (mixed.example now dials an address that does not answer: a short timeout.)
	d = e.deliverer(Options{Policy: insecureLocal, Resolver: res, Timeout: 300 * time.Millisecond})
	d.RunDue(context.Background())
	if x := e.delivery(t, ids[1]); x.State != store.DeliveryDelivered {
		t.Errorf("with allow_private: %+v", x)
	}
	hosts := map[string]bool{}
	for _, r := range rc.reqs {
		hosts[r.Host] = true
	}
	if !hosts["hook.example"+port] {
		t.Errorf("Hosts %v", hosts)
	}
}

func TestHTTPSRequired(t *testing.T) {
	e := newEnv(t)
	rc := newReceiver(t, 200)
	id := e.finished(t, rc.URL)
	e.deliverer(Options{Policy: Policy{AllowPrivate: true}}).RunDue(context.Background())
	if x := e.delivery(t, id); rc.count() != 0 || !strings.Contains(x.LastError, "https") {
		t.Errorf("%+v", x)
	}
}

// The TLS name is the URL's host while the connection goes to the
// resolved address.
func TestTLSAtResolvedAddress(t *testing.T) {
	e := newEnv(t)
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]
	id := e.finished(t, "https://example.com"+port+"/cb") // the test certificate's name
	res := fakeResolver{"example.com": {netip.MustParseAddr("127.0.0.1")}}
	e.deliverer(Options{Policy: Policy{AllowPrivate: true}, Resolver: res, RootCAs: pool}).RunDue(context.Background())
	if x := e.delivery(t, id); hits.Load() != 1 || x.State != store.DeliveryDelivered {
		t.Errorf("%d hits, %+v", hits.Load(), x)
	}
}

func TestRedirectNotFollowed(t *testing.T) {
	e := newEnv(t)
	target := newReceiver(t, 200)
	redir := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	t.Cleanup(redir.Close)
	id := e.finished(t, redir.URL)
	e.deliverer(Options{Policy: insecureLocal}).RunDue(context.Background())
	if x := e.delivery(t, id); target.count() != 0 || x.State != store.DeliveryPending || x.LastStatus != 307 {
		t.Errorf("%d requests at the target, %+v", target.count(), x)
	}
}

func TestAllowedHosts(t *testing.T) {
	e := newEnv(t)
	rc := newReceiver(t, 200)
	ctx := context.Background()
	if err := e.db.SetTenantCallbackHosts(ctx, e.tenant.ID, []string{"hooks.example.org"}); err != nil {
		t.Fatal(err)
	}
	id := e.finished(t, rc.URL)
	e.deliverer(Options{Policy: insecureLocal}).RunDue(ctx)
	if x := e.delivery(t, id); rc.count() != 0 || !strings.Contains(x.LastError, "callback hosts") {
		t.Errorf("%+v", x)
	}
}

func TestNoSecretNoDelivery(t *testing.T) {
	e := newEnv(t)
	rc := newReceiver(t, 200)
	id := e.finished(t, rc.URL)
	e.db.SetTenantCallbackSecret(context.Background(), e.tenant.ID, "")
	e.deliverer(Options{Policy: insecureLocal}).RunDue(context.Background())
	if x := e.delivery(t, id); rc.count() != 0 || x.State != store.DeliveryPending || !strings.Contains(x.LastError, "secret") {
		t.Errorf("%+v", x)
	}
}

// A pending delivery is a row: a new Deliverer (a restart) continues it,
// and the loop finds it by itself.
func TestRestartContinues(t *testing.T) {
	e := newEnv(t)
	rc := newReceiver(t, 502, 204)
	id := e.finished(t, rc.URL)
	e.deliverer(Options{Policy: insecureLocal, Schedule: []time.Duration{time.Minute}}).RunDue(context.Background())
	e.clock.Advance(time.Minute)
	d := e.deliverer(Options{Policy: insecureLocal, Schedule: []time.Duration{time.Minute}, Poll: 10 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	d.Start(ctx)
	deadline := time.Now().Add(5 * time.Second)
	for e.delivery(t, id).State == store.DeliveryPending && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	d.Wait()
	if x := e.delivery(t, id); x.State != store.DeliveryDelivered || x.Attempts != 2 || x.LastStatus != 204 {
		t.Errorf("%+v", x)
	}
}

// A job with a pending delivery stays in the buffer past its expiry.
func TestPendingDeliveryHoldsExpiry(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	rc := newReceiver(t, 500, 200)
	id := e.finished(t, rc.URL)
	e.clock.Advance(2 * time.Hour)
	if js, err := e.db.ExpireJobs(ctx, 100); err != nil || len(js) != 0 {
		t.Fatalf("expired %d jobs (%v) while the delivery is pending", len(js), err)
	}
	e.deliverer(Options{Policy: insecureLocal}).RunDue(ctx)
	e.clock.Advance(time.Hour)
	e.deliverer(Options{Policy: insecureLocal}).RunDue(ctx)
	if js, err := e.db.ExpireJobs(ctx, 100); err != nil || len(js) != 1 || js[0].ID != id {
		t.Fatalf("after the delivery: %d jobs expired (%v)", len(js), err)
	}
}

func TestPublic(t *testing.T) {
	for s, want := range map[string]bool{
		"93.184.215.14": true, "2a00:1450:4001:80b::200e": true,
		"127.0.0.1": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "0.0.0.0": false, "255.255.255.255": false, "224.0.0.1": false, "198.18.0.1": false,
		"::1": false, "::": false, "fe80::1": false, "fd00:ec2::254": false, "::ffff:127.0.0.1": false,
		"::ffff:10.0.0.1": false, "64:ff9b::a00:1": false, "2002:a00:1::": false, "2001:db8::1": false, "ff02::1": false,
		// IPv4-compatible and IPv4-translated (SIIT) forms of internal
		// addresses, and the deprecated site-local prefix.
		"::7f00:1": false, "::a9fe:a9fe": false, "::ffff:0:a00:1": false, "fec0::1": false,
	} {
		if got := Public(netip.MustParseAddr(s)); got != want {
			t.Errorf("Public(%s) = %t", s, got)
		}
	}
}

func TestCheckURL(t *testing.T) {
	p := Policy{}
	for _, bad := range []string{
		"http://example.com/x", "ftp://example.com", "https://", "https://user:pw@example.com/",
		"https://127.0.0.1/x", "https://[::1]/x", "https://10.0.0.1/", "https://example.com:0/", "https://example.com:99999/",
		"https://example.com/#frag", "/relative", "https://example.com/a\xffb", "https://example.com/?x=\xfe", "https://example.com/\x00", "https://" + strings.Repeat("a", MaxURL) + ".com",
	} {
		if _, err := p.CheckURL(bad, nil); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	for _, good := range []string{"https://example.com/hook?x=1", "https://93.184.215.14:8443/"} {
		if _, err := p.CheckURL(good, nil); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	if _, err := (Policy{AllowInsecure: true, AllowPrivate: true}).CheckURL("http://127.0.0.1:8080/", nil); err != nil {
		t.Error(err)
	}
	hosts := []string{"hooks.example.com", ".corp.example"}
	for u, ok := range map[string]bool{
		"https://hooks.example.com/": true, "https://HOOKS.example.com./": true, "https://a.corp.example/": true,
		"https://example.com/": false, "https://evilcorp.example/": false,
	} {
		if _, err := p.CheckURL(u, hosts); (err == nil) != ok {
			t.Errorf("%s with hosts: %v", u, err)
		}
	}
}

// dnsResolver fails every lookup like the system resolver does, naming
// the DNS server.
type dnsResolver struct{ notFound bool }

func (r dnsResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	return nil, &net.DNSError{Err: "server misbehaving", Name: host, Server: "10.9.8.7:53", IsNotFound: r.notFound}
}

// A failed lookup does not name the server's internal DNS server: the
// error reaches the tenant in GET /jobs/{id}.
func TestLookupErrorWithoutDNSServer(t *testing.T) {
	for _, notFound := range []bool{false, true} {
		e := newEnv(t)
		id := e.finished(t, "https://hook.example/cb")
		e.deliverer(Options{Resolver: dnsResolver{notFound}}).RunDue(context.Background())
		x := e.delivery(t, id)
		if x.State != store.DeliveryPending || !strings.Contains(x.LastError, "hook.example") || strings.Contains(x.LastError, "10.9.8.7") {
			t.Errorf("not found %v: %+v", notFound, x)
		}
	}
}

// A tenant whose receiver does not answer takes at most half the slots:
// another tenant's delivery goes out meanwhile instead of waiting behind
// the backlog until the attempts time out.
func TestSlowTenantDoesNotHoldEverySlot(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	fast := newReceiver(t, 200)
	for range 3 {
		e.finished(t, slow.URL)
	}
	beta, err := e.db.CreateTenant(ctx, "beta", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.db.SetTenantCallbackSecret(ctx, beta.ID, secret); err != nil {
		t.Fatal(err)
	}
	eb := &env{db: e.db, clock: e.clock, tenant: beta}
	id := eb.finished(t, fast.URL)
	d := e.deliverer(Options{Policy: insecureLocal, Concurrency: 2, Timeout: time.Minute, Poll: 10 * time.Millisecond})
	cctx, cancel := context.WithCancel(ctx)
	d.Start(cctx)
	defer func() {
		cancel()
		close(release)
		d.Wait()
	}()
	deadline := time.Now().Add(5 * time.Second)
	for fast.count() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("beta's delivery waited behind acme's receiver that does not answer")
		}
		time.Sleep(10 * time.Millisecond)
	}
	for eb.delivery(t, id).State != store.DeliveryDelivered {
		if time.Now().After(deadline) {
			t.Fatalf("beta's delivery: %+v", eb.delivery(t, id))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A tenant alone uses every slot: the share only holds when others wait.
func TestTenantAloneUsesEverySlot(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	release := make(chan struct{})
	var inFlight, most atomic.Int64
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := inFlight.Add(1)
		for {
			m := most.Load()
			if n <= m || most.CompareAndSwap(m, n) {
				break
			}
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
		inFlight.Add(-1)
	}))
	defer slow.Close()
	for range 3 {
		e.finished(t, slow.URL)
	}
	d := e.deliverer(Options{Policy: insecureLocal, Concurrency: 2, Timeout: time.Minute, Poll: 10 * time.Millisecond})
	cctx, cancel := context.WithCancel(ctx)
	d.Start(cctx)
	defer func() {
		cancel()
		close(release)
		d.Wait()
	}()
	deadline := time.Now().Add(5 * time.Second)
	for most.Load() < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("at most %d attempts at once, want both slots", most.Load())
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if m := most.Load(); m != 2 {
		t.Fatalf("%d attempts at once with 2 slots", m)
	}
}

// callback.allow_networks opens single internal networks without
// allow_private, and callback.deny_networks closes networks also with
// allow_private; a deny wins over an allow.
func TestAllowAndDenyNetworks(t *testing.T) {
	allow, err := ParseNetworks([]string{"10.20.0.0/16", "fd00:1::/32"})
	if err != nil {
		t.Fatal(err)
	}
	deny, _ := ParseNetworks([]string{"10.20.9.0/24", "93.184.215.0/24", "169.254.169.254/32"})
	if _, err := ParseNetworks([]string{"10.0.0.1"}); err == nil {
		t.Error("an address without length accepted")
	}
	p := Policy{Allow: allow, Deny: deny}
	for ip, want := range map[string]bool{
		"10.20.1.2": true, "::ffff:10.20.1.2": true, "fd00:1::5": true, "10.21.0.1": false, "127.0.0.1": false,
		"10.20.9.1": false, "93.184.215.14": false, "93.184.216.34": true,
	} {
		if got := p.allowed(netip.MustParseAddr(ip)); got != want {
			t.Errorf("%s: allowed %v, want %v", ip, got, want)
		}
	}
	mapped, _ := ParseNetworks([]string{"::ffff:10.30.0.0/112"})
	if (Policy{AllowPrivate: true, Deny: mapped}).allowed(netip.MustParseAddr("10.30.0.7")) {
		t.Error("a deny written as an IPv4-mapped network does not hold")
	}
	zoned := Policy{AllowPrivate: true, Deny: []netip.Prefix{netip.MustParsePrefix("fe80::/10")}}
	if _, err := zoned.CheckURL("https://[fe80::1%25eth0]/hook", nil); err == nil {
		t.Error("an address with a zone passed a deny of its network")
	}
	noLoop := Policy{AllowPrivate: true, Deny: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}}
	for _, u := range []string{"https://0.0.0.0/hook", "https://[::]/hook", "https://[::ffff:0.0.0.0]/hook", "https://0.1.2.3/hook"} {
		if _, err := noLoop.CheckURL(u, nil); err == nil {
			t.Errorf("%s passed a deny of the loopback", u)
		}
	}
	all := Policy{AllowPrivate: true, Deny: deny}
	if all.allowed(netip.MustParseAddr("169.254.169.254")) || !all.allowed(netip.MustParseAddr("192.168.1.1")) {
		t.Error("deny_networks does not hold with allow_private")
	}
	if _, err := p.CheckURL("https://10.20.1.2/hook", nil); err != nil {
		t.Errorf("allowed network refused: %v", err)
	}
	if _, err := p.CheckURL("https://10.20.9.1/hook", nil); err == nil {
		t.Error("denied network accepted")
	}
	res := fakeResolver{"in.example": {netip.MustParseAddr("10.20.1.2")}, "out.example": {netip.MustParseAddr("93.184.215.14")}}
	if _, err := p.resolve(context.Background(), res, "in.example"); err != nil {
		t.Errorf("a name in an allowed network: %v", err)
	}
	if _, err := p.resolve(context.Background(), res, "out.example"); !errors.Is(err, ErrURL) {
		t.Errorf("a name in a denied network: %v", err)
	}
}

func TestInstrument(t *testing.T) {
	e := newEnv(t)
	ok, bad := newReceiver(t, 500, 200), newReceiver(t, 503)
	e.finished(t, ok.URL)
	e.clock.Advance(30 * time.Second)
	e.finished(t, bad.URL)
	d := e.deliverer(Options{Policy: insecureLocal, Schedule: []time.Duration{time.Minute}})
	reg := metrics.NewRegistry()
	d.Instrument(reg)
	scrape := func() string {
		var b strings.Builder
		reg.Write(context.Background(), &b)
		return b.String()
	}
	want := func(lines ...string) {
		t.Helper()
		out := scrape()
		for _, l := range lines {
			if !strings.Contains(out, l+"\n") {
				t.Errorf("no %q in\n%s", l, out)
			}
		}
	}
	e.clock.Advance(15 * time.Second)
	want(`invocheck_callback_attempts_total{result="delivered"} 0`, "invocheck_callback_pending 2")
	// The table keeps seconds and the clock of the test runs on from a
	// fraction of one (under the race detector the test may take more
	// than the rest of that second): 45 s and less than 3 s more.
	out := scrape()
	var age float64
	if _, after, ok := strings.Cut(out, "\ninvocheck_callback_oldest_pending_age_seconds "); ok {
		fmt.Sscan(after, &age)
	}
	if age < 45 || age >= 48 {
		t.Errorf("oldest pending delivery not 45 s old:\n%s", out)
	}
	d.RunDue(context.Background())
	want(`invocheck_callback_attempts_total{result="retry"} 2`, "invocheck_callback_pending 2")
	e.clock.Advance(time.Minute)
	d.RunDue(context.Background())
	want(`invocheck_callback_attempts_total{result="delivered"} 1`, `invocheck_callback_attempts_total{result="failed"} 1`,
		`invocheck_callback_attempts_total{result="retry"} 2`, "invocheck_callback_pending 0",
		"invocheck_callback_oldest_pending_age_seconds 0")
}

// Notify (the jobs manager's Ended) makes the loop deliver a callback
// at once, not at its next poll.
func TestNotifyDeliversAtOnce(t *testing.T) {
	e := newEnv(t)
	rc := newReceiver(t, 204)
	d := e.deliverer(Options{Policy: insecureLocal, Poll: time.Hour})
	ctx, cancel := context.WithCancel(context.Background())
	d.Start(ctx)
	defer func() { cancel(); d.Wait() }()
	time.Sleep(50 * time.Millisecond) // the loop's first look, before the job ends
	id := e.finished(t, rc.URL)
	d.Notify()
	deadline := time.Now().Add(5 * time.Second)
	for e.delivery(t, id).State == store.DeliveryPending && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if x := e.delivery(t, id); x.State != store.DeliveryDelivered || rc.count() != 1 {
		t.Errorf("after Notify: %+v, %d requests", x, rc.count())
	}
	// Notify does not block when a wake-up is pending already.
	for range 3 {
		d.Notify()
	}
}

// Two gateways' deliverers on one database make each attempt once: a
// delivery one of them claimed is not due for the other; a claim whose
// holder died is due again after the lease.
func TestDeliveryClaimedOnce(t *testing.T) {
	e := newEnv(t)
	rc := newReceiver(t, 200)
	const n = 12
	for range n {
		e.finished(t, rc.URL+"/hook")
	}
	d1 := e.deliverer(Options{Policy: insecureLocal})
	d2 := e.deliverer(Options{Policy: insecureLocal})
	var wg sync.WaitGroup
	for _, d := range []*Deliverer{d1, d2} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := d.RunDue(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if c := rc.count(); c != n {
		t.Fatalf("%d requests for %d deliveries", c, n)
	}

	// A gateway claimed the delivery and died before its record.
	id := e.finished(t, rc.URL+"/hook")
	x := e.delivery(t, id)
	if err := e.db.ClaimDelivery(context.Background(), x.ID, x.Attempts, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := e.db.ClaimDelivery(context.Background(), x.ID, x.Attempts, 30*time.Second); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("claimed twice: %v", err)
	}
	if err := d1.RunDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c := rc.count(); c != n {
		t.Fatalf("an attempt under another's claim: %d requests", c)
	}
	e.clock.Advance(31 * time.Second)
	if err := d1.RunDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := e.delivery(t, id); got.State != store.DeliveryDelivered || rc.count() != n+1 {
		t.Fatalf("after the lease: %+v, %d requests", got, rc.count())
	}
}

// A report that cannot be read within Timeout (a stalled blob provider)
// ends the attempt within its claim instead of holding it past it.
func TestDeliveryBodyBounded(t *testing.T) {
	e := newEnv(t)
	rc := newReceiver(t, 200)
	id := e.finished(t, rc.URL+"/hook")
	d := e.deliverer(Options{Policy: insecureLocal, Timeout: 100 * time.Millisecond})
	d.o.Body = func(ctx context.Context, _ *store.Job) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	start := time.Now()
	if err := d.RunDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("the attempt took %s", took)
	}
	x := e.delivery(t, id)
	if x.Attempts != 1 || x.LastError != "the job's report cannot be read" || rc.count() != 0 {
		t.Fatalf("%+v, %d requests", x, rc.count())
	}
}

// A receiver's reason phrase is its own text: bytes that are not UTF-8, a
// NUL and some kilobytes of it are recorded as a bounded, valid text, so
// the attempt counts (on PostgreSQL its record failed, and the delivery
// was tried again after every claim, without end and without counting).
func TestReasonPhraseRecorded(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				buf := make([]byte, 64<<10)
				c.SetReadDeadline(time.Now().Add(5 * time.Second))
				c.Read(buf) // the request, small
				io.WriteString(c, "HTTP/1.1 500 bad \xff\xfe\x00 "+strings.Repeat("ä", 3000)+"\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
			}()
		}
	}()
	e := newEnv(t)
	id := e.finished(t, "http://"+ln.Addr().String()+"/hook")
	d := e.deliverer(Options{Policy: insecureLocal, Schedule: []time.Duration{time.Minute}})
	d.RunDue(context.Background())
	x := e.delivery(t, id)
	if x.Attempts != 1 || x.LastStatus != 500 || x.State != store.DeliveryPending {
		t.Fatalf("after one attempt: attempts %d, status %d, state %s", x.Attempts, x.LastStatus, x.State)
	}
	if !store.Storable(x.LastError) || len(x.LastError) > 600 || !strings.Contains(x.LastError, "500 bad") {
		t.Errorf("last error of %d bytes: %q", len(x.LastError), x.LastError[:min(len(x.LastError), 80)])
	}
}
