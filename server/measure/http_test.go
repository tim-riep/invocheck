package measure

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestHTTPBearerRequired(t *testing.T) {
	s := openStore(t)
	for _, secret := range []string{"s3cret-s3cret", ""} {
		srv := httptest.NewServer(Handler(s, secret, nil))
		for _, auth := range []string{"", "Bearer wrong", "Bearer s3cret-s3cre", "s3cret-s3cret", "Bearer "} {
			for _, r := range []*http.Request{
				httptest.NewRequest(http.MethodGet, srv.URL+StatsPath, nil),
				httptest.NewRequest(http.MethodPost, srv.URL+BatchesPath, strings.NewReader(`{"id":"batch-0001","events":[]}`)),
			} {
				req, _ := http.NewRequest(r.Method, r.URL.String(), r.Body)
				if auth != "" {
					req.Header.Set("Authorization", auth)
				}
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusUnauthorized {
					t.Errorf("secret %q, %s %s with %q: %d, want 401", secret, r.Method, r.URL.Path, auth, resp.StatusCode)
				}
			}
		}
		srv.Close()
	}
	if tot, _ := s.Totals(context.Background()); tot != (Totals{}) {
		t.Errorf("totals = %+v", tot)
	}
}

func TestHTTPIngestAndStats(t *testing.T) {
	s := openStore(t)
	srv := httptest.NewServer(Handler(s, "s3cret-s3cret", nil))
	defer srv.Close()
	ctx := context.Background()
	c := &Client{URL: srv.URL, Secret: "s3cret-s3cret"}
	b := Batch{ID: "0f8fad5b-d9cb-469f-a165-70867728950e", Source: "worker-1", Events: []Event{
		ev(1, ModeSync, day1, "A", "valid"), ev(1, ModeSync, day1, "A", "valid"),
		ev(2, ModeCallback, day2, "", "invalid"),
	}}
	if err := c.Send(ctx, b); err != nil {
		t.Fatal(err)
	}
	if err := c.Send(ctx, b); !errors.Is(err, ErrKnownBatch) {
		t.Fatalf("resend: %v, want ErrKnownBatch (409)", err)
	}
	rows, err := c.Stats(ctx, Query{Group: []string{ByMode}})
	if err != nil {
		t.Fatal(err)
	}
	want := []Row{
		{Mode: "callback", Checks: 1, Uncountable: 1},
		{Mode: "sync", Checks: 2, Countable: 2, Documents: 1},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("by mode: %+v, want %+v", rows, want)
	}
	rows, err = c.Stats(ctx, Query{Group: []string{ByTenant, ByDay}, From: day2, To: day2})
	if err != nil {
		t.Fatal(err)
	}
	want = []Row{{TenantID: 2, Period: "2026-11-03", Checks: 1, Uncountable: 1}}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("by tenant and day: %+v, want %+v", rows, want)
	}
	// Bad requests.
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", StatsPath + "?group=year", "", 400},
		{"GET", StatsPath + "?from=yesterday", "", 400},
		{"GET", StatsPath + "?tenant=-1", "", 400},
		{"POST", BatchesPath, `{"id":"x"}`, 400},
		{"POST", BatchesPath, `{"id":"batch-0009","events":[{"tenant":1,"mode":"sync","at":1,"verdict":"valid","countable":true,"key":"nothex"}]}`, 400},
		{"POST", BatchesPath, `not json`, 400},
		{"PUT", BatchesPath, ``, 405},
	} {
		resp, err := c.do(ctx, tc.method, tc.path, []byte(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.status {
			t.Errorf("%s %s %s: %d, want %d", tc.method, tc.path, tc.body, resp.StatusCode, tc.status)
		}
	}
	if _, err := (&Client{URL: srv.URL, Secret: "wrong"}).Stats(ctx, Query{}); !errors.Is(err, ErrStatus) {
		t.Errorf("wrong secret: %v", err)
	}
}

func TestQueryValuesRoundTrip(t *testing.T) {
	q := Query{From: day1.Truncate(24 * time.Hour), To: day2.Truncate(24 * time.Hour), TenantID: 3, Group: []string{"tenant", "week"}}
	got, err := ParseQuery(q.Values())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, q) {
		t.Errorf("%+v, want %+v", got, q)
	}
}

// A batch with fields this server does not know (a newer worker) is
// stored, not refused: a refused batch is dropped by the outbox.
func TestHTTPIngestIgnoresUnknownFields(t *testing.T) {
	s := openStore(t)
	srv := httptest.NewServer(Handler(s, "s3cret-s3cret", nil))
	defer srv.Close()
	body := `{"id":"batch-unknown-1","source":"w","future":1,"events":[` +
		`{"tenant":1,"mode":"sync","at":1767225600,"countable":false,"verdict":"valid","format":"ubl-invoice","new_field":"x"}]}`
	req, _ := http.NewRequest(http.MethodPost, srv.URL+BatchesPath, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer s3cret-s3cret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d, want 200", resp.StatusCode)
	}
	if tot, _ := s.Totals(context.Background()); tot.Events != 1 {
		t.Errorf("totals = %+v, want 1 event", tot)
	}
}

// endless yields `{},` without end and fails past limit bytes.
type endless struct{ n, limit int }

func (e *endless) Read(p []byte) (int, error) {
	if e.n > e.limit {
		return 0, errors.New("read past the events a batch may have")
	}
	for i := range p {
		p[i] = "{},"[(e.n+i)%3]
	}
	e.n += len(p)
	return len(p), nil
}

// A batch is read event by event and refused at the first event beyond
// MaxBatchEvents, not decoded whole: MaxBatchBytes of "{}," would be
// millions of events in memory before they were counted.
func TestDecodeBatchStopsAtMaxEvents(t *testing.T) {
	r := io.MultiReader(strings.NewReader(`{"id":"batch-0001","events":[`), &endless{limit: 1 << 20})
	if _, err := decodeBatch(r); !errors.Is(err, errTooManyEvents) {
		t.Fatalf("err = %v, want errTooManyEvents", err)
	}
	b, err := decodeBatch(strings.NewReader(`{"id":"a","x":{"y":[1,2]},"id":"batch-0002","source":"w","events":null}`))
	if err != nil || b.ID != "batch-0002" || b.Source != "w" || b.Events != nil {
		t.Fatalf("%+v, %v", b, err)
	}
	for _, bad := range []string{`[]`, `{"events":{}}`, `{"id":1}`, `{"id":"batch-0003"`, `{"events":[{},]}`} {
		if _, err := decodeBatch(strings.NewReader(bad)); err == nil {
			t.Errorf("%s decoded", bad)
		}
	}
	s := openStore(t)
	srv := httptest.NewServer(Handler(s, "s3cret-s3cret", nil))
	defer srv.Close()
	body := `{"id":"batch-many","events":[` + strings.Repeat(`{},`, MaxBatchEvents) + `{}]}`
	req, _ := http.NewRequest(http.MethodPost, srv.URL+BatchesPath, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer s3cret-s3cret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", resp.StatusCode)
	}
}

// The client sends to the measurement server directly, never through a
// proxy of the environment, which would see the secret and the batches
// (AG1).
func TestClientUsesNoEnvironmentProxy(t *testing.T) {
	tr, ok := defaultClient.Transport.(*http.Transport)
	if !ok || tr.Proxy != nil {
		t.Fatalf("the default client's transport takes a proxy: %#v", defaultClient.Transport)
	}
	if defaultClient.Timeout != 30*time.Second {
		t.Errorf("timeout %v", defaultClient.Timeout)
	}
}

// A batch or a statistics request whose reporter left while it was
// stored or read is answered 499 without an error logged, not 500 (review
// BO1): the reporter sends the batch again, and the store did nothing
// wrong.
func TestHTTPClientThatLeft(t *testing.T) {
	s := openStore(t)
	var logs strings.Builder
	h := Handler(s, "s3cret-s3cret", slog.New(slog.NewTextHandler(&logs, nil)))
	for _, r := range []*http.Request{
		httptest.NewRequest(http.MethodPost, BatchesPath, strings.NewReader(`{"id":"batch-0001","events":[]}`)),
		httptest.NewRequest(http.MethodGet, StatsPath, nil),
	} {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		r = r.WithContext(ctx)
		r.Header.Set("Authorization", "Bearer s3cret-s3cret")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != StatusClientClosed {
			t.Errorf("%s %s: status %d, want %d: %s", r.Method, r.URL.Path, w.Code, StatusClientClosed, w.Body)
		}
	}
	if strings.Contains(logs.String(), "level=ERROR") {
		t.Errorf("logs:\n%s", logs.String())
	}
	if tot, _ := s.Totals(context.Background()); tot != (Totals{}) {
		t.Errorf("totals = %+v", tot)
	}
}
