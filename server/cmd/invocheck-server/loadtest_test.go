package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/config"
)

// TestLoadtestInProcess runs a small load test against a server in the
// process, with a CPU profile of it.
func TestLoadtestInProcess(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = t.TempDir() // not used: the run has a data_dir of its own
	prof := filepath.Join(t.TempDir(), "cpu.out")
	var out, errb bytes.Buffer
	code := command(cfg, []string{"loadtest", "-invoices", "../../../tests/scenarios/advance-payment/valid-*.xml", "-c", "2", "-n", "6", "-async", "0.5", "-poll", "10ms", "-lang", "en", "-cpuprofile", prof}, nil, &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
	for _, want := range []string{"in-process server", "2 invoices, 2 clients", "6 checks with a report"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "failed (") || errb.Len() > 0 {
		t.Errorf("failures:\n%s\n%s", out.String(), errb.String())
	}
	if fi, err := os.Stat(prof); err != nil || fi.Size() == 0 {
		t.Errorf("profile: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "main.db")); err == nil {
		t.Error("the configured data_dir was used")
	}
}

func TestLoadtestUsage(t *testing.T) {
	cfg := config.Default()
	for _, args := range [][]string{
		{"loadtest", "-invoices", "/nonexistent/*.xml"},
		{"loadtest", "-url", "http://localhost:1/acme/api/v1", "-cpuprofile", "x", "-invoices", "../../../tests/scenarios/advance-payment/valid-ubl.xml"},
		{"loadtest", "extra"},
	} {
		var out, errb bytes.Buffer
		if code := command(cfg, args, nil, &out, &errb); code == 0 {
			t.Errorf("%v: exit 0", args)
		}
	}
}

// TestLoadtestStaysInProcess: run with the configuration of a production
// gateway, the load test reaches none of its workers and does not report
// to its measurement server, which would count the checks of the test's
// tenant (id 1) as those of the real tenant with that id.
func TestLoadtestStaysInProcess(t *testing.T) {
	var hits atomic.Int64
	ext := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "no", http.StatusServiceUnavailable)
	}))
	defer ext.Close()
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	cfg.Role = config.RoleGateway
	cfg.Workers.Remote = []string{ext.URL}
	cfg.Workers.SharedSecret = "0123456789abcdef0123"
	cfg.Measurement.URL = ext.URL
	cfg.Measurement.SharedSecret = "0123456789abcdef0123"
	cfg.Measurement.BatchInterval = config.Duration(time.Millisecond)
	cfg.Metrics.Listen = "127.0.0.1:1" // would fail to listen
	cfg.Jobs.NoWorkerWait = 0          // without a worker, fail at once
	var out, errb bytes.Buffer
	code := command(cfg, []string{"loadtest", "-invoices", "../../../tests/scenarios/advance-payment/valid-*.xml", "-c", "2", "-n", "4", "-async", "0.5", "-poll", "10ms", "-lang", "en"}, nil, &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), "4 checks with a report") {
		t.Errorf("output:\n%s\n%s", out.String(), errb.String())
	}
	if n := hits.Load(); n > 0 {
		t.Errorf("the load test reached the configured workers or measurement server %d times", n)
	}
}

// TestLoadtestProfile runs the profile of several tenants against a
// server in the process, with callback jobs to the run's receiver.
func TestLoadtestProfile(t *testing.T) {
	cfg := config.Default()
	cfg.DataDir = t.TempDir()
	var out, errb bytes.Buffer
	code := command(cfg, []string{"loadtest", "-profile", "tenants", "-invoices", "../../../tests/scenarios/advance-payment/valid-*.xml", "-large", "50", "-c", "2", "-d", "3s", "-poll", "10ms", "-lang", "en"}, nil, &out, &errb)
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out.String(), errb.String())
	}
	for _, want := range []string{"profile tenants: 3 invoices", "noisy", "quiet-1", "quiet-3", "callback", "wait p95", "callback verdict"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "failed (") || errb.Len() > 0 {
		t.Errorf("failures:\n%s\n%s", out.String(), errb.String())
	}
}

func TestLoadtestProfileUsage(t *testing.T) {
	cfg := config.Default()
	inv := "../../../tests/scenarios/advance-payment/valid-ubl.xml"
	for _, args := range [][]string{
		{"loadtest", "-profile", "nope", "-invoices", inv},
		{"loadtest", "-profile", "tenants", "-url", "http://localhost:1/{tenant}/api/v1", "-keys", "noisy=a", "-invoices", inv},
		{"loadtest", "-profile", "tenants", "-url", "http://localhost:1/x/api/v1", "-keys", "noisy=a,quiet-1=b,quiet-2=c,quiet-3=d", "-invoices", inv},
		{"loadtest", "-large", "5", "-invoices", "../../../go.mod"},
	} {
		var out, errb bytes.Buffer
		if code := command(cfg, args, nil, &out, &errb); code == 0 {
			t.Errorf("%v: exit 0", args)
		}
	}
}
