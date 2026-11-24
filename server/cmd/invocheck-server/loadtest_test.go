package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
