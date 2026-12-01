package seal

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tim-riep/invocheck/server/store"
)

// Master holds the master keys by id; Active wraps new and rotated data
// keys, the others only unwrap.
type Master struct {
	keys   map[string][]byte
	active string
}

var masterID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// NewMaster returns the master keys; active must be one of them.
func NewMaster(keys map[string][]byte, active string) (*Master, error) {
	if len(keys) == 0 {
		return nil, errors.New("seal: no master keys")
	}
	m := &Master{keys: map[string][]byte{}, active: active}
	for id, k := range keys {
		if !masterID.MatchString(id) {
			return nil, fmt.Errorf("seal: master key id %q: use 1 to 32 letters, digits, hyphens or underscores", id)
		}
		if len(k) != KeyLen {
			return nil, fmt.Errorf("seal: master key %s: %d bytes, want %d", id, len(k), KeyLen)
		}
		m.keys[id] = k
	}
	if _, ok := m.keys[active]; !ok {
		return nil, fmt.Errorf("seal: the active master key %q is not configured", active)
	}
	return m, nil
}

// Active is the id of the active master key.
func (m *Master) Active() string { return m.active }

// IDs are the ids of the master keys, sorted.
func (m *Master) IDs() []string {
	ids := make([]string, 0, len(m.keys))
	for id := range m.keys {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// ParseKey decodes a master key: 32 bytes in standard base64 (with or
// without padding) or 64 hex digits.
func ParseKey(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if len(s) == 2*KeyLen {
		if b, err := hex.DecodeString(s); err == nil {
			return b, nil
		}
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		b, err = base64.RawStdEncoding.DecodeString(s)
	}
	if err != nil {
		return nil, errors.New("seal: a master key is 32 bytes in base64 or 64 hex digits")
	}
	if len(b) != KeyLen {
		return nil, fmt.Errorf("seal: a master key of %d bytes, want %d", len(b), KeyLen)
	}
	return b, nil
}

// NewKey returns a new random key in base64 (keys generate).
func NewKey() string {
	b := make([]byte, KeyLen)
	rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

// wrapAAD binds a wrapped data key to its id and tenant: a wrapped key
// copied to another row does not unwrap.
func wrapAAD(id string, tenantID int64) []byte {
	return []byte("invocheck data key " + id + " tenant " + strconv.FormatInt(tenantID, 10))
}

func (m *Master) wrap(id string, tenantID int64, dek []byte) (string, []byte, error) {
	gcm, err := newGCM(m.keys[m.active])
	if err != nil {
		return "", nil, err
	}
	n := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(n); err != nil {
		return "", nil, err
	}
	return m.active, gcm.Seal(n, n, dek, wrapAAD(id, tenantID)), nil
}

func (m *Master) unwrap(k *store.DataKey) ([]byte, error) {
	mk, ok := m.keys[k.MasterID]
	if !ok {
		return nil, fmt.Errorf("seal: data key %s is wrapped by master key %q, which is not configured", k.ID, k.MasterID)
	}
	gcm, err := newGCM(mk)
	if err != nil {
		return nil, err
	}
	if len(k.Wrapped) < gcm.NonceSize() {
		return nil, fmt.Errorf("seal: data key %s: %w", k.ID, ErrTampered)
	}
	dek, err := gcm.Open(nil, k.Wrapped[:gcm.NonceSize()], k.Wrapped[gcm.NonceSize():], wrapAAD(k.ID, k.TenantID))
	if err != nil || len(dek) != KeyLen {
		return nil, fmt.Errorf("seal: data key %s does not unwrap with master key %s: %w", k.ID, k.MasterID, ErrTampered)
	}
	return dek, nil
}

// Keys are the tenants' data keys in the database under the master keys.
// It keeps unwrapped keys for a few minutes.
type Keys struct {
	db     *store.DB
	master *Master
	mu     sync.Mutex
	byID   map[string]cached
	cur    map[int64]cached
}

type cached struct {
	tenantID int64
	id       string
	key      []byte
	until    time.Time
}

// cacheFor is how long an unwrapped key, and a tenant's current key, is
// kept: a data key made by the CLI (keys rotate -data-keys) is used by a
// running server after that time.
const cacheFor = 5 * time.Minute

// NewKeys returns the data keys of db under the master keys.
func NewKeys(db *store.DB, m *Master) *Keys {
	return &Keys{db: db, master: m, byID: map[string]cached{}, cur: map[int64]cached{}}
}

// Master is the master keys.
func (k *Keys) Master() *Master { return k.master }

func newID() string {
	b := make([]byte, IDLen/2)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Current returns the tenant's current data key, made if it has none.
func (k *Keys) Current(ctx context.Context, tenantID int64) (string, []byte, error) {
	k.mu.Lock()
	c, ok := k.cur[tenantID]
	k.mu.Unlock()
	if ok && time.Now().Before(c.until) {
		return c.id, c.key, nil
	}
	dk, err := k.db.CurrentDataKey(ctx, tenantID)
	if errors.Is(err, store.ErrNotFound) {
		dk, err = k.create(ctx, tenantID)
	}
	if err != nil {
		return "", nil, err
	}
	key, err := k.master.unwrap(dk)
	if err != nil {
		return "", nil, err
	}
	k.mu.Lock()
	k.cur[tenantID] = cached{tenantID, dk.ID, key, time.Now().Add(cacheFor)}
	k.byID[dk.ID] = cached{tenantID, dk.ID, key, time.Now().Add(cacheFor)}
	k.mu.Unlock()
	return dk.ID, key, nil
}

func (k *Keys) create(ctx context.Context, tenantID int64) (*store.DataKey, error) {
	dek := make([]byte, KeyLen)
	if _, err := rand.Read(dek); err != nil {
		return nil, err
	}
	dk := &store.DataKey{ID: newID(), TenantID: tenantID}
	var err error
	if dk.MasterID, dk.Wrapped, err = k.master.wrap(dk.ID, tenantID, dek); err != nil {
		return nil, err
	}
	if err := k.db.CreateDataKey(ctx, dk); err != nil {
		return nil, err
	}
	return dk, nil
}

// ErrUnknownKey: the tenant has no data key of the id (an object of
// another tenant, or the key was lost with a database restored from a
// backup older than the key).
var ErrUnknownKey = errors.New("seal: the tenant has no data key of that id")

// Key returns the tenant's data key of the id.
func (k *Keys) Key(ctx context.Context, tenantID int64, id string) ([]byte, error) {
	k.mu.Lock()
	c, ok := k.byID[id]
	k.mu.Unlock()
	if ok && c.tenantID == tenantID && time.Now().Before(c.until) {
		return c.key, nil
	}
	dk, err := k.db.DataKey(ctx, tenantID, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("%w: %s", ErrUnknownKey, id)
	}
	if err != nil {
		return nil, err
	}
	key, err := k.master.unwrap(dk)
	if err != nil {
		return nil, err
	}
	k.mu.Lock()
	k.byID[id] = cached{tenantID, id, key, time.Now().Add(cacheFor)}
	k.mu.Unlock()
	return key, nil
}

// Rotate rewraps every data key that is not wrapped by the active master
// key with it, and returns how many it rewrapped. The objects stay as
// they are; once it is done, the old master key can go from the
// configuration.
func (k *Keys) Rotate(ctx context.Context) (int, error) {
	ks, err := k.db.DataKeys(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, dk := range ks {
		if dk.MasterID == k.master.active {
			continue
		}
		dek, err := k.master.unwrap(dk)
		if err != nil {
			return n, err
		}
		mid, w, err := k.master.wrap(dk.ID, dk.TenantID, dek)
		if err != nil {
			return n, err
		}
		if err := k.db.RewrapDataKey(ctx, dk.ID, mid, w); err != nil && !errors.Is(err, store.ErrNotFound) {
			return n, err
		}
		n++
	}
	return n, nil
}

// NewDataKeys gives each of the tenants a new current data key: new
// objects are sealed with it, the existing ones keep theirs.
func (k *Keys) NewDataKeys(ctx context.Context, tenantIDs []int64) error {
	for _, id := range tenantIDs {
		if _, err := k.create(ctx, id); err != nil {
			return err
		}
		k.mu.Lock()
		delete(k.cur, id)
		k.mu.Unlock()
	}
	return nil
}

// Status counts the data keys by the master key that wraps them.
func (k *Keys) Status(ctx context.Context) (map[string]int, error) {
	ks, err := k.db.DataKeys(ctx)
	if err != nil {
		return nil, err
	}
	m := map[string]int{}
	for _, dk := range ks {
		m[dk.MasterID]++
	}
	return m, nil
}
