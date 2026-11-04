package auth

import (
	"strings"
	"testing"
	"time"
)

// cheap keeps the tests fast; the default parameters are tested once.
var cheap = Params{Memory: 1024, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}

func TestPasswordHash(t *testing.T) {
	h := HashPassword("correct horse", DefaultParams)
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Errorf("hash %s", h)
	}
	if h == HashPassword("correct horse", DefaultParams) {
		t.Error("no salt")
	}
	ok, rehash, err := VerifyPassword("correct horse", h, DefaultParams)
	if !ok || rehash || err != nil {
		t.Errorf("ok %v rehash %v err %v", ok, rehash, err)
	}
	ok, _, err = VerifyPassword("correct horse!", h, DefaultParams)
	if ok || err != nil {
		t.Errorf("wrong password: ok %v err %v", ok, err)
	}
}

// A hash made with older (weaker) parameters verifies and asks for a
// rehash; the new hash has the current parameters.
func TestPasswordParameterUpgrade(t *testing.T) {
	old := HashPassword("pw", cheap)
	stronger := cheap
	stronger.Time = 2
	ok, rehash, err := VerifyPassword("pw", old, stronger)
	if !ok || !rehash || err != nil {
		t.Fatalf("ok %v rehash %v err %v", ok, rehash, err)
	}
	h := HashPassword("pw", stronger)
	if ok, rehash, _ := VerifyPassword("pw", h, stronger); !ok || rehash {
		t.Errorf("upgraded hash: ok %v rehash %v", ok, rehash)
	}
	// A wrong password never asks for a rehash.
	if ok, rehash, _ := VerifyPassword("other", old, stronger); ok || rehash {
		t.Errorf("wrong password: ok %v rehash %v", ok, rehash)
	}
}

func TestPasswordBadHash(t *testing.T) {
	for _, h := range []string{"", "plain", "$argon2i$v=19$m=1024,t=1,p=1$c2FsdA$a2V5",
		"$argon2id$v=18$m=1024,t=1,p=1$c2FsdA$a2V5", "$argon2id$v=19$m=1024,t=0,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=99999999,t=1,p=1$c2FsdA$a2V5", "$argon2id$v=19$m=1024,t=1,p=1$!!$a2V5",
		"$argon2id$v=19$m=1024,t=1,p=1$c2FsdA$"} {
		if ok, _, err := VerifyPassword("pw", h, cheap); ok || err != ErrBadHash {
			t.Errorf("%q: ok %v err %v", h, ok, err)
		}
	}
}

func TestAPIKeyFormat(t *testing.T) {
	key, hash, hint := NewAPIKey("ab12cd34")
	if len(key) != 45 || !strings.HasPrefix(key, "ick_ab12cd34_") || hint != key[41:] {
		t.Errorf("key %q hint %q", key, hint)
	}
	if hash != HashAPIKey(key) || len(hash) != 64 || strings.Contains(hash, key[13:]) {
		t.Errorf("hash %q", hash)
	}
	if p, ok := ParseAPIKey(key); !ok || p != "ab12cd34" {
		t.Errorf("parse: %q %v", p, ok)
	}
	k2, _, _ := NewAPIKey("ab12cd34")
	if k2 == key {
		t.Error("two equal keys")
	}
	for _, bad := range []string{"", "ick_ab12cd34_", key[:44], key + "x", "ick_AB12cd34" + key[12:], "ick_ab12cd34-" + key[13:], "xck" + key[3:], key[:44] + "-"} {
		if _, ok := ParseAPIKey(bad); ok {
			t.Errorf("%q parses", bad)
		}
	}
}

// At most HashSlots argon2id computations run at once; another waits.
func TestHashSlots(t *testing.T) {
	for range HashSlots {
		hashSlots <- struct{}{}
	}
	done := make(chan string)
	go func() { done <- HashPassword("waits", cheap) }()
	select {
	case <-done:
		t.Fatal("a hash was computed with every slot taken")
	case <-time.After(50 * time.Millisecond):
	}
	<-hashSlots
	select {
	case h := <-done:
		if ok, _, err := VerifyPassword("waits", h, cheap); !ok || err != nil {
			t.Errorf("verify: %t %v", ok, err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the hash did not get the freed slot")
	}
	for range HashSlots - 1 {
		<-hashSlots
	}
}
