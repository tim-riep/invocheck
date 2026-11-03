package app

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tim-riep/invocheck/server/auth"
)

// The API key middleware in front of the tenant API, and the isolation of
// tenants by key and by enabled state.
func TestAPIKeys(t *testing.T) {
	ctx := context.Background()
	s := newServer(t, testConfig(nil), nil)
	acme, _ := s.db.TenantBySlug(ctx, "acme")

	revoked, hash, hint := auth.NewAPIKey(acme.KeyPrefix)
	k, _ := s.db.CreateAPIKey(ctx, acme.ID, "old", hash, hint, nil)
	s.db.RevokeAPIKey(ctx, acme.ID, k.ID)
	expired, hash, hint := auth.NewAPIKey(acme.KeyPrefix)
	past := time.Now().Add(-time.Minute)
	s.db.CreateAPIKey(ctx, acme.ID, "expired", hash, hint, &past)
	unknown, _, _ := auth.NewAPIKey(acme.KeyPrefix)

	for _, tc := range []struct {
		name, path, header, value string
		status                    int
		code                      string
	}{
		{"no key", "/acme", "", "", 401, "unauthorized"},
		{"malformed", "/acme", "Authorization", "Bearer secret", 401, "unauthorized"},
		{"basic auth", "/acme", "Authorization", "Basic " + s.keys["acme"], 401, "unauthorized"},
		{"unknown key", "/acme", "Authorization", "Bearer " + unknown, 401, "unauthorized"},
		{"revoked", "/acme", "Authorization", "Bearer " + revoked, 403, "key_unusable"},
		{"expired", "/acme", "X-API-Key", expired, 403, "key_unusable"},
		{"key of acme at beta", "/beta", "Authorization", s.bearer("acme"), 404, "not_found"},
		{"key of beta at acme", "/acme", "X-API-Key", s.keys["beta"], 404, "not_found"},
		{"lower case bearer", "/acme", "Authorization", "bearer " + s.keys["acme"], 200, ""},
		{"X-API-Key", "/beta", "X-API-Key", s.keys["beta"], 200, ""},
	} {
		req, _ := http.NewRequest("POST", s.URL+tc.path+"/api/v1/check", bytes.NewReader(read(t, validCase)))
		req.Header.Set("Content-Type", "application/xml")
		if tc.header != "" {
			req.Header.Set(tc.header, tc.value)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		b.ReadFrom(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != tc.status || (tc.code != "" && errorCode(t, b.Bytes()) != tc.code) {
			t.Errorf("%s: %s %s", tc.name, resp.Status, b.Bytes())
		}
		if tc.status == 401 && resp.Header.Get("WWW-Authenticate") == "" {
			t.Errorf("%s: no WWW-Authenticate", tc.name)
		}
	}

	// The key's last use is recorded.
	ks, _ := s.db.APIKeys(ctx, acme.ID)
	var used bool
	for _, k := range ks {
		if k.Name == "test" && k.LastUsedAt != nil {
			used = true
		}
	}
	if !used {
		t.Error("last_used_at not set")
	}

	// A disabled tenant is 404 with a good key, and back after enabling.
	call := func() int {
		resp, _ := post(t, s.URL+"/acme/api/v1/check", "application/xml", read(t, validCase), "Authorization", s.bearer("acme"))
		return resp.StatusCode
	}
	s.db.SetTenantEnabled(ctx, acme.ID, false)
	if got := call(); got != 404 {
		t.Errorf("disabled tenant: %d", got)
	}
	s.db.SetTenantEnabled(ctx, acme.ID, true)
	if got := call(); got != 200 {
		t.Errorf("enabled again: %d", got)
	}
}

// Keys are stored as hashes: the secret part of a key is nowhere in the
// database files.
func TestKeyNotStoredInClear(t *testing.T) {
	s := newServer(t, testConfig(nil), nil)
	s.db.Close() // checkpoint the WAL into the file
	dir := filepath.Dir(s.db.Path())
	entries, _ := os.ReadDir(dir)
	if len(entries) == 0 {
		t.Fatal("no database files")
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for slug, key := range s.keys {
			secret := key[strings.LastIndex(key, "_")+1:]
			if bytes.Contains(b, []byte(secret)) {
				t.Errorf("the key of %s is in %s in clear", slug, e.Name())
			}
		}
	}
}
