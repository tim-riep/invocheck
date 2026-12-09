package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// SubmitTokenPrefix starts every token of a submission link.
const SubmitTokenPrefix = "icu_"

// MaxSubmitLinks bounds the submission links of one tenant, expired ones
// included (an owner deletes those).
const MaxSubmitLinks = 100

// OriginLink is the origin of a job uploaded through a submission link.
const OriginLink = "link"

// ErrTooManySubmitLinks is returned by CreateSubmitLink when the tenant
// has MaxSubmitLinks links.
var ErrTooManySubmitLinks = errors.New("too many submission links")

// ErrBadSubmitLinkName is returned by CreateSubmitLink for a name the
// database cannot hold (NUL, not UTF-8).
var ErrBadSubmitLinkName = errors.New("the name of the link cannot be stored")

// SubmitLink is a link through which whoever has it (a supplier) uploads
// invoices to the tenant's checks without an account, until it expires
// or is deleted.
type SubmitLink struct {
	ID        string
	TenantID  int64
	Name      string // whom the link is for, such as a supplier
	Hint      string // the first characters of the token
	CreatedBy string
	CreatedAt time.Time
	ExpiresAt time.Time
	Uploads   int64
	LastUse   *time.Time
	// ForwardTo is where the valid invoices uploaded through the link
	// are forwarded ("" nowhere).
	ForwardTo string
}

// Live reports whether the link takes uploads at now.
func (l *SubmitLink) Live(now time.Time) bool { return l.ExpiresAt.After(now) }

// NewSubmitToken returns a new token of a submission link
// (SubmitTokenPrefix and 256 random bits) and the hash that is stored.
func NewSubmitToken() (token, hash string) {
	t, _ := NewShareToken()
	token = SubmitTokenPrefix + strings.TrimPrefix(t, ShareTokenPrefix)
	return token, ShareTokenHash(token)
}

// SubmitHint is the part of a token shown in lists of links.
func SubmitHint(token string) string {
	t := strings.TrimPrefix(token, SubmitTokenPrefix)
	if len(t) > 6 {
		t = t[:6]
	}
	return SubmitTokenPrefix + t
}

const submitLinkCols = `id, tenant_id, name, hint, created_by, created_at, expires_at, uploads, last_upload_at, forward_to`

func scanSubmitLink(sc interface{ Scan(...any) error }) (*SubmitLink, error) {
	var l SubmitLink
	var created, expires int64
	var last sql.NullInt64
	if err := sc.Scan(&l.ID, &l.TenantID, &l.Name, &l.Hint, &l.CreatedBy, &created, &expires, &l.Uploads, &last, &l.ForwardTo); err != nil {
		return nil, err
	}
	l.CreatedAt, l.ExpiresAt = time.Unix(created, 0).UTC(), time.Unix(expires, 0).UTC()
	if last.Valid {
		t := time.Unix(last.Int64, 0).UTC()
		l.LastUse = &t
	}
	return &l, nil
}

// CreateSubmitLink records a submission link of the tenant named name
// with the hash of its token, valid until expires.
// ErrTooManySubmitLinks: the tenant has MaxSubmitLinks links.
func (d *DB) CreateSubmitLink(ctx context.Context, tenantID int64, id, name, hash, hint string, expires time.Time, by string) (*SubmitLink, error) {
	if !Storable(name) || !Storable(by) {
		return nil, ErrBadSubmitLinkName
	}
	now := d.now()
	l := &SubmitLink{ID: id, TenantID: tenantID, Name: name, Hint: hint, CreatedBy: by,
		CreatedAt: time.Unix(now, 0).UTC(), ExpiresAt: expires.UTC().Truncate(time.Second)}
	err := d.tx(ctx, func(tx *dbTx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM submit_links WHERE tenant_id = ?`, tenantID).Scan(&n); err != nil {
			return err
		}
		if n >= MaxSubmitLinks {
			return ErrTooManySubmitLinks
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO submit_links (id, tenant_id, name, token_hash, hint, created_by, created_at, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, tenantID, name, hash, hint, by, now, l.ExpiresAt.Unix())
		return err
	})
	if err != nil {
		return nil, err
	}
	return l, nil
}

// SubmitLinks returns the tenant's submission links, expired ones
// included, newest first.
func (d *DB) SubmitLinks(ctx context.Context, tenantID int64) ([]*SubmitLink, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+submitLinkCols+` FROM submit_links
		WHERE tenant_id = ? ORDER BY created_at DESC, id DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*SubmitLink
	for rows.Next() {
		l, err := scanSubmitLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// DeleteSubmitLink deletes a submission link of the tenant and returns
// its name, for the audit log (ErrNotFound: no such link).
func (d *DB) DeleteSubmitLink(ctx context.Context, tenantID int64, id string) (string, error) {
	if !Storable(id) {
		return "", ErrNotFound
	}
	var name string
	err := d.sql.QueryRowContext(ctx, `DELETE FROM submit_links WHERE tenant_id = ? AND id = ? RETURNING name`, tenantID, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}

// OpenSubmitLink returns the live submission link of the tenant with the
// token. ErrNotFound: no such link, or it has expired.
func (d *DB) OpenSubmitLink(ctx context.Context, tenantID int64, token string) (*SubmitLink, error) {
	if !strings.HasPrefix(token, SubmitTokenPrefix) || len(token) > 100 || !Storable(token) {
		return nil, ErrNotFound
	}
	l, err := scanSubmitLink(d.sql.QueryRowContext(ctx, `SELECT `+submitLinkCols+` FROM submit_links
		WHERE tenant_id = ? AND token_hash = ? AND expires_at > ?`, tenantID, ShareTokenHash(token), d.now()))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return l, err
}

// CountSubmitUpload counts an upload through the tenant's link.
func (d *DB) CountSubmitUpload(ctx context.Context, tenantID int64, id string) error {
	return affected(d.sql.ExecContext(ctx, `UPDATE submit_links SET uploads = uploads + 1, last_upload_at = ?
		WHERE tenant_id = ? AND id = ?`, d.now(), tenantID, id))
}
