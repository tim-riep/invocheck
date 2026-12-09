package store

import (
	"context"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// AuditEvent is a row of the audit log.
type AuditEvent struct {
	ID int64
	At time.Time
	// TenantID is the tenant the event belongs to, Platform for the
	// platform's own (the admin panel, a deleted tenant).
	TenantID int64
	// TenantSlug is the slug of the tenant (filled by the queries, ""
	// for the platform).
	TenantSlug string
	// Actor is who did it: a user's email, "cli" for the command line,
	// "system", or for a failed login the email that was tried.
	Actor string
	// Action is a dotted name such as "login.failed" or "apikey.create".
	Action string
	// Target is what it was done to (a user's email, a key's name, a
	// tenant's slug), Detail more about it; IP is the client's address.
	Target, Detail, IP string
	// ByAdmin marks a platform administrator's entry in a tenant's log;
	// the tenant's owners do not see its IP (WithoutAdminIPs).
	ByAdmin bool
}

// WithoutAdminIPs blanks the addresses of the administrators' entries,
// for the tenant's own view of its log (its panel, its export): the
// owners see what an administrator changed and who, not from where.
func WithoutAdminIPs(es []*AuditEvent) {
	for _, e := range es {
		if e.ByAdmin {
			e.IP = ""
		}
	}
}

// Audit actions.
const (
	AuditLogin             = "login"
	AuditLoginFailed       = "login.failed"
	AuditLogout            = "logout"
	AuditAPIKeyCreate      = "apikey.create"
	AuditAPIKeyRevoke      = "apikey.revoke"
	AuditUserCreate        = "user.create"
	AuditUserChange        = "user.change"
	AuditTenantCreate      = "tenant.create"
	AuditTenantChange      = "tenant.change"
	AuditTenantExport      = "tenant.export"
	AuditTenantDelete      = "tenant.delete"
	AuditOIDCChange        = "oidc.change"
	AuditMailChange        = "mail.change"
	AuditRetention         = "retention.change"
	AuditSettings          = "settings.change"
	AuditCallbackSecret    = "callback.secret"
	AuditCallbackRedeliver = "callback.redeliver"
	AuditCallbackTest      = "callback.test"
	AuditShareCreate       = "share.create"
	AuditShareRevoke       = "share.revoke"
	AuditSubmitLinkCreate  = "submit_link.create"
	AuditSubmitLinkDelete  = "submit_link.delete"
	AuditSubmitLinkForward = "submit_link.forward"
	AuditReportMail        = "report.mail"
	AuditSellerContact     = "seller_contact.set"
	AuditSellerContactDel  = "seller_contact.delete"
	AuditSellerContactImp  = "seller_contact.import"
	AuditDomainChange      = "domain.change"
	AuditJobDelete         = "job.delete"
	AuditJobHandled        = "job.handled"
	AuditJobReopen         = "job.reopen"
	AuditJobAssign         = "job.assign"
	AuditJobUnassign       = "job.unassign"
	AuditJobComment        = "job.comment"
	AuditJobCommentDelete  = "job.comment_delete"
	AuditBackup            = "db.backup"
	AuditReconcile         = "retention.reconcile"
	AuditEncrypt           = "retention.encrypt"
	AuditKeysRotate        = "keys.rotate"
)

// field bounds a text of an event, so a client cannot fill the log with
// long values (say, a long email in a failed login), and replaces its
// control characters by "?": the address of a failed login is the
// client's, and `audit list` prints it to the operator's terminal, where
// an escape sequence would act and a tab or line break would shift the
// columns.
func field(s string, n int) string {
	s = strings.ToValidUTF8(s, "?")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s + "…"
}

// AddAudit records e; At is now, ID is set.
func (d *DB) AddAudit(ctx context.Context, e *AuditEvent) error {
	e.At = time.Unix(d.now(), 0).UTC()
	return d.sql.QueryRowContext(ctx, `INSERT INTO audit_log (at, tenant_id, actor, action, target, detail, ip, by_admin) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id`,
		e.At.Unix(), tenantArg(e.TenantID), field(e.Actor, 200), field(e.Action, 50), field(e.Target, 200), field(e.Detail, 500), field(e.IP, 64), e.ByAdmin).Scan(&e.ID)
}

// AuditFilter selects events of the audit log, newest first.
type AuditFilter struct {
	// Tenant is the tenant's events only; AllTenants all events (the
	// platform's and every tenant's) and Tenant is then ignored.
	Tenant     int64
	AllTenants bool
	// Action, if set, is the action or its prefix before a dot ("login"
	// is login, login.failed and login.blocked).
	Action string
	// Before is the id to page from (0: the newest).
	Before int64
	Limit  int
}

// AuditEvents returns the events of f, newest first.
func (d *DB) AuditEvents(ctx context.Context, f AuditFilter) ([]*AuditEvent, error) {
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 100
	}
	if !Storable(f.Action) { // no event has it; PostgreSQL would refuse it
		return nil, nil
	}
	var where []string
	var args []any
	if !f.AllTenants {
		if f.Tenant == Platform {
			where = append(where, "a.tenant_id IS NULL")
		} else {
			where = append(where, "a.tenant_id = ?")
			args = append(args, f.Tenant)
		}
	}
	if f.Action != "" {
		where = append(where, "(a.action = ? OR a.action LIKE ? ESCAPE '\\')")
		args = append(args, f.Action, likeEscape(f.Action)+".%")
	}
	if f.Before > 0 {
		where = append(where, "a.id < ?")
		args = append(args, f.Before)
	}
	q := `SELECT a.id, a.at, coalesce(a.tenant_id, 0), coalesce(t.slug, ''), a.actor, a.action, a.target, a.detail, a.ip, a.by_admin
		FROM audit_log a LEFT JOIN tenants t ON t.id = a.tenant_id`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY a.id DESC LIMIT ?"
	args = append(args, f.Limit)
	rows, err := d.sql.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var es []*AuditEvent
	for rows.Next() {
		var e AuditEvent
		var at int64
		if err := rows.Scan(&e.ID, &at, &e.TenantID, &e.TenantSlug, &e.Actor, &e.Action, &e.Target, &e.Detail, &e.IP, &e.ByAdmin); err != nil {
			return nil, err
		}
		e.At = time.Unix(at, 0).UTC()
		es = append(es, &e)
	}
	return es, rows.Err()
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// PurgeAudit removes the events older than cutoff.
func (d *DB) PurgeAudit(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := d.sql.ExecContext(ctx, `DELETE FROM audit_log WHERE at < ?`, cutoff.Unix())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
