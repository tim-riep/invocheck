package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Session is a row of sessions with the user it belongs to. ID is the
// SHA-256 of the cookie value (hex); the value itself is not stored.
type Session struct {
	ID         string
	TenantID   int64 // Platform for administrators
	CSRFToken  string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastSeenAt time.Time
	User       User
	// RequireTwoFactor: the session's tenant requires a second factor of
	// its users with a password (Settings.RequireTwoFactor).
	RequireTwoFactor bool
}

// CreateSession records a session of the user; s.ID, s.CSRFToken and
// s.ExpiresAt are set by the caller. The user must belong to s.TenantID,
// be enabled and still have the password hash and the single sign-on
// link of s.User, which the login read (ErrNotFound otherwise): a login
// that verified the old password just before an owner set a new one and
// ended the sessions (ResetPassword) started its session just after, with
// the old password (review BN5), and so did an OIDC login just before an
// owner unlinked the user (ClearOIDCSubject). Likewise a login that read
// the user just before an owner disabled it (SetUserEnabled, which ends
// the sessions) left a session that its user's being disabled hid, and
// that came back when the owner enabled the user again (review BQ1); so
// did one just before an administrator disabled the user's tenant
// (SetTenantEnabled), so a tenant's user's tenant must be enabled too.
func (d *DB) CreateSession(ctx context.Context, s *Session, ip, userAgent string) error {
	now := d.now()
	s.CreatedAt = time.Unix(now, 0).UTC()
	s.LastSeenAt = s.CreatedAt
	// The client's header, bounded and made UTF-8 (a cut in a character
	// or a byte of another encoding was refused by PostgreSQL, and the
	// login failed with it).
	userAgent = field(userAgent, 200)
	res, err := d.sql.ExecContext(ctx, `INSERT INTO sessions (id, user_id, tenant_id, csrf_token, created_at, expires_at, last_seen_at, ip, user_agent)
		SELECT CAST(? AS TEXT), u.id, u.tenant_id, CAST(? AS TEXT), CAST(? AS BIGINT), CAST(? AS BIGINT), CAST(? AS BIGINT), CAST(? AS TEXT), CAST(? AS TEXT) FROM users u WHERE u.id = ? AND coalesce(u.tenant_id, 0) = ? AND u.enabled <> 0 AND u.password_hash = ? AND coalesce(u.oidc_subject, '') = ?
			AND (u.tenant_id IS NULL OR EXISTS (SELECT 1 FROM tenants t WHERE t.id = u.tenant_id AND t.enabled <> 0))`,
		s.ID, s.CSRFToken, now, s.ExpiresAt.Unix(), now, ip, userAgent, s.User.ID, s.TenantID, s.User.PasswordHash, s.User.OIDCSubject)
	return affected(res, err)
}

// SessionByID returns the session with the (hashed) id and its user,
// whatever the tenant; the caller compares the tenant and the times.
func (d *DB) SessionByID(ctx context.Context, id string) (*Session, error) {
	var s Session
	var created, expires, seen int64
	row := d.sql.QueryRowContext(ctx, `SELECT s.id, coalesce(s.tenant_id, 0), s.csrf_token, s.created_at, s.expires_at, s.last_seen_at,
		u.id, coalesce(u.tenant_id, 0), u.email, u.password_hash, u.role, u.enabled, u.created_at, u.last_login_at, coalesce(u.oidc_subject, ''), u.totp_secret <> '',
		coalesce(t.settings_json, '{}')
		FROM sessions s JOIN users u ON u.id = s.user_id LEFT JOIN tenants t ON t.id = s.tenant_id WHERE s.id = ?`, id)
	var uc int64
	var last sql.NullInt64
	var settings string
	err := row.Scan(&s.ID, &s.TenantID, &s.CSRFToken, &created, &expires, &seen,
		&s.User.ID, &s.User.TenantID, &s.User.Email, &s.User.PasswordHash, &s.User.Role, &s.User.Enabled, &uc, &last, &s.User.OIDCSubject, &s.User.TwoFactor, &settings)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.CreatedAt, s.ExpiresAt, s.LastSeenAt = time.Unix(created, 0).UTC(), time.Unix(expires, 0).UTC(), time.Unix(seen, 0).UTC()
	s.User.CreatedAt = time.Unix(uc, 0).UTC()
	s.User.LastLoginAt = nullTime(last)
	var st Settings
	if json.Unmarshal([]byte(settings), &st) == nil {
		s.RequireTwoFactor = st.RequireTwoFactor
	}
	return &s, nil
}

// TouchSession records a use of the session.
func (d *DB) TouchSession(ctx context.Context, id string) error {
	_, err := d.sql.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE id = ?`, d.now(), id)
	return err
}

// DeleteSession removes the session (logout).
func (d *DB) DeleteSession(ctx context.Context, id string) error {
	_, err := d.sql.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, id)
	return err
}

// DeleteAllSessions removes every session of the panels, the
// administrators' too, and returns how many there were. A restore runs
// it: the sessions of the backup include those ended since (a new
// password, a disabled user, a logout), which would come back to life.
func (d *DB) DeleteAllSessions(ctx context.Context) (int64, error) {
	res, err := d.sql.ExecContext(ctx, `DELETE FROM sessions`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PurgeSessions removes the sessions past their absolute expiry or idle
// since before idleCutoff.
func (d *DB) PurgeSessions(ctx context.Context, idleCutoff time.Time) (int64, error) {
	res, err := d.sql.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ? OR last_seen_at < ?`, d.now(), idleCutoff.Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
