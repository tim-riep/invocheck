package seal

import (
	"bytes"
	"context"
	"encoding/base64"

	"io"
	"strings"
)

// A secret of a tenant kept in the database (a mailbox password) is
// stored as "s:" and the base64 of the sealed secret under the tenant's
// current data key, with name as the object key, or, with no master keys,
// as "p:" and the secret in the clear. "" is no secret.

// SealSecret returns the stored form of the tenant's secret named name.
// k may be nil (no master keys): the secret is then kept in the clear.
func SealSecret(ctx context.Context, k *Keys, tenantID int64, name, secret string) (string, error) {
	if secret == "" {
		return "", nil
	}
	if k == nil {
		return "p:" + secret, nil
	}
	id, dek, err := k.Current(ctx, tenantID)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	w, err := NewWriter(&b, id, dek, name)
	if err != nil {
		return "", err
	}
	if _, err := io.WriteString(w, secret); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return "s:" + base64.StdEncoding.EncodeToString(b.Bytes()), nil
}

// OpenSecret returns the secret of a stored form SealSecret made.
// ErrNoKeys for a sealed secret without master keys.
func OpenSecret(ctx context.Context, k *Keys, tenantID int64, name, stored string) (string, error) {
	switch {
	case stored == "":
		return "", nil
	case strings.HasPrefix(stored, "p:"):
		return stored[2:], nil
	case !strings.HasPrefix(stored, "s:"):
		return "", ErrFormat
	case k == nil:
		return "", ErrNoKeys
	}
	b, err := base64.StdEncoding.DecodeString(stored[2:])
	if err != nil {
		return "", ErrFormat
	}
	r, err := NewReader(bytes.NewReader(b), name, func(id string) ([]byte, error) { return k.Key(ctx, tenantID, id) })
	if err != nil {
		return "", err
	}
	p, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return string(p), nil
}

// IsSealedSecret reports whether a stored secret is sealed.
func IsSealedSecret(stored string) bool { return strings.HasPrefix(stored, "s:") }
