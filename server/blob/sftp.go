package blob

import (
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"net"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// SFTPOptions configure an SFTP provider.
type SFTPOptions struct {
	// Addr is host:port (port 22 if missing).
	Addr string
	User string
	// Password and Key (a PEM or OpenSSH private key) authenticate; at
	// least one is needed. The key is tried first.
	Password string
	Key      []byte
	// HostKey pins the server's host key: an authorized_keys line
	// ("ssh-ed25519 AAAA...") or a SHA256 fingerprint ("SHA256:...").
	// Any other key is refused.
	HostKey string
	// Root is the remote directory of the objects; "" is the login
	// directory.
	Root string
	// Timeout of the connection (default 15s).
	Timeout time.Duration
}

// SFTP is the SFTP provider: objects are files below a remote root
// directory. It keeps one SSH connection, opened on first use and opened
// again after it broke.
type SFTP struct {
	o      SFTPOptions
	config *ssh.ClientConfig

	mu     sync.Mutex
	conn   *ssh.Client
	client *sftp.Client
	closed bool
}

// ErrHostKey is returned when the server's host key is not the pinned one.
var ErrHostKey = errors.New("blob: sftp: the server's host key does not match host_key")

// NewSFTP checks the options; it does not connect.
func NewSFTP(o SFTPOptions) (*SFTP, error) {
	if o.Addr == "" || o.User == "" {
		return nil, errors.New("blob: sftp: host and user are required")
	}
	if _, _, err := net.SplitHostPort(o.Addr); err != nil {
		o.Addr = net.JoinHostPort(o.Addr, "22")
	}
	if o.Timeout <= 0 {
		o.Timeout = 15 * time.Second
	}
	o.Root = strings.TrimSuffix(o.Root, "/")
	if o.Root == "" {
		o.Root = "."
	}
	check, algos, err := pinHostKey(o.HostKey)
	if err != nil {
		return nil, err
	}
	var auth []ssh.AuthMethod
	if len(o.Key) > 0 {
		signer, err := ssh.ParsePrivateKey(o.Key)
		if err != nil {
			return nil, fmt.Errorf("blob: sftp: the private key: %w", err)
		}
		auth = append(auth, ssh.PublicKeys(signer))
	}
	if o.Password != "" {
		auth = append(auth, ssh.Password(o.Password))
	}
	if len(auth) == 0 {
		return nil, errors.New("blob: sftp: a password or a key is required")
	}
	return &SFTP{o: o, config: &ssh.ClientConfig{
		User:              o.User,
		Auth:              auth,
		HostKeyCallback:   check,
		HostKeyAlgorithms: algos,
		Timeout:           o.Timeout,
	}}, nil
}

// pinHostKey returns the host key check of the pinned key and, for a
// pinned public key, the algorithms that make the server present that key.
func pinHostKey(pin string) (ssh.HostKeyCallback, []string, error) {
	pin = strings.TrimSpace(pin)
	if pin == "" {
		return nil, nil, errors.New("blob: sftp: host_key is required")
	}
	if strings.HasPrefix(pin, "SHA256:") {
		return func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if subtle.ConstantTimeCompare([]byte(ssh.FingerprintSHA256(key)), []byte(pin)) != 1 {
				return ErrHostKey
			}
			return nil
		}, nil, nil
	}
	want, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pin))
	if err != nil {
		return nil, nil, fmt.Errorf("blob: sftp: host_key: %w", err)
	}
	algos := []string{want.Type()}
	if want.Type() == ssh.KeyAlgoRSA {
		algos = []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA}
	}
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		if !bytes.Equal(key.Marshal(), want.Marshal()) {
			return ErrHostKey
		}
		return nil
	}, algos, nil
}

// get returns the client, connecting if needed.
func (s *SFTP) get(ctx context.Context) (*sftp.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errors.New("blob: sftp: closed")
	}
	if s.client != nil {
		return s.client, nil
	}
	d := net.Dialer{Timeout: s.o.Timeout}
	nc, err := d.DialContext(ctx, "tcp", s.o.Addr)
	if err != nil {
		return nil, fmt.Errorf("blob: sftp: %w", err)
	}
	nc.SetDeadline(time.Now().Add(s.o.Timeout))
	c, chans, reqs, err := ssh.NewClientConn(nc, s.o.Addr, s.config)
	if err != nil {
		nc.Close()
		if errors.Is(err, ErrHostKey) {
			return nil, ErrHostKey
		}
		return nil, fmt.Errorf("blob: sftp: %w", err)
	}
	nc.SetDeadline(time.Time{})
	conn := ssh.NewClient(c, chans, reqs)
	client, err := sftp.NewClient(conn)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("blob: sftp: %w", err)
	}
	s.conn, s.client = conn, client
	go func() {
		// Forget the connection when it breaks, so the next call dials.
		conn.Wait()
		s.mu.Lock()
		if s.conn == conn {
			s.conn, s.client = nil, nil
		}
		s.mu.Unlock()
		client.Close()
	}()
	return client, nil
}

// do runs op with a client; a broken connection is dialled again and op
// retried once if retry is set.
func (s *SFTP) do(ctx context.Context, retry bool, op func(*sftp.Client) error) error {
	for attempt := 0; ; attempt++ {
		c, err := s.get(ctx)
		if err != nil {
			return err
		}
		err = op(c)
		if err == nil || !lostConn(err) {
			return err
		}
		s.drop(c)
		if !retry || attempt > 0 {
			return fmt.Errorf("blob: sftp: %w", err)
		}
	}
}

func lostConn(err error) bool {
	return errors.Is(err, sftp.ErrSSHFxConnectionLost) || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed)
}

func (s *SFTP) drop(c *sftp.Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == c {
		s.conn.Close()
		s.conn, s.client = nil, nil
	}
}

func (s *SFTP) path(key string) string { return path.Join(s.o.Root, key) }

// Put writes a temporary file next to the object (creating the
// directories) and renames it in place.
func (s *SFTP) Put(ctx context.Context, key string, r io.Reader, size int64) error {
	key, err := CleanKey(key)
	if err != nil {
		return err
	}
	return s.do(ctx, false, func(c *sftp.Client) error {
		p := s.path(key)
		dir := path.Dir(p)
		if err := c.MkdirAll(dir); err != nil {
			return fmt.Errorf("blob: sftp: mkdir %s: %w", dir, err)
		}
		tmp := path.Join(dir, fmt.Sprintf(".tmp-%d-%d", os.Getpid(), tmpSeq.Add(1)))
		w, err := c.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
		if err != nil {
			return fmt.Errorf("blob: sftp: %w", err)
		}
		n, err := w.ReadFrom(ctxReader{ctx, r})
		if err == nil && size >= 0 && n != size {
			err = fmt.Errorf("blob: sftp: %s: wrote %d bytes, expected %d", key, n, size)
		}
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		if err == nil {
			err = s.rename(c, tmp, p)
		}
		if err != nil {
			c.Remove(tmp)
			return err
		}
		return nil
	})
}

// rename replaces dst with src: POSIX rename where the server has it,
// else remove and rename.
func (s *SFTP) rename(c *sftp.Client, src, dst string) error {
	if _, ok := c.HasExtension("posix-rename@openssh.com"); ok {
		if err := c.PosixRename(src, dst); err != nil {
			return fmt.Errorf("blob: sftp: rename: %w", err)
		}
		return nil
	}
	if err := c.Remove(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("blob: sftp: replace: %w", err)
	}
	if err := c.Rename(src, dst); err != nil {
		return fmt.Errorf("blob: sftp: rename: %w", err)
	}
	return nil
}

// Get opens the remote file.
func (s *SFTP) Get(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	key, err := CleanKey(key)
	if err != nil {
		return nil, 0, err
	}
	var f *sftp.File
	var size int64
	err = s.do(ctx, true, func(c *sftp.Client) error {
		var err error
		f, err = c.Open(s.path(key))
		if errors.Is(err, fs.ErrNotExist) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() {
			f.Close()
			if err != nil && lostConn(err) {
				return err
			}
			return ErrNotFound
		}
		size = st.Size()
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, 0, ErrNotFound
		}
		return nil, 0, fmt.Errorf("blob: sftp: %w", err)
	}
	return f, size, nil
}

// Delete removes the file and the directories it leaves empty, up to the
// root.
func (s *SFTP) Delete(ctx context.Context, key string) error {
	key, err := CleanKey(key)
	if err != nil {
		return err
	}
	return s.do(ctx, true, func(c *sftp.Client) error {
		if err := c.Remove(s.path(key)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			if lostConn(err) {
				return err
			}
			return fmt.Errorf("blob: sftp: %w", err)
		}
		for dir := path.Dir(key); dir != "."; dir = path.Dir(dir) {
			if c.RemoveDirectory(s.path(dir)) != nil {
				break
			}
		}
		return nil
	})
}

// List walks the remote directory of the prefix. Entries whose name starts
// with a dot (temporary files) and anything but regular files and
// directories (symbolic links) are skipped.
func (s *SFTP) List(ctx context.Context, prefix string) iter.Seq2[Object, error] {
	return func(yield func(Object, error) bool) {
		prefix, err := CleanPrefix(prefix)
		if err != nil {
			yield(Object{}, err)
			return
		}
		start := ""
		if i := strings.LastIndexByte(prefix, '/'); i > 0 {
			start = prefix[:i]
		}
		var objs []Object
		err = s.do(ctx, true, func(c *sftp.Client) error {
			objs = objs[:0]
			var walk func(dir string) error
			walk = func(dir string) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				entries, err := c.ReadDir(s.path(dir))
				if err != nil {
					if errors.Is(err, fs.ErrNotExist) {
						return nil
					}
					return err
				}
				for _, e := range entries {
					if strings.HasPrefix(e.Name(), ".") {
						continue
					}
					k := e.Name()
					if dir != "" {
						k = dir + "/" + k
					}
					switch {
					case e.IsDir():
						if strings.HasPrefix(k+"/", prefix) || strings.HasPrefix(prefix, k+"/") {
							if err := walk(k); err != nil {
								return err
							}
						}
					case e.Mode().IsRegular() && strings.HasPrefix(k, prefix):
						objs = append(objs, Object{Key: k, Size: e.Size(), Modified: e.ModTime().UTC()})
					}
				}
				return nil
			}
			return walk(start)
		})
		sort.Slice(objs, func(i, j int) bool { return objs[i].Key < objs[j].Key })
		for _, o := range objs {
			if !yield(o, nil) {
				return
			}
		}
		if err != nil {
			yield(Object{}, fmt.Errorf("blob: sftp: list: %w", err))
		}
	}
}

// Close closes the connection.
func (s *SFTP) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	if s.conn != nil {
		s.client.Close()
		err := s.conn.Close()
		s.conn, s.client = nil, nil
		return err
	}
	return nil
}

var _ Store = (*SFTP)(nil)

// DropConnection closes the connection as a network failure would (tests).
func (s *SFTP) DropConnection() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil {
		s.conn.Close()
	}
}
