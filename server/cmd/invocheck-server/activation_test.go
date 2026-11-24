package main

import (
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// rawFD returns a duplicate of f's descriptor that no *os.File owns, as
// systemd would pass it, and closes f.
func rawFD(t *testing.T, f *os.File) int {
	t.Helper()
	fd, err := syscall.Dup(int(f.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	return fd
}

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestActivationNone(t *testing.T) {
	for name, m := range map[string]map[string]string{
		"no variables":  {},
		"other process": {"LISTEN_PID": strconv.Itoa(os.Getpid() + 1), "LISTEN_FDS": "1"},
		"zero sockets":  {"LISTEN_PID": strconv.Itoa(os.Getpid()), "LISTEN_FDS": "0"},
	} {
		ln, err := activatedFrom(env(m), os.Getpid(), 1000)
		if ln != nil || err != nil {
			t.Errorf("%s: got %v, %v; want no listener, no error", name, ln, err)
		}
	}
}

func TestActivationErrors(t *testing.T) {
	pid := strconv.Itoa(os.Getpid())
	for fds, want := range map[string]string{"x": "invalid LISTEN_FDS", "-1": "invalid LISTEN_FDS", "2": "2 sockets passed"} {
		_, err := activatedFrom(env(map[string]string{"LISTEN_PID": pid, "LISTEN_FDS": fds}), os.Getpid(), 1000)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("LISTEN_FDS=%s: error %v, want %q", fds, err, want)
		}
	}
}

// TestActivationServes passes a listening TCP socket by its descriptor
// and serves HTTP on the listener built from it.
func TestActivationServes(t *testing.T) {
	orig, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f, err := orig.(*net.TCPListener).File() // a duplicate descriptor
	if err != nil {
		t.Fatal(err)
	}
	addr := orig.Addr().String()
	orig.Close()
	ln, err := activatedFrom(env(map[string]string{"LISTEN_PID": strconv.Itoa(os.Getpid()), "LISTEN_FDS": "1"}), os.Getpid(), rawFD(t, f))
	if err != nil || ln == nil {
		t.Fatalf("activatedFrom: %v, %v", ln, err)
	}
	defer ln.Close()
	if ln.Addr().String() != addr {
		t.Errorf("address %s, want %s", ln.Addr(), addr)
	}
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok") }))
	resp, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "ok" {
		t.Errorf("body %q", b)
	}
}

func TestActivationRejectsDatagram(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	f, err := pc.(*net.UDPConn).File()
	if err != nil {
		t.Fatal(err)
	}
	_, err = activatedFrom(env(map[string]string{"LISTEN_PID": strconv.Itoa(os.Getpid()), "LISTEN_FDS": "1"}), os.Getpid(), rawFD(t, f))
	if err == nil {
		t.Fatal("a UDP socket was accepted")
	}
}

// A Unix socket is refused: its peers have no address, so the login
// limits per address would be one for every client.
func TestActivationRejectsUnix(t *testing.T) {
	ul, err := net.Listen("unix", t.TempDir()+"/s")
	if err != nil {
		t.Fatal(err)
	}
	defer ul.Close()
	f, err := ul.(*net.UnixListener).File()
	if err != nil {
		t.Fatal(err)
	}
	_, err = activatedFrom(env(map[string]string{"LISTEN_PID": strconv.Itoa(os.Getpid()), "LISTEN_FDS": "1"}), os.Getpid(), rawFD(t, f))
	if err == nil || !strings.Contains(err.Error(), "not a TCP stream socket") {
		t.Fatalf("a Unix socket: %v", err)
	}
}
