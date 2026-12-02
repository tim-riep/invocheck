// Package seal encrypts the objects of the archive (retention) at rest
// with envelope encryption: every tenant has data keys (AES-256), kept in
// the database wrapped (AES-256-GCM) by a master key from the
// configuration; an object is sealed with its tenant's current data key.
//
// A sealed object is a header and a sequence of chunks:
//
//	header: "\x00ICS" | version (2) | data key id (16 ASCII) | salt (32) | nonce prefix (7)
//	chunk:  AES-256-GCM(up to 64 KiB of plaintext) with its 16-byte tag
//
// Each object is sealed with a key of its own, derived from the data key
// and the object's random salt with HKDF-SHA256 (the construction of
// Tink's AES-GCM-HKDF streaming AEAD). The nonce of chunk i is the nonce
// prefix, i as a big-endian uint32 and a byte that is 1 for the last
// chunk, else 0; every chunk authenticates the header and the object's
// key as additional data.
//
// Version 1 had no salt and sealed every object with the data key
// itself, so the 7 random bytes of the nonce prefix were all that kept
// two objects' nonces apart: among the many objects of a tenant (every
// job's files in a sealed buffer and archive) two would share a nonce
// after some hundred million, and GCM with a nonce used twice gives away
// its authentication key. Version 1 objects are still read; new objects
// are always version 2. So a changed byte,
// chunks reordered, dropped or appended, an object cut off at a chunk
// boundary, or an object moved to another key all fail to open
// (ErrTampered). An object that does not start with the magic is a plain
// one, written before encryption was turned on: readers take both.
//
// Rotating the master key rewraps the data keys (Keys.Rotate); the objects
// are not touched, as they are sealed with the data keys.
package seal

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	magic   = "\x00ICS"
	version = 2
	// IDLen is the length of a data key id.
	IDLen = 16
	// HeaderLen is the length of the header of a sealed object of the
	// current version.
	HeaderLen = len(magic) + 1 + IDLen + saltLen + prefixLen
	// headerLenV1 is the length of the header of version 1, without salt.
	headerLenV1 = len(magic) + 1 + IDLen + prefixLen
	saltLen     = 32
	prefixLen   = 7
	// hkdfInfo is the context of the objects' keys.
	hkdfInfo = "invocheck seal v2 object key"
	// ChunkSize is the plaintext of a full chunk.
	ChunkSize = 64 << 10
	tagLen    = 16
	// KeyLen is the length of master and data keys (AES-256).
	KeyLen = 32
)

var (
	// ErrTampered: a sealed object or a wrapped key does not
	// authenticate: changed, cut off, extended or moved to another key,
	// or sealed with another key of the same id.
	ErrTampered = errors.New("seal: the object is damaged or was tampered with")
	// ErrFormat: a sealed object of an unknown version or with a broken
	// header.
	ErrFormat = errors.New("seal: not a sealed object of a known version")
)

// IsSealed reports whether b, the start of an object (at least
// len(magic) bytes, else false), is the start of a sealed object.
func IsSealed(b []byte) bool {
	return len(b) >= len(magic) && string(b[:len(magic)]) == magic
}

// MagicLen is how many bytes IsSealed needs.
const MagicLen = len(magic)

// headerLen is the length of the header of version v; false for a
// version not known.
func headerLen(v byte) (int, bool) {
	switch v {
	case 1:
		return headerLenV1, true
	case version:
		return HeaderLen, true
	}
	return 0, false
}

// SealedSize is the size of the sealed object of n bytes of plaintext
// (sealed now, in the current version).
func SealedSize(n int64) int64 { return sealedSize(n, HeaderLen) }

func sealedSize(n int64, header int) int64 {
	chunks := (n + ChunkSize - 1) / ChunkSize
	if chunks == 0 {
		chunks = 1
	}
	return int64(header) + n + chunks*tagLen
}

// PlainSize is the size of the plaintext of a sealed object of n bytes
// of the current version; an error if no plaintext seals to n bytes.
func PlainSize(n int64) (int64, error) { return plainSize(n, HeaderLen) }

func plainSize(n int64, header int) (int64, error) {
	c := n - int64(header)
	if c < tagLen {
		return 0, ErrTampered
	}
	chunks := (c + ChunkSize + tagLen - 1) / (ChunkSize + tagLen)
	p := c - chunks*tagLen
	if p < 0 || sealedSize(p, header) != n {
		return 0, ErrTampered
	}
	return p, nil
}

// objectKey is the key the object of header h (of a known version) is
// sealed with: the data key itself in version 1, else the key derived
// from it and the object's salt.
func objectKey(h, dataKey []byte) ([]byte, error) {
	if h[len(magic)] == 1 {
		return dataKey, nil
	}
	if len(dataKey) != KeyLen {
		return nil, fmt.Errorf("seal: a key of %d bytes, want %d", len(dataKey), KeyLen)
	}
	salt := h[len(magic)+1+IDLen : len(magic)+1+IDLen+saltLen]
	return hkdf.Key(sha256.New, dataKey, salt, hkdfInfo, KeyLen)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != KeyLen {
		return nil, fmt.Errorf("seal: a key of %d bytes, want %d", len(key), KeyLen)
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func nonce(prefix []byte, i uint32, last bool) []byte {
	n := make([]byte, 12)
	copy(n, prefix)
	binary.BigEndian.PutUint32(n[prefixLen:], i)
	if last {
		n[11] = 1
	}
	return n
}

type writer struct {
	w      io.Writer
	gcm    cipher.AEAD
	prefix []byte
	aad    []byte
	buf    []byte
	out    []byte
	i      uint32
	err    error
	closed bool
}

// NewWriter returns a writer that seals what is written to it into w with
// the data key id/key for the object at objKey; Close writes the last
// chunk (it does not close w).
func NewWriter(w io.Writer, id string, key []byte, objKey string) (io.WriteCloser, error) {
	if len(id) != IDLen {
		return nil, fmt.Errorf("seal: a key id of %d characters, want %d", len(id), IDLen)
	}
	h := make([]byte, HeaderLen)
	copy(h, magic)
	h[len(magic)] = version
	copy(h[len(magic)+1:], id)
	if _, err := rand.Read(h[len(magic)+1+IDLen:]); err != nil { // salt and nonce prefix
		return nil, err
	}
	ok, err := objectKey(h, key)
	if err != nil {
		return nil, err
	}
	gcm, err := newGCM(ok)
	if err != nil {
		return nil, err
	}
	p := h[HeaderLen-prefixLen:]
	if _, err := w.Write(h); err != nil {
		return nil, err
	}
	return &writer{w: w, gcm: gcm, prefix: p, aad: append(h, objKey...), buf: make([]byte, 0, ChunkSize), out: make([]byte, 0, ChunkSize+tagLen)}, nil
}

func (s *writer) Write(p []byte) (int, error) {
	if s.err != nil {
		return 0, s.err
	}
	if s.closed {
		return 0, errors.New("seal: write after close")
	}
	n := 0
	for len(p) > 0 {
		if len(s.buf) == ChunkSize {
			// More follows: the buffered chunk is not the last.
			if s.err = s.flush(false); s.err != nil {
				return n, s.err
			}
		}
		k := copy(s.buf[len(s.buf):ChunkSize], p)
		s.buf = s.buf[:len(s.buf)+k]
		p = p[k:]
		n += k
	}
	return n, nil
}

func (s *writer) flush(last bool) error {
	if s.i == ^uint32(0) {
		return errors.New("seal: object too large")
	}
	s.out = s.gcm.Seal(s.out[:0], nonce(s.prefix, s.i, last), s.buf, s.aad)
	s.i++
	s.buf = s.buf[:0]
	_, err := s.w.Write(s.out)
	return err
}

func (s *writer) Close() error {
	if s.err != nil || s.closed {
		return s.err
	}
	s.closed = true
	s.err = s.flush(true)
	return s.err
}

// KeyFunc returns the data key of an id.
type KeyFunc func(id string) ([]byte, error)

// Header returns the data key id of the header h of a sealed object (of
// any version read).
func Header(h []byte) (string, error) {
	if len(h) <= len(magic) || !IsSealed(h) {
		return "", ErrFormat
	}
	n, ok := headerLen(h[len(magic)])
	if !ok {
		return "", fmt.Errorf("%w (version %d)", ErrFormat, h[len(magic)])
	}
	if len(h) < n {
		return "", ErrFormat
	}
	return string(h[len(magic)+1 : len(magic)+1+IDLen]), nil
}

type reader struct {
	r      *bufio.Reader
	gcm    cipher.AEAD
	prefix []byte
	aad    []byte
	buf    []byte
	plain  []byte
	i      uint32
	done   bool
	err    error
}

// NewReader returns a reader of the plaintext of the sealed object in r
// at objKey; key returns the data key of the id in its header. A read
// fails with ErrTampered where the object does not authenticate: no
// plaintext of a chunk is returned before its tag is checked, but the
// chunks before a broken one have been returned, so a caller must not
// trust what it read before the reader's EOF.
func NewReader(r io.Reader, objKey string, key KeyFunc) (io.Reader, error) {
	h := make([]byte, len(magic)+1, HeaderLen)
	if _, err := io.ReadFull(r, h); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, ErrTampered
		}
		return nil, err
	}
	if !IsSealed(h) {
		return nil, ErrFormat
	}
	n, ok := headerLen(h[len(magic)])
	if !ok {
		return nil, fmt.Errorf("%w (version %d)", ErrFormat, h[len(magic)])
	}
	h = h[:n]
	if _, err := io.ReadFull(r, h[len(magic)+1:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, ErrTampered
		}
		return nil, err
	}
	id, err := Header(h)
	if err != nil {
		return nil, err
	}
	dk, err := key(id)
	if err != nil {
		return nil, err
	}
	k, err := objectKey(h, dk)
	if err != nil {
		return nil, err
	}
	gcm, err := newGCM(k)
	if err != nil {
		return nil, err
	}
	return &reader{r: bufio.NewReaderSize(r, ChunkSize+tagLen+1), gcm: gcm, prefix: h[len(h)-prefixLen:],
		aad: append(h, objKey...), buf: make([]byte, ChunkSize+tagLen)}, nil
}

func (s *reader) Read(p []byte) (int, error) {
	for len(s.plain) == 0 {
		if s.err != nil {
			return 0, s.err
		}
		if s.done {
			return 0, io.EOF
		}
		s.err = s.next()
	}
	n := copy(p, s.plain)
	s.plain = s.plain[n:]
	return n, nil
}

func (s *reader) next() error {
	n, err := io.ReadFull(s.r, s.buf)
	last := false
	switch {
	case errors.Is(err, io.EOF):
		return ErrTampered // cut off: a chunk was due
	case errors.Is(err, io.ErrUnexpectedEOF):
		last = true
	case err != nil:
		return err
	default:
		_, perr := s.r.Peek(1)
		if errors.Is(perr, io.EOF) {
			last = true
		} else if perr != nil {
			return perr
		}
	}
	if s.i == ^uint32(0) {
		return ErrTampered
	}
	pt, err := s.gcm.Open(s.buf[:0], nonce(s.prefix, s.i, last), s.buf[:n], s.aad)
	if err != nil {
		return ErrTampered
	}
	s.i++
	s.plain, s.done = pt, last
	return nil
}
