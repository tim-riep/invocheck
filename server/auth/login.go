package auth

import (
	"context"
	"errors"

	"github.com/tim-riep/invocheck/server/store"
)

// ErrBadCredentials is any failed password login: unknown user, disabled
// user or wrong password look the same to the caller.
var ErrBadCredentials = errors.New("auth: wrong e-mail address or password")

// UserStore is the part of the store a password login uses.
type UserStore interface {
	UserByEmail(ctx context.Context, tenantID int64, email string) (*store.User, error)
	SetPasswordHash(ctx context.Context, tenantID, userID int64, hash string) error
	TouchLogin(ctx context.Context, tenantID, userID int64) error
}

// PasswordLogin checks the password of the tenant's user (store.Platform
// for administrators). On success it records the login and, if the stored
// hash was made with other parameters than p, replaces it with a hash
// with p. An unknown user costs the time of a verification too.
func PasswordLogin(ctx context.Context, us UserStore, tenantID int64, email, password string, p Params) (*store.User, error) {
	u, err := us.UserByEmail(ctx, tenantID, email)
	if errors.Is(err, store.ErrNotFound) {
		VerifyNothing(password)
		return nil, ErrBadCredentials
	}
	if err != nil {
		return nil, err
	}
	ok, rehash, err := VerifyPassword(password, u.PasswordHash, p)
	if errors.Is(err, ErrBadHash) {
		// A user without a password (signed up by OIDC) or with a
		// corrupt hash takes the time of a verification too, so the
		// answer's time does not tell such users from the others.
		VerifyNothing(password)
	} else if err != nil {
		return nil, err
	}
	if !ok || !u.Enabled {
		return nil, ErrBadCredentials
	}
	if rehash {
		h := HashPassword(password, p)
		if err := us.SetPasswordHash(ctx, tenantID, u.ID, h); err != nil {
			return nil, err
		}
		u.PasswordHash = h
	}
	if err := us.TouchLogin(ctx, tenantID, u.ID); err != nil {
		return nil, err
	}
	return u, nil
}
