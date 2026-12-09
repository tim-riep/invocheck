package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// The states of a submission's forward.
const (
	SubmitForwardPending = "pending"
	SubmitForwardSent    = "sent"
	SubmitForwardFailed  = "failed"
	// SubmitForwardSkipped: the same file was forwarded before.
	SubmitForwardSkipped = "skipped"
)

// MaxSubmitForwardAttempts bounds the attempts to deliver a forward.
const MaxSubmitForwardAttempts = 6

// SubmitForward is the forward of an invoice uploaded through a
// submission link to the address the link names.
type SubmitForward struct {
	JobID     string
	TenantID  int64
	LinkID    string
	LinkName  string
	To        string
	State     string
	Attempts  int
	NextAt    time.Time
	Error     string // the last attempt's error, or why it was skipped
	CreatedAt time.Time
	SentAt    *time.Time
}

const submitForwardCols = `job_id, tenant_id, link_id, link_name, recipient, state, attempts, next_at, error, created_at, sent_at`

func scanSubmitForward(sc interface{ Scan(...any) error }) (*SubmitForward, error) {
	var f SubmitForward
	var next, created int64
	var sent sql.NullInt64
	if err := sc.Scan(&f.JobID, &f.TenantID, &f.LinkID, &f.LinkName, &f.To, &f.State, &f.Attempts, &next, &f.Error, &created, &sent); err != nil {
		return nil, err
	}
	f.NextAt, f.CreatedAt = time.Unix(next, 0).UTC(), time.Unix(created, 0).UTC()
	if sent.Valid {
		t := time.Unix(sent.Int64, 0).UTC()
		f.SentAt = &t
	}
	return &f, nil
}

// SetSubmitLinkForward sets the address to which the valid invoices
// uploaded through the tenant's link are forwarded ("" none). The link's
// pending forwards follow: to the new address, or, with none, skipped.
// ErrNotFound: no such link.
func (d *DB) SetSubmitLinkForward(ctx context.Context, tenantID int64, id, to string) error {
	if !Storable(to) {
		return ErrBadSubmitLinkName
	}
	if !Storable(id) {
		return ErrNotFound
	}
	return d.tx(ctx, func(tx *dbTx) error {
		if err := affected(tx.ExecContext(ctx, `UPDATE submit_links SET forward_to = ? WHERE tenant_id = ? AND id = ?`, to, tenantID, id)); err != nil {
			return err
		}
		if to == "" {
			_, err := tx.ExecContext(ctx, `UPDATE submit_forwards SET state = ?, error = ? WHERE tenant_id = ? AND link_id = ? AND state = ?`,
				SubmitForwardSkipped, ForwardTurnedOff, tenantID, id, SubmitForwardPending)
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE submit_forwards SET recipient = ? WHERE tenant_id = ? AND link_id = ? AND state = ?`,
			to, tenantID, id, SubmitForwardPending)
		return err
	})
}

// ForwardTurnedOff is why a pending forward was skipped: its link's
// forwarding was turned off.
const ForwardTurnedOff = "the link's forwarding was turned off"

// SubmitLink returns the tenant's submission link (ErrNotFound: none).
func (d *DB) SubmitLink(ctx context.Context, tenantID int64, id string) (*SubmitLink, error) {
	if !Storable(id) {
		return nil, ErrNotFound
	}
	l, err := scanSubmitLink(d.sql.QueryRowContext(ctx, `SELECT `+submitLinkCols+` FROM submit_links WHERE tenant_id = ? AND id = ?`, tenantID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return l, err
}

// AddSubmitForward records the forward of the tenant's job, uploaded
// through the link, to the address: pending and due at once, or, with
// skipped not empty, skipped for that reason.
func (d *DB) AddSubmitForward(ctx context.Context, tenantID int64, jobID string, l *SubmitLink, to, skipped string) (*SubmitForward, error) {
	now := d.now()
	f := &SubmitForward{JobID: jobID, TenantID: tenantID, LinkID: l.ID, LinkName: l.Name, To: to, State: SubmitForwardPending,
		NextAt: time.Unix(now, 0).UTC(), CreatedAt: time.Unix(now, 0).UTC()}
	if skipped != "" {
		f.State, f.Error = SubmitForwardSkipped, cleanForwardError(skipped)
	}
	_, err := d.sql.ExecContext(ctx, `INSERT INTO submit_forwards (job_id, tenant_id, link_id, link_name, recipient, state, next_at, error, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, jobID, tenantID, l.ID, l.Name, to, f.State, now, f.Error, now)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// SubmitForwardOf returns the forward of the tenant's job (ErrNotFound:
// none).
func (d *DB) SubmitForwardOf(ctx context.Context, tenantID int64, jobID string) (*SubmitForward, error) {
	f, err := scanSubmitForward(d.sql.QueryRowContext(ctx, `SELECT `+submitForwardCols+` FROM submit_forwards
		WHERE tenant_id = ? AND job_id = ?`, tenantID, jobID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return f, err
}

// DueSubmitForwards returns up to limit pending forwards that are due.
func (d *DB) DueSubmitForwards(ctx context.Context, limit int) ([]*SubmitForward, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+submitForwardCols+` FROM submit_forwards
		WHERE state = ? AND next_at <= ? ORDER BY next_at, job_id LIMIT ?`, SubmitForwardPending, d.now(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*SubmitForward
	for rows.Next() {
		f, err := scanSubmitForward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// ClaimSubmitForward claims a due pending forward for an attempt: it
// counts the attempt and moves the next attempt lease ahead, so another
// process (or the sweep) does not send it at the same time. It reports
// whether the claim was won.
func (d *DB) ClaimSubmitForward(ctx context.Context, tenantID int64, jobID string, lease time.Duration) (bool, error) {
	now := d.now()
	res, err := d.sql.ExecContext(ctx, `UPDATE submit_forwards SET attempts = attempts + 1, next_at = ?
		WHERE tenant_id = ? AND job_id = ? AND state = ? AND next_at <= ?`,
		now+int64(lease/time.Second), tenantID, jobID, SubmitForwardPending, now)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// SubmitForwardSent records that the forward went out.
func (d *DB) SubmitForwardSent(ctx context.Context, tenantID int64, jobID string) error {
	return affected(d.sql.ExecContext(ctx, `UPDATE submit_forwards SET state = ?, error = '', sent_at = ?
		WHERE tenant_id = ? AND job_id = ?`, SubmitForwardSent, d.now(), tenantID, jobID))
}

// SubmitForwardFailed records a failed attempt: tried again at next, or,
// with a zero next, failed for good (next_at is then when it failed).
// Only a pending forward changes.
func (d *DB) SubmitForwardFailed(ctx context.Context, tenantID int64, jobID, reason string, next time.Time) error {
	state, at := SubmitForwardPending, next.Unix()
	if next.IsZero() {
		state, at = SubmitForwardFailed, d.now()
	}
	// A forward skipped meanwhile (SetSubmitLinkForward) stays skipped.
	_, err := d.sql.ExecContext(ctx, `UPDATE submit_forwards SET state = ?, error = ?, next_at = ?
		WHERE tenant_id = ? AND job_id = ? AND state = ?`, state, cleanForwardError(reason), at, tenantID, jobID, SubmitForwardPending)
	return err
}

func cleanForwardError(s string) string {
	s = strings.ToValidUTF8(strings.Join(strings.Fields(s), " "), "")
	if len(s) > maxMailError {
		s = strings.ToValidUTF8(s[:maxMailError], "")
	}
	if s == "" {
		s = "failed"
	}
	return s
}

// FailedSubmitForwards returns the tenant's forwards that failed for good
// since since, newest first, at most limit.
func (d *DB) FailedSubmitForwards(ctx context.Context, tenantID int64, since time.Time, limit int) ([]*SubmitForward, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+submitForwardCols+` FROM submit_forwards
		WHERE tenant_id = ? AND state = ? AND next_at >= ? ORDER BY next_at DESC, job_id LIMIT ?`,
		tenantID, SubmitForwardFailed, since.Unix(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*SubmitForward
	for rows.Next() {
		f, err := scanSubmitForward(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
