// Package sftptest runs an in-process SFTP server for tests: pkg/sftp's
// server over golang.org/x/crypto/ssh on a loopback port, serving a
// temporary directory.
package sftptest

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Server is a running SFTP server.
type Server struct {
	// Addr is the server's host:port.
	Addr string
	// Dir is the directory the tests use as the provider's root.
	Dir string
	// HostKey is the server's public host key in authorized_keys form.
	HostKey string
	// User and Password log in; so does the key of ClientKey.
	User, Password string
	// ClientKey is an OpenSSH private key (PEM) the server accepts.
	ClientKey []byte

	ln net.Listener
	wg sync.WaitGroup

	mu     sync.Mutex
	frozen chan struct{} // closed by Thaw; nil while answering
}

// Freeze makes the server stop answering: requests are read and held
// without an answer, as by a server that hangs, until Thaw.
func (s *Server) Freeze() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen == nil {
		s.frozen = make(chan struct{})
	}
}

// Thaw lets a frozen server answer again.
func (s *Server) Thaw() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen != nil {
		close(s.frozen)
		s.frozen = nil
	}
}

func (s *Server) hold() {
	s.mu.Lock()
	f := s.frozen
	s.mu.Unlock()
	if f != nil {
		<-f
	}
}

// gate holds what the server reads while it is frozen.
type gate struct {
	ssh.Channel
	s *Server
}

func (g gate) Read(p []byte) (int, error) {
	n, err := g.Channel.Read(p)
	g.s.hold()
	return n, err
}

// New starts a server that is stopped when the test ends.
func New(t testing.TB) *Server {
	t.Helper()
	_, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	hostSigner, err := ssh.NewSignerFromKey(hostPriv)
	if err != nil {
		t.Fatal(err)
	}
	clientPub, clientPriv, _ := ed25519.GenerateKey(rand.Reader)
	block, err := ssh.MarshalPrivateKey(clientPriv, "")
	if err != nil {
		t.Fatal(err)
	}
	authorized, _ := ssh.NewPublicKey(clientPub)

	s := &Server{Dir: t.TempDir(), User: "invocheck", Password: "s3cret-pass", ClientKey: pem.EncodeToMemory(block),
		HostKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(hostSigner.PublicKey())))}
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
			if c.User() == s.User && string(pass) == s.Password {
				return nil, nil
			}
			return nil, errors.New("denied")
		},
		PublicKeyCallback: func(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if c.User() == s.User && bytes.Equal(key.Marshal(), authorized.Marshal()) {
				return nil, nil
			}
			return nil, errors.New("denied")
		},
	}
	cfg.AddHostKey(hostSigner)
	s.ln, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.Addr = s.ln.Addr().String()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			nc, err := s.ln.Accept()
			if err != nil {
				return
			}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				s.serve(nc, cfg)
			}()
		}
	}()
	t.Cleanup(s.Close)
	return s
}

// Close stops the listener (open connections end with the test) and
// thaws the server.
func (s *Server) Close() {
	s.ln.Close()
	s.Thaw()
}

func (s *Server) serve(nc net.Conn, cfg *ssh.ServerConfig) {
	defer nc.Close()
	_, chans, reqs, err := ssh.NewServerConn(nc, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for nch := range chans {
		if nch.ChannelType() != "session" {
			nch.Reject(ssh.UnknownChannelType, "session only")
			continue
		}
		ch, in, err := nch.Accept()
		if err != nil {
			return
		}
		go func() {
			for req := range in {
				// The payload is the subsystem name as an SSH string.
				ok := req.Type == "subsystem" && len(req.Payload) > 4 && string(req.Payload[4:]) == "sftp"
				req.Reply(ok, nil)
				if ok {
					srv, err := sftp.NewServer(gate{ch, s}, sftp.WithServerWorkingDirectory(s.Dir))
					if err != nil {
						ch.Close()
						return
					}
					srv.Serve()
					srv.Close()
					return
				}
			}
		}()
	}
}
