package main

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-smtp"
)

type testRelay struct {
	mu sync.Mutex
	to []string
}

func (r *testRelay) NewSession(*smtp.Conn) (smtp.Session, error) { return &testRelaySession{r}, nil }

type testRelaySession struct{ r *testRelay }

func (s *testRelaySession) Mail(string, *smtp.MailOptions) error { return nil }
func (s *testRelaySession) Rcpt(to string, _ *smtp.RcptOptions) error {
	s.r.mu.Lock()
	s.r.to = append(s.r.to, to)
	s.r.mu.Unlock()
	return nil
}
func (s *testRelaySession) Data(r io.Reader) error { _, err := io.Copy(io.Discard, r); return err }
func (s *testRelaySession) Reset()                 {}
func (s *testRelaySession) Logout() error          { return nil }

func TestNotifyCommands(t *testing.T) {
	dir := t.TempDir()
	if code, _, errs := cli(t, dir, "", "notify", "test", "ops@example.com"); code != 1 || !strings.Contains(errs, "notifications are off") {
		t.Fatalf("test without notify: %d %s", code, errs)
	}
	rl := &testRelay{}
	srv := smtp.NewServer(rl)
	srv.Domain = "localhost"
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	os.WriteFile(filepath.Join(dir, "server.yaml"), []byte("data_dir: "+filepath.Join(dir, "data")+
		"\nnotify:\n  smtp_host: 127.0.0.1\n  smtp_port: "+port+"\n  security: plain\n  from: invocheck@example.com\n"), 0o600)
	mustOK := func(args ...string) string {
		t.Helper()
		code, out, errs := cli(t, dir, "", args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errs)
		}
		return out
	}
	if out := mustOK("notify", "test", "Ops@Example.com"); !strings.Contains(out, "test mail sent to ops@example.com") {
		t.Fatalf("test: %s", out)
	}
	rl.mu.Lock()
	got := strings.Join(rl.to, ",")
	rl.mu.Unlock()
	if got != "ops@example.com" {
		t.Fatalf("recipients %s", got)
	}
	if code, _, _ := cli(t, dir, "", "notify", "test", "nobody"); code != 1 {
		t.Fatal("a bad address was taken")
	}
	mustOK("tenant", "create", "acme")
	mustOK("user", "create", "-role", "owner", "acme", "ann@acme.example")
	mustOK("apikey", "create", "-expires", (48 * time.Hour).String(), "acme")
	if out := mustOK("notify", "pending"); !strings.Contains(out, "acme\tpending\tapikey\t[ann@acme.example]\t") {
		t.Fatalf("pending: %q", out)
	}
}
