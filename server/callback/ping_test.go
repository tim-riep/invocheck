package callback

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/auth"
	"github.com/tim-riep/invocheck/server/store"
)

// TestTestDelivery: a test delivery is signed like a job's, names itself
// in X-Invocheck-Test, reports the receiver's answer, passes the guard
// and the tenant's hosts, needs a secret, and is bounded per tenant.
func TestTestDelivery(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	rc := newReceiver(t, 204, 503)
	d := e.deliverer(Options{Policy: insecureLocal, TestLimit: auth.NewLimiter(3, TestEvery)})

	res, err := d.Test(ctx, e.tenant.ID, rc.URL+"/hook")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Delivered || res.Status != 204 || res.Error != "" || res.URL != rc.URL+"/hook" {
		t.Fatalf("result = %+v", res)
	}
	if rc.count() != 1 {
		t.Fatalf("requests = %d", rc.count())
	}
	req, b := rc.reqs[0], rc.bodies[0]
	if req.Header.Get(HeaderTest) != res.ID || !strings.HasPrefix(res.ID, "test_") || req.Header.Get(HeaderJob) != "" || req.Header.Get(HeaderAttempt) != "1" {
		t.Errorf("headers = %v", req.Header)
	}
	ts, _ := strconv.ParseInt(req.Header.Get(HeaderTimestamp), 10, 64)
	if !Verify(secret, ts, b, req.Header.Get(HeaderSignature)) || res.Timestamp != ts || res.Signature != req.Header.Get(HeaderSignature) || res.Body != string(b) {
		t.Errorf("signature: result %+v, headers %v", res, req.Header)
	}
	var tb TestBody
	if err := json.Unmarshal(b, &tb); err != nil || tb.Event != "test" || tb.ID != res.ID || tb.Tenant != "acme" || tb.SentAt.IsZero() {
		t.Errorf("body = %s (%v)", b, err)
	}

	// A refusal of the receiver is a result, not an error; no retry.
	res, err = d.Test(ctx, e.tenant.ID, rc.URL+"/hook")
	if err != nil || res.Delivered || res.Status != 503 || !strings.Contains(res.Error, "503") {
		t.Fatalf("refused: %+v, %v", res, err)
	}
	// No answer: status 0 and the transport's error.
	res, err = d.Test(ctx, e.tenant.ID, "http://127.0.0.1:1/hook")
	if err != nil || res.Delivered || res.Status != 0 || res.Error == "" {
		t.Fatalf("no answer: %+v, %v", res, err)
	}
	// The tenant used its three: the fourth waits.
	if _, err := d.Test(ctx, e.tenant.ID, rc.URL+"/hook"); !errors.Is(err, ErrTestLimit) {
		t.Fatalf("over the limit: %v", err)
	}
	if rc.count() != 2 {
		t.Fatalf("requests = %d", rc.count())
	}

	// The guard: a private address without allow_private, an http URL
	// without allow_insecure, a host outside the tenant's list.
	g := e.deliverer(Options{})
	for _, u := range []string{rc.URL + "/hook", "http://example.com/hook", "ftp://example.com/"} {
		if _, err := g.Test(ctx, e.tenant.ID, u); !errors.Is(err, ErrURL) {
			t.Errorf("%s: %v", u, err)
		}
	}
	if err := e.db.SetTenantCallbackHosts(ctx, e.tenant.ID, []string{"hooks.example.org"}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deliverer(Options{Policy: insecureLocal}).Test(ctx, e.tenant.ID, rc.URL+"/hook"); !errors.Is(err, ErrURL) {
		t.Errorf("outside the hosts: %v", err)
	}
	if err := e.db.SetTenantCallbackHosts(ctx, e.tenant.ID, nil); err != nil {
		t.Fatal(err)
	}
	// Without a secret nothing is sent.
	if err := e.db.SetTenantCallbackSecret(ctx, e.tenant.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deliverer(Options{Policy: insecureLocal}).Test(ctx, e.tenant.ID, rc.URL+"/hook"); !errors.Is(err, ErrNoSecret) {
		t.Errorf("no secret: %v", err)
	}
	if rc.count() != 2 {
		t.Fatalf("requests = %d", rc.count())
	}
	// Nor for a disabled tenant.
	if err := e.db.SetTenantCallbackSecret(ctx, e.tenant.ID, secret); err != nil {
		t.Fatal(err)
	}
	if err := e.db.SetTenantEnabled(ctx, e.tenant.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deliverer(Options{Policy: insecureLocal}).Test(ctx, e.tenant.ID, rc.URL+"/hook"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("disabled: %v", err)
	}
}
