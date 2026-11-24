package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"syscall"
)

// listenFDsStart is the first file descriptor systemd passes (SD_LISTEN_FDS_START).
const listenFDsStart = 3

// activatedListener returns the listening socket systemd passed to this
// process (socket activation, LISTEN_PID and LISTEN_FDS), or nil if it
// passed none. It serves the role's main address (http.listen,
// workers.listen or measurement.listen); the metrics listener always
// listens itself. More than one socket, or one that is not TCP, is an
// error. The variables are removed, so no child process takes them for
// its own.
func activatedListener() (net.Listener, error) {
	ln, err := activatedFrom(os.Getenv, os.Getpid(), listenFDsStart)
	os.Unsetenv("LISTEN_PID")
	os.Unsetenv("LISTEN_FDS")
	os.Unsetenv("LISTEN_FDNAMES")
	return ln, err
}

// activatedFrom is activatedListener with the environment, the process
// id and the first descriptor given (tests).
func activatedFrom(getenv func(string) string, pid, first int) (net.Listener, error) {
	if getenv("LISTEN_PID") == "" {
		return nil, nil
	}
	if p, err := strconv.Atoi(getenv("LISTEN_PID")); err != nil || p != pid {
		return nil, nil // meant for another process
	}
	n, err := strconv.Atoi(getenv("LISTEN_FDS"))
	switch {
	case err != nil || n < 0:
		return nil, fmt.Errorf("socket activation: invalid LISTEN_FDS %q", getenv("LISTEN_FDS"))
	case n == 0:
		return nil, nil
	case n > 1:
		return nil, fmt.Errorf("socket activation: %d sockets passed, invocheck-server takes one", n)
	}
	syscall.CloseOnExec(first)
	f := os.NewFile(uintptr(first), "LISTEN_FD_"+strconv.Itoa(first))
	defer f.Close() // FileListener holds its own descriptor
	ln, err := net.FileListener(f)
	if err != nil {
		return nil, fmt.Errorf("socket activation: %w", err)
	}
	// Only TCP: the server tells its clients apart by their address (the
	// login limits per address, http.trust_proxy and the logs), and the
	// peers of a Unix socket have none, so every client, behind a proxy
	// too, would share one login limit.
	if _, ok := ln.(*net.TCPListener); !ok {
		ln.Close()
		return nil, errors.New("socket activation: the socket is not a TCP stream socket (ListenStream= with a port or an address and port)")
	}
	return ln, nil
}
