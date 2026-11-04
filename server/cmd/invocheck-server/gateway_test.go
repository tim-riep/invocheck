package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/config"
	"github.com/tim-riep/invocheck/server/measure"
)

func listen(t *testing.T) (net.Listener, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln, "http://" + ln.Addr().String()
}

// The three roles of a distributed setup in one test: a measurement
// server, a worker that reports to it and a gateway in front of the
// worker. A check through the gateway is done by the worker and counted
// by the measurement server.
func TestServeGatewayWorker(t *testing.T) {
	const msecret, wsecret = "0123456789abcdef-measure", "0123456789abcdef-workers"
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx, stop := context.WithCancel(context.Background())
	var dones []chan error
	run := func(cfg config.Config, ln net.Listener) {
		if err := cfg.Validate(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		dones = append(dones, done)
		go func() { done <- serve(ctx, cfg, log, ln) }()
	}
	defer func() {
		stop()
		for _, d := range dones {
			if err := <-d; err != nil {
				t.Errorf("serve: %v", err)
			}
		}
	}()

	mln, murl := listen(t)
	mc := config.Default()
	mc.Role, mc.DataDir, mc.Measurement.SharedSecret = config.RoleMeasurement, t.TempDir(), msecret
	run(mc, mln)

	wln, wurl := listen(t)
	wc := config.Default()
	wc.Role, wc.DataDir = config.RoleWorker, t.TempDir()
	wc.Workers.SharedSecret, wc.Workers.Slots = wsecret, 2
	wc.Measurement.URL, wc.Measurement.SharedSecret = murl, msecret
	wc.Measurement.BatchInterval = config.Duration(100 * time.Millisecond)
	run(wc, wln)

	gc := config.Default()
	gc.Role, gc.DataDir = config.RoleGateway, t.TempDir()
	gc.Workers.Remote, gc.Workers.SharedSecret = []string{wurl}, wsecret
	gc.Workers.HealthInterval = config.Duration(100 * time.Millisecond)
	gc.Measurement.URL, gc.Measurement.SharedSecret = murl, msecret
	var out, errb bytes.Buffer
	if code := command(gc, []string{"tenant", "create", "acme"}, nil, &out, &errb); code != 0 {
		t.Fatal(errb.String())
	}
	out.Reset()
	if code := command(gc, []string{"apikey", "create", "acme"}, nil, &out, &errb); code != 0 {
		t.Fatal(errb.String())
	}
	key := strings.TrimSpace(out.String())
	gln, gurl := listen(t)
	run(gc, gln)

	// The worker's own endpoints.
	for path, want := range map[string]int{"/healthz": 200, "/internal/v1/healthz": 401, "/acme/api/v1/check": 404} {
		resp, err := http.Get(wurl + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("worker GET %s: %d, want %d", path, resp.StatusCode, want)
		}
	}
	// The gateway is ready once it has seen the worker.
	deadline := time.Now().Add(10 * time.Second)
	for {
		resp, err := http.Get(gurl + "/readyz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("gateway not ready: %v %v", resp, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	invoice := readFile(t, "../../../tests/ubl/BASE/valid-header-invoice.xml")
	req, _ := http.NewRequest("POST", gurl+"/acme/api/v1/check?html=1", bytes.NewReader(invoice))
	req.Header.Set("Content-Type", "application/xml")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("X-Invocheck-Verdict") != "valid" || !strings.Contains(string(body), `"html":"`) {
		t.Fatalf("check through the gateway: %s %.300s", resp.Status, body)
	}
	// The worker reports the check to the measurement server.
	c := &measure.Client{URL: murl, Secret: msecret}
	for {
		rows, err := c.Stats(ctx, measure.Query{Group: []string{measure.ByMode}})
		if err == nil && len(rows) == 1 && rows[0] == (measure.Row{Mode: "sync", Checks: 1, Countable: 1, Documents: 1}) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("not measured: %+v %v", rows, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
