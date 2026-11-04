// Package auth holds the credentials of the server: argon2id password
// hashes, API keys and the API key middleware.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/crypto/argon2"
)

// Params are the argon2id parameters of new hashes.
type Params struct {
	Memory  uint32 // KiB
	Time    uint32 // passes
	Threads uint8
	SaltLen int
	KeyLen  uint32
}

// DefaultParams: 64 MiB, 3 passes, parallelism 2, 16-byte salt, 32-byte key.
var DefaultParams = Params{Memory: 64 * 1024, Time: 3, Threads: 2, SaltLen: 16, KeyLen: 32}

// HashSlots is the most argon2id computations at once. Each takes the
// memory of its parameters (64 MiB by default), and logins come from the
// network: without a bound, a burst of attempts from many addresses
// (each within its rate limit) could take any amount of memory. Beyond
// it, a computation waits for a slot.
const HashSlots = 4

var (
	hashSlots = make(chan struct{}, HashSlots)
	hashes    atomic.Int64 // computations done, for the tests
)

// idKey is argon2.IDKey within a slot.
func idKey(password, salt []byte, time, memory uint32, threads uint8, keyLen uint32) []byte {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	hashes.Add(1)
	return argon2.IDKey(password, salt, time, memory, threads, keyLen)
}

// ErrBadHash is a stored hash that cannot be read.
var ErrBadHash = errors.New("auth: malformed password hash")

// HashPassword returns the PHC string of password with p:
// $argon2id$v=19$m=65536,t=3,p=2$<salt>$<key> (base64 without padding).
func HashPassword(password string, p Params) string {
	salt := make([]byte, p.SaltLen)
	rand.Read(salt)
	key := idKey([]byte(password), salt, p.Time, p.Memory, p.Threads, p.KeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.Memory, p.Time, p.Threads, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// VerifyPassword reports whether password matches the PHC string hash, and
// whether the hash should be replaced by one with want (because it was
// made with other parameters). It compares in constant time.
func VerifyPassword(password, hash string, want Params) (ok, rehash bool, err error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, false, ErrBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, false, ErrBadHash
	}
	var p Params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Threads); err != nil || p.Time == 0 || p.Threads == 0 {
		return false, false, ErrBadHash
	}
	b64 := base64.RawStdEncoding
	salt, err1 := b64.DecodeString(parts[4])
	key, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(key) == 0 {
		return false, false, ErrBadHash
	}
	// Bound the work a corrupt or hostile row can ask for.
	if p.Memory > 4<<20 || p.Time > 64 || len(key) > 1024 {
		return false, false, ErrBadHash
	}
	p.SaltLen, p.KeyLen = len(salt), uint32(len(key))
	got := idKey([]byte(password), salt, p.Time, p.Memory, p.Threads, p.KeyLen)
	if subtle.ConstantTimeCompare(got, key) != 1 {
		return false, false, nil
	}
	return true, p != want, nil
}

// dummyHash is verified when a user does not exist, so that a login for an
// unknown address takes as long as one with a wrong password.
var dummyHash = sync.OnceValue(func() string { return HashPassword("invocheck dummy password", DefaultParams) })

// VerifyNothing spends the time of one verification.
func VerifyNothing(password string) { VerifyPassword(password, dummyHash(), DefaultParams) }
