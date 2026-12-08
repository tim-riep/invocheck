-- PostgreSQL version of ../0022_two_factor.sql (same version number).
-- Two-factor login with a time-based one-time password (TOTP, RFC 6238)
-- for the users of the panels who log in with a password. totp_secret is
-- the base32 secret of the active second factor ('' : none), totp_new the
-- one being set up until its first code is confirmed, totp_step the last
-- time step a code was accepted for (a code is used once), recovery_codes
-- the SHA-256 (hex, space-separated) of the unused recovery codes.
-- mfa_challenge is the SHA-256 of the cookie of a login whose password
-- was right and whose code is awaited, until mfa_until.

ALTER TABLE users ADD COLUMN totp_secret TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN totp_new TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN totp_step BIGINT NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN recovery_codes TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN mfa_challenge TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN mfa_until BIGINT NOT NULL DEFAULT 0;
