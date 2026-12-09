package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// The bounds of the reports mailed from jobs' pages: a tenant mails
// MaxReportMailsPerDay in 24 hours, a job MaxReportMailsPerJob in all.
// The mails go out by the platform's SMTP server to addresses the
// tenant chooses, so they are few.
const (
	MaxReportMailsPerDay = 50
	MaxReportMailsPerJob = 10
)

// ErrTooManyReportMails is returned by AddReportMail when the tenant or
// the job has sent as many mails as it may.
var ErrTooManyReportMails = errors.New("too many report mails")

// ReportMail is a report of a job mailed to someone, usually the
// invoice's supplier. Error is why it could not be sent ("" sent).
type ReportMail struct {
	ID       string
	TenantID int64
	JobID    string
	To       string
	SentBy   string
	SentAt   time.Time
	Error    string
}

// maxMailError is the length an error of a report mail is cut to.
const maxMailError = 300

// AddReportMail records a mail of the tenant's job to the address before
// it is sent, so the bounds hold for mails at once. ErrNotFound: no such
// job of the tenant; ErrTooManyReportMails: the tenant sent
// MaxReportMailsPerDay mails in the last 24 hours (of deleted jobs too),
// or the job
// MaxReportMailsPerJob.
func (d *DB) AddReportMail(ctx context.Context, tenantID int64, jobID, id, to, by string) (*ReportMail, error) {
	now := d.now()
	m := &ReportMail{ID: id, TenantID: tenantID, JobID: jobID, To: to, SentBy: by, SentAt: time.Unix(now, 0).UTC()}
	err := d.tx(ctx, func(tx *dbTx) error {
		if d.sql.pg {
			// Mails at once wait for each other, so the bounds hold under
			// READ COMMITTED as well (SQLite writes one at a time).
			var id int64
			err := tx.QueryRowContext(ctx, `SELECT id FROM tenants WHERE id = ? FOR UPDATE`, tenantID).Scan(&id)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, jobID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		// The day's bound counts report_mail_sends, which outlive the
		// jobs (review BZ1).
		if _, err := tx.ExecContext(ctx, `DELETE FROM report_mail_sends WHERE tenant_id = ? AND sent_at <= ?`,
			tenantID, now-24*3600); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM report_mail_sends WHERE tenant_id = ? AND sent_at > ?`,
			tenantID, now-24*3600).Scan(&n); err != nil {
			return err
		}
		if n >= MaxReportMailsPerDay {
			return ErrTooManyReportMails
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM report_mails WHERE tenant_id = ? AND job_id = ?`,
			tenantID, jobID).Scan(&n); err != nil {
			return err
		}
		if n >= MaxReportMailsPerJob {
			return ErrTooManyReportMails
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO report_mails (id, tenant_id, job_id, recipient, sent_by, sent_at)
			VALUES (?, ?, ?, ?, ?, ?)`, id, tenantID, jobID, to, by, now); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO report_mail_sends (tenant_id, sent_at) VALUES (?, ?)`, tenantID, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return m, nil
}

// ReportMailFailed records why the tenant's report mail could not be
// sent.
func (d *DB) ReportMailFailed(ctx context.Context, tenantID int64, id, reason string) error {
	reason = strings.ToValidUTF8(strings.Join(strings.Fields(reason), " "), "")
	if len(reason) > maxMailError {
		reason = strings.ToValidUTF8(reason[:maxMailError], "")
	}
	if reason == "" {
		reason = "failed"
	}
	return affected(d.sql.ExecContext(ctx, `UPDATE report_mails SET error = ? WHERE tenant_id = ? AND id = ?`, reason, tenantID, id))
}

// ReportMails returns the mails of the tenant's job, newest first.
func (d *DB) ReportMails(ctx context.Context, tenantID int64, jobID string) ([]*ReportMail, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT id, tenant_id, job_id, recipient, sent_by, sent_at, error FROM report_mails
		WHERE tenant_id = ? AND job_id = ? ORDER BY sent_at DESC, id DESC`, tenantID, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*ReportMail
	for rows.Next() {
		var m ReportMail
		var at int64
		if err := rows.Scan(&m.ID, &m.TenantID, &m.JobID, &m.To, &m.SentBy, &at, &m.Error); err != nil {
			return nil, err
		}
		m.SentAt = time.Unix(at, 0).UTC()
		out = append(out, &m)
	}
	return out, rows.Err()
}

// ReportMailsAfter returns up to limit mails of the tenant's reports,
// oldest first, after the mail after (nil: from the first), for the
// export of the tenant's data a page at a time.
func (d *DB) ReportMailsAfter(ctx context.Context, tenantID int64, after *ReportMail, limit int) ([]*ReportMail, error) {
	q := `SELECT id, tenant_id, job_id, recipient, sent_by, sent_at, error FROM report_mails WHERE tenant_id = ?`
	args := []any{tenantID}
	if after != nil {
		at := after.SentAt.Unix()
		q += ` AND (sent_at > ? OR (sent_at = ? AND id > ?))`
		args = append(args, at, at, after.ID)
	}
	q += ` ORDER BY sent_at, id LIMIT ?`
	args = append(args, limit)
	rows, err := d.sql.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*ReportMail
	for rows.Next() {
		var m ReportMail
		var at int64
		if err := rows.Scan(&m.ID, &m.TenantID, &m.JobID, &m.To, &m.SentBy, &at, &m.Error); err != nil {
			return nil, err
		}
		m.SentAt = time.Unix(at, 0).UTC()
		out = append(out, &m)
	}
	return out, rows.Err()
}
