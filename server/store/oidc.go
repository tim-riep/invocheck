package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// OIDCConfig is a row of oidc_configs: the OIDC login of a tenant's panel.
// Scopes and AllowedGroups are stored space separated.
type OIDCConfig struct {
	TenantID      int64
	Enabled       bool
	Issuer        string
	ClientID      string
	ClientSecret  string
	Scopes        []string
	EmailClaim    string
	NameClaim     string
	GroupsClaim   string
	AllowedGroups []string
	AutoProvision bool
	UpdatedAt     time.Time
}

// OIDCConfig returns the tenant's OIDC configuration; ErrNotFound if the
// tenant has none.
func (d *DB) OIDCConfig(ctx context.Context, tenantID int64) (*OIDCConfig, error) {
	var c OIDCConfig
	var scopes, groups string
	var updated int64
	err := d.sql.QueryRowContext(ctx, `SELECT tenant_id, enabled, issuer, client_id, client_secret, scopes, email_claim,
		name_claim, groups_claim, allowed_groups, auto_provision, updated_at FROM oidc_configs WHERE tenant_id = ?`, tenantID).
		Scan(&c.TenantID, &c.Enabled, &c.Issuer, &c.ClientID, &c.ClientSecret, &scopes, &c.EmailClaim,
			&c.NameClaim, &c.GroupsClaim, &groups, &c.AutoProvision, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.Scopes, c.AllowedGroups = strings.Fields(scopes), strings.Fields(groups)
	c.UpdatedAt = time.Unix(updated, 0).UTC()
	return &c, nil
}

// SetOIDCConfig creates or replaces the tenant's OIDC configuration. If
// the issuer or the client id changes, the users' links to OIDC subjects
// are removed in the same transaction: a subject is only unique at its
// issuer, so the new provider's subject "42" may be another person than
// the old one's, and a provider with pairwise subjects gives a new client
// other subjects for the same people. Each user links again on the next
// login with a verified address.
func (d *DB) SetOIDCConfig(ctx context.Context, c *OIDCConfig) error {
	return d.tx(ctx, func(tx *sql.Tx) error {
		var old, oldClient string
		err := tx.QueryRowContext(ctx, `SELECT issuer, client_id FROM oidc_configs WHERE tenant_id = ?`, c.TenantID).Scan(&old, &oldClient)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO oidc_configs (tenant_id, enabled, issuer, client_id, client_secret, scopes,
		email_claim, name_claim, groups_claim, allowed_groups, auto_provision, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (tenant_id) DO UPDATE SET enabled = excluded.enabled, issuer = excluded.issuer, client_id = excluded.client_id,
		client_secret = excluded.client_secret, scopes = excluded.scopes, email_claim = excluded.email_claim,
		name_claim = excluded.name_claim, groups_claim = excluded.groups_claim, allowed_groups = excluded.allowed_groups,
		auto_provision = excluded.auto_provision, updated_at = excluded.updated_at`,
			c.TenantID, c.Enabled, c.Issuer, c.ClientID, c.ClientSecret, strings.Join(c.Scopes, " "), c.EmailClaim,
			c.NameClaim, c.GroupsClaim, strings.Join(c.AllowedGroups, " "), c.AutoProvision, d.now()); err != nil {
			return err
		}
		if old == c.Issuer && oldClient == c.ClientID {
			return nil
		}
		_, err = tx.ExecContext(ctx, `UPDATE users SET oidc_subject = NULL WHERE tenant_id = ? AND oidc_subject IS NOT NULL`, c.TenantID)
		return err
	})
}

// UserByOIDCSubject returns the tenant's user with the OIDC subject.
func (d *DB) UserByOIDCSubject(ctx context.Context, tenantID int64, subject string) (*User, error) {
	if tenantID == Platform || subject == "" {
		return nil, ErrNotFound
	}
	return scanUser(d.sql.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE tenant_id = ? AND oidc_subject = ?`, tenantID, subject))
}

// ClearOIDCSubject unlinks the tenant's user from its OIDC subject; the
// next OIDC login with the user's address links the new subject. The
// user's sessions end in the same write, but the one with the id keep
// (an owner unlinking their own account): a session that the unlinked
// subject opened must not outlive the link, when the provider gave the
// address to someone else, the very case an unlink is for.
func (d *DB) ClearOIDCSubject(ctx context.Context, tenantID, userID int64, keep string) error {
	return d.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE users SET oidc_subject = NULL WHERE id = ? AND tenant_id = ?`, userID, tenantID)
		if err := affected(res, err); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND id <> ?`, userID, keep)
		return err
	})
}

// SetOIDCSubject links the tenant's user to an OIDC subject. A subject
// linked to another user of the tenant is ErrConflict.
func (d *DB) SetOIDCSubject(ctx context.Context, tenantID, userID int64, subject string) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE users SET oidc_subject = ? WHERE id = ? AND tenant_id = ?`, subject, userID, tenantID)
	if isUnique(err) {
		return fmt.Errorf("oidc subject: %w", ErrConflict)
	}
	return affected(res, err)
}
