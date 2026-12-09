package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Security of a mail connection.
const (
	MailTLS      = "tls"      // TLS from the start (IMAPS 993, SMTPS 465)
	MailStartTLS = "starttls" // STARTTLS (143, 587)
	MailPlain    = "plain"    // no TLS: development only (mail.allow_insecure)
)

// Authentication of a mailbox.
const (
	MailAuthPassword = "password"
	MailAuthOAuth2   = "oauth2" // XOAUTH2 with an access token, or one fetched with a refresh token
)

// Replies to a mail.
const (
	MailReplyNone    = "none"
	MailReplySender  = "sender"
	MailReplyAddress = "address"
)

// Forwarding of a mail's invoices.
const (
	MailForwardNone  = "none"
	MailForwardValid = "valid" // the invoices whose verdict is valid
	MailForwardAll   = "all"   // every checked invoice, with its report
)

// ForwardSkipped is the forward state of a mail none of whose invoices
// was to be forwarded.
const ForwardSkipped = "skipped"

// States of a mail's reply (and of its forward).
const (
	ReplyNone    = "none"
	ReplyPending = "pending"
	ReplySent    = "sent"
	ReplyFailed  = "failed"
)

// OriginMail is the origin of a job made from a mail's attachment.
const OriginMail = "mail"

// MailAccount is a row of mail_accounts: a tenant's e-mail ingestion.
// The secrets (Secret, ClientSecret, SMTPSecret) are stored as given:
// the mail package seals them.
type MailAccount struct {
	TenantID     int64
	TenantSlug   string
	Enabled      bool
	Host         string
	Port         int
	Security     string
	Username     string
	Auth         string
	Secret       string
	TokenURL     string
	ClientID     string
	ClientSecret string
	Folder       string
	DoneFolder   string
	Interval     time.Duration
	Reply        string
	ReplyAddress string
	SMTPHost     string
	SMTPPort     int
	SMTPSecurity string
	SMTPUsername string
	SMTPSecret   string
	SMTPFrom     string
	NextPollAt   time.Time
	LastPollAt   *time.Time
	LastError    string
	UpdatedAt    time.Time
	// OAuthProvider is the provider of the configuration (mail.oauth)
	// the mailbox was connected with in the panel: its client and token
	// URL are used, not TokenURL, ClientID and ClientSecret. "" for a
	// mailbox set up by hand.
	OAuthProvider string
	// Forward is what of a mail's invoices goes to ForwardAddress:
	// MailForwardNone, MailForwardValid or MailForwardAll.
	Forward        string
	ForwardAddress string
}

const mailCols = `m.tenant_id, t.slug, m.enabled, m.host, m.port, m.security, m.username, m.auth, m.secret, m.token_url,
	m.client_id, m.client_secret, m.folder, m.done_folder, m.interval_s, m.reply, m.reply_address, m.smtp_host,
	m.smtp_port, m.smtp_security, m.smtp_username, m.smtp_secret, m.smtp_from, m.next_poll_at, m.last_poll_at,
	m.last_error, m.updated_at, m.oauth_provider, m.forward, m.forward_address FROM mail_accounts m JOIN tenants t ON t.id = m.tenant_id `

func scanMail(row interface{ Scan(...any) error }) (*MailAccount, error) {
	var a MailAccount
	var interval, next, updated int64
	var last sql.NullInt64
	err := row.Scan(&a.TenantID, &a.TenantSlug, &a.Enabled, &a.Host, &a.Port, &a.Security, &a.Username, &a.Auth, &a.Secret,
		&a.TokenURL, &a.ClientID, &a.ClientSecret, &a.Folder, &a.DoneFolder, &interval, &a.Reply, &a.ReplyAddress,
		&a.SMTPHost, &a.SMTPPort, &a.SMTPSecurity, &a.SMTPUsername, &a.SMTPSecret, &a.SMTPFrom, &next, &last,
		&a.LastError, &updated, &a.OAuthProvider, &a.Forward, &a.ForwardAddress)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	a.Interval = time.Duration(interval) * time.Second
	a.NextPollAt, a.UpdatedAt = time.Unix(next, 0).UTC(), time.Unix(updated, 0).UTC()
	a.LastPollAt = nullTime(last)
	return &a, nil
}

// MailAccount returns the tenant's mail account; ErrNotFound if it has
// none.
func (d *DB) MailAccount(ctx context.Context, tenantID int64) (*MailAccount, error) {
	return scanMail(d.sql.QueryRowContext(ctx, `SELECT `+mailCols+`WHERE m.tenant_id = ?`, tenantID))
}

// SetMailAccount creates or replaces the tenant's mail account (all but
// the state of its polls). The next poll is due at once.
func (d *DB) SetMailAccount(ctx context.Context, a *MailAccount) error {
	if a.Forward == "" {
		a.Forward = MailForwardNone
	}
	_, err := d.sql.ExecContext(ctx, `INSERT INTO mail_accounts (tenant_id, enabled, host, port, security, username, auth,
	secret, token_url, client_id, client_secret, folder, done_folder, interval_s, reply, reply_address, smtp_host, smtp_port,
	smtp_security, smtp_username, smtp_secret, smtp_from, next_poll_at, last_error, updated_at, oauth_provider, forward,
	forward_address)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, '', ?, ?, ?, ?)
	ON CONFLICT (tenant_id) DO UPDATE SET enabled = excluded.enabled, host = excluded.host, port = excluded.port,
	security = excluded.security, username = excluded.username, auth = excluded.auth, secret = excluded.secret,
	token_url = excluded.token_url, client_id = excluded.client_id, client_secret = excluded.client_secret,
	folder = excluded.folder, done_folder = excluded.done_folder, interval_s = excluded.interval_s, reply = excluded.reply,
	reply_address = excluded.reply_address, smtp_host = excluded.smtp_host, smtp_port = excluded.smtp_port,
	smtp_security = excluded.smtp_security, smtp_username = excluded.smtp_username, smtp_secret = excluded.smtp_secret,
	smtp_from = excluded.smtp_from, next_poll_at = 0, last_error = '', updated_at = excluded.updated_at,
	oauth_provider = excluded.oauth_provider, forward = excluded.forward, forward_address = excluded.forward_address`,
		a.TenantID, a.Enabled, a.Host, a.Port, a.Security, a.Username, a.Auth, a.Secret, a.TokenURL, a.ClientID,
		a.ClientSecret, a.Folder, a.DoneFolder, int64(a.Interval/time.Second), a.Reply, a.ReplyAddress, a.SMTPHost,
		a.SMTPPort, a.SMTPSecurity, a.SMTPUsername, a.SMTPSecret, a.SMTPFrom, d.now(), a.OAuthProvider, a.Forward, a.ForwardAddress)
	return err
}

// ReplaceMailSecret replaces the tenant's stored mailbox secret old by
// secret (a refresh token the provider rotated) and reports whether it
// did: not if the account's secret changed meanwhile (saved again in the
// panel), which is kept.
func (d *DB) ReplaceMailSecret(ctx context.Context, tenantID int64, old, secret string) (bool, error) {
	res, err := d.sql.ExecContext(ctx, `UPDATE mail_accounts SET secret = ? WHERE tenant_id = ? AND secret = ?`, secret, tenantID, old)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// DueMailAccounts returns the enabled accounts whose next poll is due,
// of enabled tenants.
func (d *DB) DueMailAccounts(ctx context.Context) ([]*MailAccount, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+mailCols+`WHERE m.enabled = ? AND t.enabled = ? AND m.next_poll_at <= ?
		ORDER BY m.next_poll_at, m.tenant_id`, true, true, d.now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var as []*MailAccount
	for rows.Next() {
		a, err := scanMail(rows)
		if err != nil {
			return nil, err
		}
		as = append(as, a)
	}
	return as, rows.Err()
}

// MailPolled records a poll of the tenant's account: its error ("" if it
// went well) and when the next one is due.
func (d *DB) MailPolled(ctx context.Context, tenantID int64, errText string, next time.Time) error {
	_, err := d.sql.ExecContext(ctx, `UPDATE mail_accounts SET last_poll_at = ?, last_error = ?, next_poll_at = ? WHERE tenant_id = ?`,
		d.now(), errText, next.Unix(), tenantID)
	return err
}

// MailMessage is a row of mail_messages: a mail taken from a mailbox.
type MailMessage struct {
	ID            int64
	TenantID      int64
	Key           string
	Sender        string
	Subject       string
	Jobs          []string
	Skipped       []string
	ReplyTo       string
	ReplyState    string
	ReplyAttempts int
	ReplyError    string
	CreatedAt     time.Time
	ExpiresAt     time.Time
	RepliedAt     *time.Time
	// ForwardTo is where the mail's invoices are forwarded ("" for
	// nowhere), ForwardMode what of them (MailForward*); ForwardState is
	// none, pending, sent, failed or skipped (nothing to forward), and
	// Forwarded the number of invoices forwarded.
	ForwardTo       string
	ForwardMode     string
	ForwardState    string
	ForwardAttempts int
	ForwardError    string
	Forwarded       int
}

const mailMsgCols = `id, tenant_id, message_key, sender, subject, jobs, skipped, reply_to, reply_state, reply_attempts,
	reply_error, created_at, expires_at, replied_at, forward_to, forward_mode, forward_state, forward_attempts,
	forward_error, forwarded FROM mail_messages `

func scanMailMessage(row interface{ Scan(...any) error }) (*MailMessage, error) {
	var m MailMessage
	var jobs, skipped string
	var created, expires int64
	var replied sql.NullInt64
	err := row.Scan(&m.ID, &m.TenantID, &m.Key, &m.Sender, &m.Subject, &jobs, &skipped, &m.ReplyTo, &m.ReplyState,
		&m.ReplyAttempts, &m.ReplyError, &created, &expires, &replied, &m.ForwardTo, &m.ForwardMode, &m.ForwardState,
		&m.ForwardAttempts, &m.ForwardError, &m.Forwarded)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m.Jobs, m.Skipped = splitList(jobs, ","), splitList(skipped, "\n")
	m.CreatedAt, m.ExpiresAt = time.Unix(created, 0).UTC(), time.Unix(expires, 0).UTC()
	m.RepliedAt = nullTime(replied)
	return &m, nil
}

func splitList(s, sep string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, sep)
}

// HasMailMessage reports whether the tenant took the mail of key before.
func (d *DB) HasMailMessage(ctx context.Context, tenantID int64, key string) (bool, error) {
	var n int
	err := d.sql.QueryRowContext(ctx, `SELECT COUNT(*) FROM mail_messages WHERE tenant_id = ? AND message_key = ?`, tenantID, key).Scan(&n)
	return n > 0, err
}

// CreateMailMessage records a mail taken from a mailbox; ErrConflict if
// the tenant took it before. ReplyState is pending if ReplyTo is set,
// ForwardState if ForwardTo is.
func (d *DB) CreateMailMessage(ctx context.Context, m *MailMessage) error {
	m.ReplyState = ReplyNone
	if m.ReplyTo != "" {
		m.ReplyState = ReplyPending
	}
	m.ForwardState = ReplyNone
	if m.ForwardTo != "" {
		m.ForwardState = ReplyPending
	} else {
		m.ForwardMode = MailForwardNone
	}
	now := d.now()
	m.CreatedAt = time.Unix(now, 0).UTC()
	var id int64
	err := d.sql.QueryRowContext(ctx, `INSERT INTO mail_messages (tenant_id, message_key, sender, subject, jobs, skipped,
		reply_to, reply_state, created_at, expires_at, forward_to, forward_mode, forward_state)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		m.TenantID, m.Key, m.Sender, m.Subject, strings.Join(m.Jobs, ","), strings.Join(m.Skipped, "\n"), m.ReplyTo,
		m.ReplyState, now, m.ExpiresAt.Unix(), m.ForwardTo, m.ForwardMode, m.ForwardState).Scan(&id)
	if isUnique(err) {
		return ErrConflict
	}
	m.ID = id
	return err
}

// MailMessages returns the tenant's latest mails, newest first.
func (d *DB) MailMessages(ctx context.Context, tenantID int64, limit int) ([]*MailMessage, error) {
	return d.mailMessages(ctx, `WHERE tenant_id = ? ORDER BY created_at DESC, id DESC LIMIT ?`, tenantID, limit)
}

// PendingReplies returns the mails whose reply is pending, oldest first.
func (d *DB) PendingReplies(ctx context.Context, limit int) ([]*MailMessage, error) {
	return d.mailMessages(ctx, `WHERE reply_state = ? ORDER BY id LIMIT ?`, ReplyPending, limit)
}

// PendingForwards returns the mails whose forward is pending, oldest
// first.
func (d *DB) PendingForwards(ctx context.Context, limit int) ([]*MailMessage, error) {
	return d.mailMessages(ctx, `WHERE forward_state = ? ORDER BY id LIMIT ?`, ReplyPending, limit)
}

// MailForwardedTo records an attempt at forwarding a mail's invoices:
// state is sent (n invoices), skipped (none was to go), failed or (to try
// again) pending.
func (d *DB) MailForwardedTo(ctx context.Context, id int64, state string, n int, errText string) error {
	_, err := d.sql.ExecContext(ctx, `UPDATE mail_messages SET forward_state = ?, forward_error = ?, forwarded = ?,
		forward_attempts = forward_attempts + 1 WHERE id = ?`, state, errText, n, id)
	return err
}

func (d *DB) mailMessages(ctx context.Context, where string, args ...any) ([]*MailMessage, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT `+mailMsgCols+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ms []*MailMessage
	for rows.Next() {
		m, err := scanMailMessage(rows)
		if err != nil {
			return nil, err
		}
		ms = append(ms, m)
	}
	return ms, rows.Err()
}

// MailReplied records an attempt at a mail's reply: state is sent,
// failed or (to try again) pending.
func (d *DB) MailReplied(ctx context.Context, id int64, state, errText string) error {
	var replied any
	if state == ReplySent {
		replied = d.now()
	}
	_, err := d.sql.ExecContext(ctx, `UPDATE mail_messages SET reply_state = ?, reply_error = ?,
		reply_attempts = reply_attempts + 1, replied_at = ? WHERE id = ?`, state, errText, replied, id)
	return err
}

// DeleteExpiredMailMessages removes the mails past their expiry (their
// jobs are gone by then) and returns how many.
func (d *DB) DeleteExpiredMailMessages(ctx context.Context) (int64, error) {
	res, err := d.sql.ExecContext(ctx, `DELETE FROM mail_messages WHERE expires_at < ?`, d.now())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
