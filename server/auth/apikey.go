package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/tim-riep/invocheck/server/httpx"
	"github.com/tim-riep/invocheck/server/metrics"
	"github.com/tim-riep/invocheck/server/store"
	"github.com/tim-riep/invocheck/server/tenancy"
)

// API keys are ick_<tenant key prefix, 8 [a-z0-9]>_<32 base62>.
const (
	keyScheme    = "ick_"
	prefixLen    = 8
	secretLen    = 32
	keyLen       = len(keyScheme) + prefixLen + 1 + secretLen
	touchEvery   = time.Minute
	bearerPrefix = "bearer "
)

// NewAPIKey returns a new key of the tenant with the key prefix: the key
// to show once, its hash to store and its hint (last four characters).
func NewAPIKey(tenantPrefix string) (key, hash, hint string) {
	key = keyScheme + tenantPrefix + "_" + store.RandomString(secretLen, store.Base62)
	return key, HashAPIKey(key), key[len(key)-4:]
}

// HashAPIKey is the stored form of a key: hex SHA-256. A key has 190 bits
// of randomness, so a fast hash is enough; there is nothing to stretch.
func HashAPIKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// ParseAPIKey returns the tenant key prefix of a well-formed key.
func ParseAPIKey(key string) (prefix string, ok bool) {
	if len(key) != keyLen || !strings.HasPrefix(key, keyScheme) || key[len(keyScheme)+prefixLen] != '_' {
		return "", false
	}
	prefix = key[len(keyScheme) : len(keyScheme)+prefixLen]
	for _, c := range prefix {
		if !('a' <= c && c <= 'z' || '0' <= c && c <= '9') {
			return "", false
		}
	}
	for _, c := range key[len(keyScheme)+prefixLen+1:] {
		if !strings.ContainsRune(store.Base62, c) {
			return "", false
		}
	}
	return prefix, true
}

// KeyStore is the part of the store the middleware uses.
type KeyStore interface {
	APIKeyByHash(ctx context.Context, tenantID int64, keyHash string) (*store.APIKey, error)
	TouchAPIKey(ctx context.Context, tenantID, keyID int64) error
}

// keyFromRequest returns the key of Authorization: Bearer or X-API-Key.
func keyFromRequest(r *http.Request) string {
	if h := r.Header.Get("Authorization"); len(h) > len(bearerPrefix) && strings.EqualFold(h[:len(bearerPrefix)], bearerPrefix) {
		return strings.TrimSpace(h[len(bearerPrefix):])
	}
	return strings.TrimSpace(r.Header.Get("X-API-Key"))
}

type keyCtx struct{}

// KeyFromContext returns the API key that authenticated the request.
func KeyFromContext(ctx context.Context) *store.APIKey {
	k, _ := ctx.Value(keyCtx{}).(*store.APIKey)
	return k
}

// RequireAPIKey authenticates the requests of the tenant in the request
// context by API key: 401 without a key or with an unknown one, 403 with a
// revoked or expired key, 404 with a key of another tenant (the key's
// prefix names it; existence of tenants and keys is not leaked). Cookies
// are ignored. last_used_at is written at most once a minute per key.
func RequireAPIKey(ks KeyStore, now func() time.Time) func(http.Handler) http.Handler {
	if now == nil {
		now = time.Now
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t := tenancy.FromContext(r.Context())
			if t == nil {
				httpx.Error(w, http.StatusNotFound, "not_found", "not found")
				return
			}
			key := keyFromRequest(r)
			if key == "" {
				unauthorized(w, "an API key is required: Authorization: Bearer ick_...")
				return
			}
			prefix, ok := ParseAPIKey(key)
			if !ok {
				unauthorized(w, "the API key is not valid")
				return
			}
			if prefix != t.KeyPrefix {
				httpx.Error(w, http.StatusNotFound, "not_found", "not found")
				return
			}
			k, err := ks.APIKeyByHash(r.Context(), t.ID, HashAPIKey(key))
			if errors.Is(err, store.ErrNotFound) {
				unauthorized(w, "the API key is not valid")
				return
			}
			if err != nil {
				// The database out of reach (a fail-over): a client is to
				// try again, as when the tenant cannot be looked up (AZ1),
				// and the error was not even logged (BA3). A lookup that
				// ended with a client that left is no outage (BO1).
				if httpx.ClientLeft(w, r) {
					return
				}
				slog.Default().Error("api key lookup", "tenant", t.Slug, "error", err.Error())
				w.Header().Set("Retry-After", "5")
				httpx.Error(w, http.StatusServiceUnavailable, "unavailable", "the API key cannot be checked now; try again in a few seconds")
				return
			}
			n := now()
			if !k.Usable(n) {
				httpx.AddLogAttrs(r.Context(), slog.Int64("api_key", k.ID))
				httpx.Error(w, http.StatusForbidden, "key_unusable", "the API key is revoked or expired")
				return
			}
			if k.LastUsedAt == nil || n.Sub(*k.LastUsedAt) >= touchEvery {
				if err := ks.TouchAPIKey(r.Context(), t.ID, k.ID); err != nil {
					slog.Default().Warn("api key last use not recorded", "api_key", k.ID, "error", err.Error())
				}
			}
			httpx.AddLogAttrs(r.Context(), slog.Int64("api_key", k.ID))
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), keyCtx{}, k)))
		})
	}
}

func unauthorized(w http.ResponseWriter, msg string) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="invocheck"`)
	httpx.Error(w, http.StatusUnauthorized, "unauthorized", msg)
}

// TenantHeader names the tenant a shared API request is meant for
// (optional; the query parameter tenant does the same).
const TenantHeader = "X-Invocheck-Tenant"

// SharedAPIKey finds the tenant of a request to the shared API
// (/shared/api/v1/...) from its API key and puts it into the request
// context for next (RequireAPIKey, which then checks the key as usual).
// No key or a malformed one is 401; a key whose prefix names no enabled
// tenant is 401 like an unknown key. A slug named explicitly (header
// X-Invocheck-Tenant or query tenant) that is not the key's tenant is
// 404, as with a key of another tenant below that tenant's address.
func SharedAPIKey(dir tenancy.KeyDirectory) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFromRequest(r)
			if key == "" {
				unauthorized(w, "an API key is required: Authorization: Bearer ick_...")
				return
			}
			prefix, ok := ParseAPIKey(key)
			if !ok {
				unauthorized(w, "the API key is not valid")
				return
			}
			t, err := dir.LookupKeyPrefix(r.Context(), prefix)
			if errors.Is(err, tenancy.ErrNotFound) {
				unauthorized(w, "the API key is not valid")
				return
			}
			if err != nil {
				if httpx.ClientLeft(w, r) {
					return
				}
				// Not a 401, which a client may take as a revoked key.
				w.Header().Set("Retry-After", "5")
				httpx.Error(w, http.StatusServiceUnavailable, "unavailable", "the API key cannot be checked now; try again in a few seconds")
				return
			}
			slug := r.Header.Get(TenantHeader)
			if q := r.URL.Query().Get("tenant"); q != "" {
				if slug != "" && slug != q {
					httpx.Error(w, http.StatusNotFound, "not_found", "not found")
					return
				}
				slug = q
			}
			if slug != "" && slug != t.Slug {
				httpx.Error(w, http.StatusNotFound, "not_found", "not found")
				return
			}
			// The tenant is known only now: the label of the request
			// metrics.
			metrics.SetTenant(r.Context(), t.Slug)
			next.ServeHTTP(w, r.WithContext(tenancy.WithTenant(r.Context(), t)))
		})
	}
}
