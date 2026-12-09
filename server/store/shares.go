package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// ShareTokenPrefix starts every token of a share link.
const ShareTokenPrefix = "ics_"

// MaxSharesPerJob bounds the live share links of one job.
const MaxSharesPerJob = 20

// ErrTooManyShares is returned by CreateShare when the job has
// MaxSharesPerJob live links.
var ErrTooManyShares = errors.New("too many share links of the job")

// Share is a link that shows a job's HTML report to whoever has it,
// without an account, until it expires or is revoked (deleted).
type Share struct {
	ID        string
	TenantID  int64
	JobID     string
	Hint      string // the first characters of the token, to tell links apart
	CreatedBy string
	CreatedAt time.Time
	ExpiresAt time.Time
	Views     int64
	LastView  *time.Time
}

var shareEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewShareToken returns a new token of a share link (ShareTokenPrefix
// and 256 random bits) and the hash that is stored of it.
func NewShareToken() (token, hash string) {
	var b [32]byte
	rand.Read(b[:])
	token = ShareTokenPrefix + strings.ToLower(shareEncoding.EncodeToString(b[:]))
	return token, ShareTokenHash(token)
}

// ShareTokenHash is the stored form of a token.
func ShareTokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// ShareHint is the part of a token shown in lists of links.
func ShareHint(token string) string {
	t := strings.TrimPrefix(token, ShareTokenPrefix)
	if len(t) > 6 {
		t = t[:6]
	}
	return ShareTokenPrefix + t
}

const shareCols = `id, tenant_id, job_id, hint, created_by, created_at, expires_at, views, last_viewed_at`

func scanShare(sc interface{ Scan(...any) error }) (*Share, error) {
	var s Share
	var created, expires int64
	var last sql.NullInt64
	if err := sc.Scan(&s.ID, &s.TenantID, &s.JobID, &s.Hint, &s.CreatedBy, &created, &expires, &s.Views, &last); err != nil {
		return nil, err
	}
	s.CreatedAt, s.ExpiresAt = time.Unix(created, 0).UTC(), time.Unix(expires, 0).UTC()
	if last.Valid {
		t := time.Unix(last.Int64, 0).UTC()
		s.LastView = &t
	}
	return &s, nil
}

// CreateShare records a share link of the tenant's job with the hash of
// its token, valid until expires; the job's expired links are removed
// first. ErrNotFound: no such job of the tenant; ErrTooManyShares: the
// job has MaxSharesPerJob live links.
func (d *DB) CreateShare(ctx context.Context, tenantID int64, jobID, id, hash, hint string, expires time.Time, by string) (*Share, error) {
	now := d.now()
	s := &Share{ID: id, TenantID: tenantID, JobID: jobID, Hint: hint, CreatedBy: by,
		CreatedAt: time.Unix(now, 0).UTC(), ExpiresAt: expires.UTC().Truncate(time.Second)}
	err := d.tx(ctx, func(tx *dbTx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, jobID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM report_shares WHERE tenant_id = ? AND job_id = ? AND expires_at <= ?`, tenantID, jobID, now); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM report_shares WHERE tenant_id = ? AND job_id = ?`, tenantID, jobID).Scan(&n); err != nil {
			return err
		}
		if n >= MaxSharesPerJob {
			return ErrTooManyShares
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO report_shares (id, tenant_id, job_id, token_hash, hint, created_by, created_at, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, tenantID, jobID, hash, hint, by, now, s.ExpiresAt.Unix())
		return err
	})
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Shares returns the live share links of the tenant's job, newest first.
func (d *DB) Shares(ctx context.Context, tenantID int64, jobID string) ([]*Share, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+shareCols+` FROM report_shares
		WHERE tenant_id = ? AND job_id = ? AND expires_at > ? ORDER BY created_at DESC, id DESC`, tenantID, jobID, d.now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Share
	for rows.Next() {
		s, err := scanShare(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// DeleteShare revokes a share link of the tenant's job (ErrNotFound: no
// such link).
func (d *DB) DeleteShare(ctx context.Context, tenantID int64, jobID, id string) error {
	if !Storable(jobID) || !Storable(id) {
		return ErrNotFound
	}
	return affected(d.sql.ExecContext(ctx, `DELETE FROM report_shares WHERE tenant_id = ? AND job_id = ? AND id = ?`, tenantID, jobID, id))
}

// OpenShare returns the live share link of the tenant with the token and
// counts the view. ErrNotFound: no such link, or it has expired.
func (d *DB) OpenShare(ctx context.Context, tenantID int64, token string) (*Share, error) {
	if !strings.HasPrefix(token, ShareTokenPrefix) || len(token) > 100 {
		return nil, ErrNotFound
	}
	now := d.now()
	hash := ShareTokenHash(token)
	if err := affected(d.sql.ExecContext(ctx, `UPDATE report_shares SET views = views + 1, last_viewed_at = ?
		WHERE tenant_id = ? AND token_hash = ? AND expires_at > ?`, now, tenantID, hash, now)); err != nil {
		return nil, err
	}
	s, err := scanShare(d.sql.QueryRowContext(ctx, `SELECT `+shareCols+` FROM report_shares WHERE tenant_id = ? AND token_hash = ?`, tenantID, hash))
	if errors.Is(err, sql.ErrNoRows) {
		// Revoked between the two statements.
		return nil, ErrNotFound
	}
	return s, err
}

// DeleteExpiredShares removes up to limit expired share links of all
// tenants and returns how many.
func (d *DB) DeleteExpiredShares(ctx context.Context, limit int) (int64, error) {
	res, err := d.sql.ExecContext(ctx, `DELETE FROM report_shares WHERE id IN (SELECT id FROM report_shares WHERE expires_at <= ? LIMIT ?)`, d.now(), limit)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// CurrentTime is the time of the database's clock (Now), for users of
// an interface.
func (d *DB) CurrentTime() time.Time { return d.Now() }
