package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Roles of users.
const (
	RoleOwner  = "owner"  // manages the tenant's users, keys and settings
	RoleMember = "member" // checks invoices, reads jobs
	RoleAdmin  = "admin"  // platform administrator, no tenant
)

// Platform is the tenant id of platform administrators (stored as NULL).
const Platform int64 = 0

// User is a row of users.
type User struct {
	ID           int64
	TenantID     int64 // Platform for administrators
	Email        string
	PasswordHash string
	Role         string
	Enabled      bool
	CreatedAt    time.Time
	LastLoginAt  *time.Time
	// OIDCSubject is the subject of the user's OIDC login ("" if none
	// yet).
	OIDCSubject string
	// TwoFactor: the user logs in with a code of its authenticator app
	// after the password (TwoFactorOf has the details).
	TwoFactor bool
}

const userCols = `id, coalesce(tenant_id, 0), email, password_hash, role, enabled, created_at, last_login_at, coalesce(oidc_subject, ''), totp_secret <> ''`

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	var u User
	var created int64
	var last sql.NullInt64
	err := row.Scan(&u.ID, &u.TenantID, &u.Email, &u.PasswordHash, &u.Role, &u.Enabled, &created, &last, &u.OIDCSubject, &u.TwoFactor)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.CreatedAt = time.Unix(created, 0).UTC()
	u.LastLoginAt = nullTime(last)
	return &u, nil
}

func tenantArg(tenantID int64) any {
	if tenantID == Platform {
		return nil
	}
	return tenantID
}

// NormalizeEmail is the form e-mail addresses are stored and looked up in.
func NormalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// MaxEmail is the longest e-mail address a user can have; a login with a
// longer one fails without a lookup.
const MaxEmail = 254

// ValidEmail reports whether the normalised address email may be a
// user's: it has an @, at most MaxEmail bytes and is text both databases
// hold (Storable). The panels and the
// command line create users only with such addresses, so each of them
// can log in.
func ValidEmail(email string) bool {
	return strings.Contains(email, "@") && len(email) <= MaxEmail && Storable(email)
}

// CreateUser adds a user to the tenant (Platform with role admin for a
// platform administrator). The e-mail address is unique per tenant.
func (d *DB) CreateUser(ctx context.Context, tenantID int64, email, passwordHash, role string) (*User, error) {
	if (tenantID == Platform) != (role == RoleAdmin) {
		return nil, fmt.Errorf("store: role %q does not fit tenant %d", role, tenantID)
	}
	email = NormalizeEmail(email)
	row := d.sql.QueryRowContext(ctx, `INSERT INTO users (tenant_id, email, password_hash, role, created_at) VALUES (?, ?, ?, ?, ?)
		RETURNING `+userCols, tenantArg(tenantID), email, passwordHash, role, d.now())
	u, err := scanUser(row)
	if isUnique(err) {
		return nil, fmt.Errorf("user %q: %w", email, ErrConflict)
	}
	return u, err
}

// UserByEmail returns the tenant's user with the address.
func (d *DB) UserByEmail(ctx context.Context, tenantID int64, email string) (*User, error) {
	// No user has an address PostgreSQL cannot hold (ValidEmail), which
	// it would refuse with an error instead of finding none.
	if !Storable(email) {
		return nil, ErrNotFound
	}
	return scanUser(d.sql.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE coalesce(tenant_id, 0) = ? AND email = ?`,
		tenantID, NormalizeEmail(email)))
}

// Users lists the tenant's users by e-mail address.
func (d *DB) Users(ctx context.Context, tenantID int64) ([]*User, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+userCols+` FROM users WHERE coalesce(tenant_id, 0) = ? ORDER BY email`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var us []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		us = append(us, u)
	}
	return us, rows.Err()
}

// UpgradePasswordHash replaces the password hash old of the tenant's user
// by hash, a hash of the same password with the current parameters (on
// login). ErrNotFound: the user is not the tenant's, or its hash is no
// longer old. A login that read the hash before an owner set a new
// password (ResetPassword) wrote the old password's new hash over it, and
// the old password, perhaps a stolen one, worked again (review BN4).
func (d *DB) UpgradePasswordHash(ctx context.Context, tenantID, userID int64, old, hash string) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ? AND coalesce(tenant_id, 0) = ? AND password_hash = ?`,
		hash, userID, tenantID, old)
	return affected(res, err)
}

// ResetPassword replaces the password hash of the tenant's user and ends
// the user's sessions but the one with the id keep ("" ends all), in one
// transaction. Two writes in turn (the hash, then the sessions) left
// the sessions alive when the second failed or
// the request was cancelled between them: the new password was set, the
// owner saw an error, and a stolen session the reset was to end went on
// (review BN3).
func (d *DB) ResetPassword(ctx context.Context, tenantID, userID int64, hash, keep string) error {
	return d.tx(ctx, func(tx *dbTx) error {
		return resetPassword(ctx, tx, tenantID, userID, hash, keep)
	})
}

func resetPassword(ctx context.Context, tx *dbTx, tenantID, userID int64, hash, keep string) error {
	// A login pending for the code of the second factor ends with the
	// password it was started with (review BS1).
	res, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ?, mfa_challenge = '', mfa_until = 0 WHERE id = ? AND coalesce(tenant_id, 0) = ?`, hash, userID, tenantID)
	if err := affected(res, err); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND coalesce(tenant_id, 0) = ? AND id <> ?`, userID, tenantID, keep)
	return err
}

// TouchLogin records a login of the tenant's user.
func (d *DB) TouchLogin(ctx context.Context, tenantID, userID int64) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE users SET last_login_at = ? WHERE id = ? AND coalesce(tenant_id, 0) = ?`, d.now(), userID, tenantID)
	return affected(res, err)
}

// User returns the tenant's user with the id.
func (d *DB) User(ctx context.Context, tenantID, userID int64) (*User, error) {
	return scanUser(d.sql.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE id = ? AND coalesce(tenant_id, 0) = ?`, userID, tenantID))
}

// ErrActorGone is returned by the changes made on behalf of a user
// (Actor) when that user is no longer enabled or its session has ended.
var ErrActorGone = errors.New("the acting user's session has ended")

// Actor is the user on whose behalf a change is made, by the session of
// its request.
type Actor struct {
	UserID  int64
	Session string // the session's (hashed) id
}

// lockActor locks the rows of the tenant's users target and by.UserID
// (in the order of their ids on PostgreSQL; SQLite's transactions are
// immediate) and checks that target exists (ErrNotFound) and that by is
// still enabled with its session alive (ErrActorGone). Every change that
// ends a user's sessions (a new password, a disable, an unlink) writes
// the user's row first, so a change by an actor whose sessions such a
// change ended meanwhile is refused. Two owners disabling each other at
// once were both disabled, and an owner's disable of another who at the
// same time set the first one's password left the tenant without an
// owner who could log in (review BR1).
func (d *DB) lockActor(ctx context.Context, tx *dbTx, tenantID, target int64, by Actor) error {
	lock := ""
	if d.sql.pg {
		lock = " FOR UPDATE"
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, enabled FROM users WHERE id IN (?, ?) AND coalesce(tenant_id, 0) = ? ORDER BY id`+lock, target, by.UserID, tenantID)
	if err != nil {
		return err
	}
	found, actor := false, false
	for rows.Next() {
		var id int64
		var enabled bool
		if err := rows.Scan(&id, &enabled); err != nil {
			rows.Close()
			return err
		}
		if id == target {
			found = true
		}
		if id == by.UserID && enabled {
			actor = true
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if !found {
		return ErrNotFound
	}
	if !actor {
		return ErrActorGone
	}
	var n int
	err = tx.QueryRowContext(ctx, `SELECT count(*) FROM sessions WHERE id = ? AND user_id = ? AND coalesce(tenant_id, 0) = ?`, by.Session, by.UserID, tenantID).Scan(&n)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrActorGone
	}
	return nil
}

// DisableUserBy disables the tenant's user, as SetUserEnabled, on behalf
// of by, and only while by is still enabled with its session alive
// (lockActor).
func (d *DB) DisableUserBy(ctx context.Context, tenantID, userID int64, by Actor) error {
	return d.tx(ctx, func(tx *dbTx) error {
		if err := d.lockActor(ctx, tx, tenantID, userID, by); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET enabled = 0, mfa_challenge = '', mfa_until = 0 WHERE id = ? AND coalesce(tenant_id, 0) = ?`, userID, tenantID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
		return err
	})
}

// ResetPasswordBy is ResetPassword on behalf of by, only while by is
// still enabled with its session alive (lockActor); by's own session is
// kept when it sets its own password.
func (d *DB) ResetPasswordBy(ctx context.Context, tenantID, userID int64, hash string, by Actor) error {
	return d.tx(ctx, func(tx *dbTx) error {
		if err := d.lockActor(ctx, tx, tenantID, userID, by); err != nil {
			return err
		}
		return resetPassword(ctx, tx, tenantID, userID, hash, keepOwn(userID, by))
	})
}

// ClearOIDCSubjectBy is ClearOIDCSubject on behalf of by, only while by
// is still enabled with its session alive (lockActor); by's own session
// is kept when it unlinks its own account.
func (d *DB) ClearOIDCSubjectBy(ctx context.Context, tenantID, userID int64, by Actor) error {
	return d.tx(ctx, func(tx *dbTx) error {
		if err := d.lockActor(ctx, tx, tenantID, userID, by); err != nil {
			return err
		}
		return clearOIDCSubject(ctx, tx, tenantID, userID, keepOwn(userID, by))
	})
}

// actorAlive checks, inside tx, that by is still enabled with its session
// alive (lockActor), locking its row.
func (d *DB) actorAlive(ctx context.Context, tx *dbTx, tenantID int64, by Actor) error {
	if err := d.lockActor(ctx, tx, tenantID, by.UserID, by); err != nil {
		if errors.Is(err, ErrNotFound) {
			return ErrActorGone
		}
		return err
	}
	return nil
}

// CreateUserBy is CreateUser on behalf of by, only while by is still
// enabled with its session alive (ErrActorGone): an owner whose disable
// came while its request to add a user ran kept a way in by the new user
// (review BR1).
func (d *DB) CreateUserBy(ctx context.Context, tenantID int64, email, passwordHash, role string, by Actor) (*User, error) {
	if tenantID == Platform || role == RoleAdmin {
		return nil, fmt.Errorf("store: role %q does not fit tenant %d", role, tenantID)
	}
	var u *User
	err := d.tx(ctx, func(tx *dbTx) error {
		if err := d.actorAlive(ctx, tx, tenantID, by); err != nil {
			return err
		}
		var err error
		u, err = scanUser(tx.QueryRowContext(ctx, `INSERT INTO users (tenant_id, email, password_hash, role, created_at) VALUES (?, ?, ?, ?, ?)
			RETURNING `+userCols, tenantID, NormalizeEmail(email), passwordHash, role, d.now()))
		if isUnique(err) {
			return fmt.Errorf("user %q: %w", NormalizeEmail(email), ErrConflict)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return u, nil
}

// keepOwn is the session to keep in a change of userID by by: by's
// session if the change is of by itself, else none.
func keepOwn(userID int64, by Actor) string {
	if userID == by.UserID {
		return by.Session
	}
	return ""
}

// SetUserEnabled enables or disables the tenant's user; disabling also
// ends the user's sessions.
func (d *DB) SetUserEnabled(ctx context.Context, tenantID, userID int64, enabled bool) error {
	return d.tx(ctx, func(tx *dbTx) error {
		res, err := tx.ExecContext(ctx, `UPDATE users SET enabled = ? WHERE id = ? AND coalesce(tenant_id, 0) = ?`, enabled, userID, tenantID)
		if err := affected(res, err); err != nil {
			return err
		}
		if enabled {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET mfa_challenge = '', mfa_until = 0 WHERE id = ?`, userID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
		return err
	})
}
