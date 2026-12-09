package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

// Automatic report mails: when a tenant's owners turn them on, each
// invalid check sent by the API or uploaded in the panel (not one of the
// e-mail ingestion, which answers the sender itself, and not one of a
// submission link, whose supplier sees the result at once) is mailed to
// the seller's address in the invoice, as a user would from the check's
// page. The jobs' column auto_mail records what became of it.

// AutoMail is the tenant's setting of the automatic report mails.
type AutoMail struct {
	// Since is when they were turned on (Unix seconds): only checks made
	// since are mailed.
	Since int64 `json:"since"`
	// SubmitLink adds a new submission link for the corrected invoice.
	SubmitLink bool `json:"submit_link,omitempty"`
	// ReplyTo is where the suppliers' answers go ("" none).
	ReplyTo string `json:"reply_to,omitempty"`
}

// Outcomes of an automatic report mail (the jobs' column auto_mail).
const (
	AutoMailPending    = "pending"
	AutoMailSent       = "sent"
	AutoMailFailed     = "failed"
	AutoMailNoAddress  = "no_address"
	AutoMailRepeat     = "repeat"
	AutoMailLimit      = "limit"
	AutoMailUnreadable = "unreadable"
	// AutoMailLeftOut: the tenant's contact of the seller leaves it out
	// (SellerContact.NoAutoMail).
	AutoMailLeftOut = "left_out"
)

// AutoMailActor is the actor of the automatic report mails (SentBy, the
// audit log).
const AutoMailActor = "automatic"

// SetTenantAutoMail sets the tenant's automatic report mails; nil turns
// them off.
func (d *DB) SetTenantAutoMail(ctx context.Context, tenantID int64, a *AutoMail) error {
	var res sql.Result
	var err error
	if a == nil {
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonRemove("settings_json", "auto_mail"))+` WHERE id = ?`, tenantID)
	} else {
		b, _ := json.Marshal(a)
		res, err = d.sql.ExecContext(ctx, `UPDATE tenants SET settings_json = `+d.sql.jsonText(d.sql.jsonSetJSON("settings_json", "auto_mail"))+` WHERE id = ?`, string(b), tenantID)
	}
	return affected(res, err)
}

// AutoMailDue returns up to limit of the tenant's checks created at or
// after since that are due an automatic report mail: done, invalid, sent
// by the API or the panel, still in the buffer, not mailed yet and not
// marked as handled (by a user or a later valid check of the invoice:
// the supplier is not sent a report of an invoice dealt with); oldest
// first.
func (d *DB) AutoMailDue(ctx context.Context, tenantID int64, since time.Time, limit int) ([]*Job, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+jobCols+jobFrom+`WHERE j.tenant_id = ? AND j.created_at >= ?
		AND j.state = ? AND j.verdict = 'invalid' AND j.origin = '' AND j.auto_mail = '' AND j.handled_at = 0 AND j.expires_at > ?
		ORDER BY j.created_at, j.id LIMIT ?`, tenantID, since.Unix(), StateDone, d.now(), limit)
	if err != nil {
		return nil, err
	}
	return collectJobs(rows)
}

// ClaimAutoMail marks the tenant's check as being mailed; false if it was
// mailed already or is marked as handled.
func (d *DB) ClaimAutoMail(ctx context.Context, tenantID int64, jobID string) (bool, error) {
	res, err := d.sql.ExecContext(ctx, `UPDATE jobs SET auto_mail = ? WHERE tenant_id = ? AND id = ? AND auto_mail = '' AND handled_at = 0`,
		AutoMailPending, tenantID, jobID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// SetAutoMail records the outcome of the check's automatic report mail;
// "" hands it back to the sweep for another attempt.
func (d *DB) SetAutoMail(ctx context.Context, tenantID int64, jobID, outcome string) error {
	return affected(d.sql.ExecContext(ctx, `UPDATE jobs SET auto_mail = ? WHERE tenant_id = ? AND id = ?`, outcome, tenantID, jobID))
}

// AutoMailOf returns the outcome of the check's automatic report mail
// ("" none); ErrNotFound if the tenant has no such check.
func (d *DB) AutoMailOf(ctx context.Context, tenantID int64, jobID string) (string, error) {
	var s string
	err := d.sql.QueryRowContext(ctx, `SELECT auto_mail FROM jobs WHERE tenant_id = ? AND id = ?`, tenantID, jobID).Scan(&s)
	if err == sql.ErrNoRows {
		return "", ErrNotFound
	}
	return s, err
}

// AutoMailAttempts counts the automatic mails of the check's report
// that could not be sent.
func (d *DB) AutoMailAttempts(ctx context.Context, tenantID int64, jobID string) (int, error) {
	var n int
	err := d.sql.QueryRowContext(ctx, `SELECT count(*) FROM report_mails WHERE tenant_id = ? AND job_id = ? AND sent_by = ? AND error <> ''`,
		tenantID, jobID, AutoMailActor).Scan(&n)
	return n, err
}
