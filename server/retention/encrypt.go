package retention

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/tim-riep/invocheck/server/blob"
	"github.com/tim-riep/invocheck/server/seal"
	"github.com/tim-riep/invocheck/server/store"
)

// EncryptTempPattern is the pattern of the temporary files of Encrypt in
// TempDir, removed at the start like those of exports.
const EncryptTempPattern = "encrypt-*.tmp"

// EncryptResult is what Encrypt did.
type EncryptResult struct {
	// Archives are the archives now encrypted; Objects the objects
	// sealed in them (objects sealed already are left as they are).
	Archives, Objects int
	// Missing are the archives with an object not found, left plain
	// (reconcile or the expiry deals with them).
	Missing int
}

// ErrEncryptionOff: Encrypt without master keys.
var ErrEncryptionOff = errors.New("retention: encryption is off (no blob.encryption.master_keys)")

// Encrypt seals the objects of the archives written before encryption was
// turned on and marks the archives encrypted, so that from then on a
// plain object in their place is refused. Each object is copied to a
// temporary file and put again sealed under its key (a provider replaces
// an object as a whole); the usage changes by the added bytes. It can run
// while the server runs (the CLI): an archive deleted meanwhile has the
// objects put again removed. An interrupted run is continued by the next.
func (m *Manager) Encrypt(ctx context.Context) (EncryptResult, error) {
	var res EncryptResult
	if m.o.Keys == nil {
		return res, ErrEncryptionOff
	}
	m.sweepMu.Lock()
	defer m.sweepMu.Unlock()
	var after int64
	for {
		as, err := m.o.DB.PlainArchives(ctx, after, 100)
		if err != nil {
			return res, err
		}
		for _, a := range as {
			if err := m.encrypt(ctx, a, &res); err != nil {
				return res, err
			}
		}
		if len(as) < 100 {
			break
		}
		after = as[len(as)-1].ID
	}
	if res != (EncryptResult{}) {
		m.o.Log.Info("retention: archives encrypted", "archives", res.Archives, "objects", res.Objects, "missing", res.Missing)
	}
	return res, nil
}

func (m *Manager) encrypt(ctx context.Context, a *store.Archive, res *EncryptResult) error {
	bs, _, err := m.o.Blobs.Get(a.Provider)
	if err != nil {
		return fmt.Errorf("retention: archive %d: %w", a.ID, err)
	}
	perr := func(err error) error {
		return fmt.Errorf("retention: encrypt archive %d: %w", a.ID, &ProviderError{Provider: a.Provider, Err: err})
	}
	m.countMu.RLock()
	defer m.countMu.RUnlock()
	var size int64
	var put []string
	for _, f := range a.Files {
		key := a.KeyPrefix + f
		n, sealed, err := m.sealObject(ctx, bs, a.TenantID, key)
		if errors.Is(err, blob.ErrNotFound) {
			m.o.Log.Warn("retention: an archive left unencrypted, an object is missing", "tenant", a.TenantSlug, "archive", a.ID, "key", key)
			res.Missing++
			return nil
		}
		if err != nil {
			return perr(err)
		}
		if sealed {
			put = append(put, key)
		}
		size += n
	}
	err = m.o.DB.SetArchiveEncrypted(context.WithoutCancel(ctx), a, size)
	if errors.Is(err, store.ErrNotFound) {
		// Deleted meanwhile, after its objects: remove those put again.
		for _, k := range put {
			bs.Delete(context.WithoutCancel(ctx), k)
		}
		return nil
	}
	if err != nil {
		return err
	}
	res.Archives++
	res.Objects += len(put)
	return nil
}

// sealObject puts the object at key again sealed unless it is sealed
// already, and returns its stored size and whether it sealed it.
func (m *Manager) sealObject(ctx context.Context, bs blob.Store, tenantID int64, key string) (int64, bool, error) {
	rc, n, sealed, err := seal.Open(ctx, m.o.Keys, bs, tenantID, key)
	if err != nil {
		return 0, false, err
	}
	if sealed {
		// Its stored size: an object of an older version has another
		// header than SealedSize's.
		stored := seal.StoredSize(rc)
		rc.Close()
		if stored < 0 {
			stored = seal.SealedSize(n)
		}
		return stored, false, nil
	}
	tmp, err := os.CreateTemp(m.TempDir(), EncryptTempPattern)
	if err != nil {
		rc.Close()
		return 0, false, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	w, err := io.Copy(tmp, rc)
	rc.Close()
	if err != nil {
		return 0, false, err
	}
	if n >= 0 && w != n {
		return 0, false, fmt.Errorf("%s: read %d bytes of %d", key, w, n)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return 0, false, err
	}
	stored, err := m.o.Keys.Put(ctx, bs, tenantID, key, tmp, w)
	return stored, err == nil, err
}
