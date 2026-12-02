package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/internal/storetest"
	"github.com/tim-riep/invocheck/server/measure"
	"github.com/tim-riep/invocheck/server/measure/outbox"
)

// The measurement role serves the ingest and statistics API and /healthz,
// with the bearer, and nothing else; an all-in-one process reports to it
// with measurement.url.
func TestServeMeasurement(t *testing.T) {
	const secret = "0123456789abcdef-secret"
	cfg := config.Default()
	cfg.Role = config.RoleMeasurement
	cfg.DataDir = t.TempDir()
	cfg.Measurement.SharedSecret = secret
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	go func() { done <- serve(ctx, cfg, log, ln) }()
	base := "http://" + ln.Addr().String()

	for path, want := range map[string]int{"/healthz": 200, "/acme/api/v1/check": 404, "/admin/": 404, measure.StatsPath: 401} {
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("GET %s: %d, want %d", path, resp.StatusCode, want)
		}
	}
	c := &measure.Client{URL: base, Secret: secret}
	e := measure.Event{TenantID: 3, Mode: measure.ModeCallback, At: measure.Minute(time.Now()), Verdict: "valid", Format: "cii",
		Countable: true, KeyHash: measure.Key{Scheme: "VAT", Identifier: "DE1", Number: "1"}.Hash(3)}
	b := measure.Batch{ID: "batch-serve-1", Source: "test", Events: []measure.Event{e, e}}
	if err := c.Send(ctx, b); err != nil {
		t.Fatal(err)
	}
	if err := c.Send(ctx, b); !errors.Is(err, measure.ErrKnownBatch) {
		t.Errorf("resend: %v", err)
	}
	// An all-in-one process sends its checks there.
	ob, err := outbox.Open(ctx, filepath.Join(t.TempDir(), "outbox.db"), c, outbox.Options{Log: log})
	if err != nil {
		t.Fatal(err)
	}
	e.Mode = measure.ModeSync
	if err := ob.Record(ctx, e); err != nil {
		t.Fatal(err)
	}
	if err := ob.Close(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	rows, err := c.Stats(ctx, measure.Query{Group: []string{measure.ByMode}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0] != (measure.Row{Mode: "callback", Checks: 2, Countable: 2, Documents: 1}) ||
		rows[1] != (measure.Row{Mode: "sync", Checks: 1, Countable: 1}) {
		t.Errorf("rows %+v", rows)
	}
	stop()
	if err := <-done; err != nil {
		t.Errorf("serve: %v", err)
	}
}

// The all-in-one role measures its checks in data_dir/measure.db.
func TestServeMeasures(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	var out, errb bytes.Buffer
	if code := command(cfg, []string{"tenant", "create", "acme"}, nil, &out, &errb); code != 0 {
		t.Fatal(errb.String())
	}
	out.Reset()
	if code := command(cfg, []string{"apikey", "create", "acme"}, nil, &out, &errb); code != 0 {
		t.Fatal(errb.String())
	}
	key := string(bytes.TrimSpace(out.Bytes()))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), ln) }()
	invoice := readFile(t, "../../../tests/ubl/BASE/valid-header-invoice.xml")
	for range 2 {
		req, _ := http.NewRequest("POST", "http://"+ln.Addr().String()+"/acme/api/v1/check", bytes.NewReader(invoice))
		req.Header.Set("Content-Type", "application/xml")
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatal(resp.Status)
		}
	}
	stop()
	if err := <-done; err != nil {
		t.Errorf("serve: %v", err)
	}
	ms, err := measure.Open(context.Background(), filepath.Join(cfg.DataDir, "measure.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	rows, err := ms.Stats(context.Background(), measure.Query{Group: []string{measure.ByMode}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0] != (measure.Row{Mode: "sync", Checks: 2, Countable: 2, Documents: 1}) {
		t.Errorf("rows %+v", rows)
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Two measurement servers on one PostgreSQL (measurement.database, HA
// milestone H7): a batch sent to one is known to the other, and either
// answers the statistics of both. Runs with INVOCHECK_TEST_PG.
func TestServeMeasurementPostgres(t *testing.T) {
	if !storetest.Postgres() {
		t.Skip("needs " + storetest.Env)
	}
	const secret = "0123456789abcdef-secret"
	dsn, err := storetest.DSN(t, "measure")
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx, stop := context.WithCancel(context.Background())
	var clients []*measure.Client
	var dones []chan error
	for range 2 {
		cfg := config.Default()
		cfg.Role = config.RoleMeasurement
		cfg.DataDir = t.TempDir()
		cfg.Measurement.SharedSecret = secret
		cfg.Measurement.Database = config.Database{Driver: config.DatabasePostgres, DSN: dsn}
		if err := cfg.Validate(); err != nil {
			t.Fatal(err)
		}
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- serve(ctx, cfg, log, ln) }()
		dones = append(dones, done)
		clients = append(clients, &measure.Client{URL: "http://" + ln.Addr().String(), Secret: secret})
	}
	// The servers stop at the end, a failed test's too, and an error of
	// theirs is reported (a server that ended early refuses connections,
	// which alone does not say why).
	defer func() {
		stop()
		for i, done := range dones {
			if err := <-done; err != nil {
				t.Errorf("serve %d: %v", i, err)
			}
		}
	}()
	e := measure.Event{TenantID: 3, Mode: measure.ModeCallback, At: measure.Minute(time.Now()), Verdict: "valid", Format: "cii",
		Countable: true, KeyHash: measure.Key{Scheme: "VAT", Identifier: "DE1", Number: "1"}.Hash(3)}
	b := measure.Batch{ID: "batch-serve-pg-1", Source: "test", Events: []measure.Event{e, e}}
	var sendErr error
	for i := range 50 { // the second server may still be starting
		if sendErr = clients[0].Send(ctx, b); sendErr == nil {
			break
		}
		time.Sleep(time.Duration(i+1) * 10 * time.Millisecond)
	}
	if sendErr != nil {
		t.Fatal(sendErr)
	}
	for i := range 50 {
		err = clients[1].Send(ctx, b)
		if errors.Is(err, measure.ErrKnownBatch) {
			break
		}
		time.Sleep(time.Duration(i+1) * 10 * time.Millisecond)
	}
	if !errors.Is(err, measure.ErrKnownBatch) {
		t.Errorf("the batch resent to the second server: %v", err)
	}
	rows, err := clients[1].Stats(ctx, measure.Query{Group: []string{measure.ByMode}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0] != (measure.Row{Mode: "callback", Checks: 2, Countable: 2, Documents: 1}) {
		t.Errorf("rows %+v", rows)
	}
}
