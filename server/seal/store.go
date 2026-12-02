package seal

import (
	"bufio"
	"context"
	"errors"
	"io"

	"github.com/tim-riep/invocheck/server/blob"
)

// ErrNoKeys: a sealed object, but no master keys are configured.
var ErrNoKeys = errors.New("seal: the object is encrypted, but no master keys are configured (blob.encryption)")

// Put seals r (size bytes, or -1) with the tenant's current data key
// into bs at key and returns the size of the stored object (-1 if size
// is).
func (k *Keys) Put(ctx context.Context, bs blob.Store, tenantID int64, key string, r io.Reader, size int64) (int64, error) {
	id, dek, err := k.Current(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	stored := int64(-1)
	if size >= 0 {
		stored = SealedSize(size)
	}
	pr, pw := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		w, err := NewWriter(pw, id, dek, key)
		if err == nil {
			if _, err = io.Copy(w, r); err == nil {
				err = w.Close()
			}
		}
		pw.CloseWithError(err)
	}()
	err = bs.Put(ctx, key, pr, stored)
	pr.CloseWithError(errors.New("seal: put ended"))
	<-done
	return stored, err
}

type readCloser struct {
	io.Reader
	io.Closer
}

// sealedReader is Open's reader of a sealed object.
type sealedReader struct {
	readCloser
	stored int64
}

// StoredSize is the size of the stored object of a reader Open returned
// for a sealed object (-1 if not known), which depends on the version it
// was sealed in; for a plain object, -1.
func StoredSize(rc io.ReadCloser) int64 {
	if s, ok := rc.(sealedReader); ok {
		return s.stored
	}
	return -1
}

// Open opens the object at key in bs, sealed or plain, and returns a
// reader of its plaintext, the size of the plaintext and whether it was
// sealed. k may be nil (no master keys): a sealed object then fails with
// ErrNoKeys. A read of a sealed object that does not authenticate fails
// with ErrTampered.
func Open(ctx context.Context, k *Keys, bs blob.Store, tenantID int64, key string) (io.ReadCloser, int64, bool, error) {
	rc, n, err := bs.Get(ctx, key)
	if err != nil {
		return nil, 0, false, err
	}
	br := bufio.NewReader(rc)
	head, err := br.Peek(MagicLen + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		rc.Close()
		return nil, 0, false, err
	}
	if !IsSealed(head) {
		return readCloser{br, rc}, n, false, nil
	}
	if k == nil {
		rc.Close()
		return nil, 0, true, ErrNoKeys
	}
	if len(head) <= MagicLen {
		rc.Close()
		return nil, 0, true, ErrTampered // cut off in the header
	}
	header, ok := headerLen(head[MagicLen])
	if !ok {
		rc.Close()
		return nil, 0, true, ErrFormat
	}
	plain := int64(-1)
	if n >= 0 {
		if plain, err = plainSize(n, header); err != nil {
			rc.Close()
			return nil, 0, true, err
		}
	}
	r, err := NewReader(br, key, func(id string) ([]byte, error) { return k.Key(ctx, tenantID, id) })
	if err != nil {
		rc.Close()
		return nil, 0, true, err
	}
	return sealedReader{readCloser{r, rc}, n}, plain, true, nil
}
