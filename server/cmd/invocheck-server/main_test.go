package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrintConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "server.yaml")
	os.WriteFile(p, []byte("tenants: [acme]\nhttp: {listen: ':9000'}\n"), 0o600)
	t.Setenv("INVOCHECK_HTTP_MAX_BODY", "1MiB")
	var out, errb bytes.Buffer
	if code := run([]string{"-config", p, "-print-config"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	for _, want := range []string{"listen: :9000", "max_body: 1MiB", "- acme", "role: all-in-one"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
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
