package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// TwoFactor is the state of a user's second factor (TOTP).
type TwoFactor struct {
	Secret string // the active secret; "" : no second factor
	New    string // the secret being set up, until confirmed
	Step   int64  // the last time step a code was accepted for
	// Codes are the hashes of the unused recovery codes.
	Codes []string
}

// TwoFactorOf returns the second factor of the tenant's user.
func (d *DB) TwoFactorOf(ctx context.Context, tenantID, userID int64) (*TwoFactor, error) {
	var f TwoFactor
	var codes string
	err := d.sql.QueryRowContext(ctx, `SELECT totp_secret, totp_new, totp_step, recovery_codes FROM users WHERE id = ? AND coalesce(tenant_id, 0) = ?`,
		userID, tenantID).Scan(&f.Secret, &f.New, &f.Step, &codes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	f.Codes = strings.Fields(codes)
	return &f, nil
}

// SetTOTPNew records the secret the user is setting up; it becomes the
// active one with EnableTOTP once a code of it is confirmed.
func (d *DB) SetTOTPNew(ctx context.Context, tenantID, userID int64, secret string) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE users SET totp_new = ? WHERE id = ? AND coalesce(tenant_id, 0) = ?`, secret, userID, tenantID)
	return affected(res, err)
}

// EnableTOTP makes the secret being set up (which must still be secret:
// ErrNotFound otherwise) the user's second factor, with the step of the
// confirming code and the hashes of new recovery codes, and ends the
// user's other sessions (all but keep), which logged in without it.
func (d *DB) EnableTOTP(ctx context.Context, tenantID, userID int64, secret string, step int64, codes []string, keep string) error {
	return d.tx(ctx, func(tx *dbTx) error {
		res, err := tx.ExecContext(ctx, `UPDATE users SET totp_secret = totp_new, totp_new = '', totp_step = ?, recovery_codes = ?, mfa_challenge = '', mfa_until = 0
			WHERE id = ? AND coalesce(tenant_id, 0) = ? AND totp_new = ? AND totp_new <> ''`,
			step, strings.Join(codes, " "), userID, tenantID, secret)
		if err := affected(res, err); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND coalesce(tenant_id, 0) = ? AND id <> ?`, userID, tenantID, keep)
		return err
	})
}

// SetRecoveryCodes replaces the user's recovery codes (hashes) while its
// second factor is on.
func (d *DB) SetRecoveryCodes(ctx context.Context, tenantID, userID int64, codes []string) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE users SET recovery_codes = ? WHERE id = ? AND coalesce(tenant_id, 0) = ? AND totp_secret <> ''`,
		strings.Join(codes, " "), userID, tenantID)
	return affected(res, err)
}

// DisableTOTP turns the user's second factor off (its own choice).
func (d *DB) DisableTOTP(ctx context.Context, tenantID, userID int64) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE users SET `+clearTOTP+` WHERE id = ? AND coalesce(tenant_id, 0) = ?`, userID, tenantID)
	return affected(res, err)
}

const clearTOTP = `totp_secret = '', totp_new = '', totp_step = 0, recovery_codes = '', mfa_challenge = '', mfa_until = 0`

// ResetTOTPBy turns the second factor of the tenant's user off on behalf
// of by (an owner whose user lost the device), only while by is still
// enabled with its session alive (lockActor), and ends the user's
// sessions (by's own kept when it resets its own).
func (d *DB) ResetTOTPBy(ctx context.Context, tenantID, userID int64, by Actor) error {
	return d.tx(ctx, func(tx *dbTx) error {
		if err := d.lockActor(ctx, tx, tenantID, userID, by); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET `+clearTOTP+` WHERE id = ? AND coalesce(tenant_id, 0) = ?`, userID, tenantID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND coalesce(tenant_id, 0) = ? AND id <> ?`, userID, tenantID, keepOwn(userID, by))
		return err
	})
}

// ResetTOTP turns the second factor of the tenant's user off and ends its
// sessions (the command line, for a user without a way in).
func (d *DB) ResetTOTP(ctx context.Context, tenantID, userID int64) error {
	return d.tx(ctx, func(tx *dbTx) error {
		res, err := tx.ExecContext(ctx, `UPDATE users SET `+clearTOTP+` WHERE id = ? AND coalesce(tenant_id, 0) = ?`, userID, tenantID)
		if err := affected(res, err); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
		return err
	})
}

// StartChallenge records a login of the user whose password (hash) was
// right and whose code is awaited: id is the hash of the cookie the
// browser gets, valid until until. A later one replaces it. ErrNotFound:
// the password or the second factor changed meanwhile.
func (d *DB) StartChallenge(ctx context.Context, tenantID, userID int64, passwordHash, id string, until time.Time) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE users SET mfa_challenge = ?, mfa_until = ? WHERE id = ? AND coalesce(tenant_id, 0) = ? AND password_hash = ? AND totp_secret <> '' AND enabled <> 0`,
		id, until.Unix(), userID, tenantID, passwordHash)
	return affected(res, err)
}

// ChallengeUser returns the tenant's user of the pending login id and its
// second factor; ErrNotFound if there is none or it has expired.
func (d *DB) ChallengeUser(ctx context.Context, tenantID int64, id string) (*User, *TwoFactor, error) {
	if id == "" {
		return nil, nil, ErrNotFound
	}
	u, err := scanUser(d.sql.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE coalesce(tenant_id, 0) = ? AND mfa_challenge = ? AND mfa_until > ? AND enabled <> 0`,
		tenantID, id, d.now()))
	if err != nil {
		return nil, nil, err
	}
	f, err := d.TwoFactorOf(ctx, tenantID, u.ID)
	if err != nil {
		return nil, nil, err
	}
	if f.Secret == "" {
		return nil, nil, ErrNotFound
	}
	return u, f, nil
}

// PassChallenge ends the pending login id of the user as passed: with a
// code of the step (after the last one accepted), or, with step 0, with
// the recovery code of the hash code (used up). ErrNotFound: the login is
// no longer pending, or the step or the code was used meanwhile.
func (d *DB) PassChallenge(ctx context.Context, tenantID, userID int64, id string, step int64, code string) error {
	return d.tx(ctx, func(tx *dbTx) error {
		var codes string
		var last int64
		err := tx.QueryRowContext(ctx, `SELECT recovery_codes, totp_step FROM users WHERE id = ? AND coalesce(tenant_id, 0) = ? AND mfa_challenge = ? AND mfa_until > ?`,
			userID, tenantID, id, d.now()).Scan(&codes, &last)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if step > 0 {
			if step <= last {
				return ErrNotFound
			}
			last = step
		} else {
			left, found := []string{}, false
			for _, c := range strings.Fields(codes) {
				if c == code && !found {
					found = true
					continue
				}
				left = append(left, c)
			}
			if !found {
				return ErrNotFound
			}
			codes = strings.Join(left, " ")
		}
		res, err := tx.ExecContext(ctx, `UPDATE users SET totp_step = ?, recovery_codes = ?, mfa_challenge = '', mfa_until = 0 WHERE id = ? AND mfa_challenge = ?`,
			last, codes, userID, id)
		return affected(res, err)
	})
}

// UseTOTPStep records that a code of the step was accepted for the user
// outside a login (turning the second factor off with a code), so it
// cannot be used again; ErrNotFound if the step is not after the last.
func (d *DB) UseTOTPStep(ctx context.Context, tenantID, userID, step int64) error {
	res, err := d.sql.ExecContext(ctx, `UPDATE users SET totp_step = ? WHERE id = ? AND coalesce(tenant_id, 0) = ? AND totp_step < ?`, step, userID, tenantID, step)
	return affected(res, err)
}
