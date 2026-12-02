package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/config"
)

func TestPrintConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "server.yaml")
	os.WriteFile(p, []byte("http: {listen: ':9000'}\n"), 0o600)
	t.Setenv("INVOCHECK_HTTP_MAX_BODY", "1MiB")
	var out, errb bytes.Buffer
	if code := run([]string{"-config", p, "-print-config"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	for _, want := range []string{"listen: :9000", "max_body: 1MiB", "role: all-in-one"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
}

// A variable with the prefix that is no key is named on stderr (Load
// ignores it); the keys are not.
func TestUnknownEnvironmentWarned(t *testing.T) {
	t.Setenv("INVOCHECK_HTTP_MAX_BODY", "1MiB")
	t.Setenv("INVOCHECK_HTTP_MAX_BDOY", "2MiB")
	var out, errb bytes.Buffer
	if code := run([]string{"-print-config"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.Contains(errb.String(), "warning: INVOCHECK_HTTP_MAX_BDOY is no configuration key") {
		t.Errorf("no warning of the unknown variable: %q", errb.String())
	}
	if strings.Contains(errb.String(), "INVOCHECK_HTTP_MAX_BODY") {
		t.Errorf("a key is warned of: %q", errb.String())
	}
}

func TestBadConfig(t *testing.T) {
	t.Setenv("INVOCHECK_ROLE", "boss")
	var out, errb bytes.Buffer
	if code := run([]string{"-print-config"}, &out, &errb); code != 1 || !strings.Contains(errb.String(), "role") {
		t.Errorf("exit %d: %s", code, errb.String())
	}
}

func TestHealthcheckProbeFails(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"-healthcheck", "http://127.0.0.1:1/healthz"}, &out, &errb); code != 1 {
		t.Errorf("exit %d", code)
	}
}

// serve wires the all-in-one role: a check through the real listener, then
// a clean stop.
func TestServe(t *testing.T) {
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
	key := strings.TrimSpace(out.String())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), ln) }()
	b, err := os.ReadFile("../../../tests/ubl/BASE/valid-header-invoice.xml")
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("POST", "http://"+ln.Addr().String()+"/acme/api/v1/check", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/xml")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), `"verdict":"valid"`) {
		t.Errorf("%s %s", resp.Status, body)
	}
	// The check is a job in data_dir/buffer.
	id := resp.Header.Get("X-Invocheck-Id")
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "buffer", "acme", id, "report.json")); err != nil {
		t.Error(err)
	}
	req, _ = http.NewRequest("GET", "http://"+ln.Addr().String()+"/acme/api/v1/jobs/"+id, nil)
	req.Header.Set("Authorization", "Bearer "+key)
	if resp, err = http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), `"mode":"sync"`) {
		t.Errorf("GET job: %s %s", resp.Status, body)
	}
	stop()
	if err := <-done; err != nil {
		t.Errorf("serve: %v", err)
	}
}

// TestCheckerOptions: the library gets the input limits of the
// configuration, the node limit too, in every role that checks.
func TestCheckerOptions(t *testing.T) {
	cfg := config.Default()
	cfg.HTTP.MaxBody, cfg.HTTP.MaxNodes = 1<<20, 1234
	o := checkerOptions(cfg)
	if o.MaxInputSize != 1<<20 || o.MaxNodes != 1234 || !o.SkipHTML {
		t.Errorf("%+v", o)
	}
}
