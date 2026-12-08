-- E-mail ingestion: a tenant's IMAP mailbox is polled, the invoices
-- attached to its mails are checked as jobs and the sender (or a fixed
-- address) is answered by SMTP. Secrets are stored sealed under the
-- tenant's data key when blob.encryption is on ("s:" prefix), else in the
-- clear ("p:" prefix), like the OIDC client secret.
-- jobs.origin is "mail" for the job of an attachment: such a job is a
-- poll job in the queue, but counted as the mode "mail" by the
-- measurements (the CHECK of jobs.mode cannot be changed in SQLite
-- without making the table anew).

CREATE TABLE mail_accounts (
	tenant_id      INTEGER PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
	enabled        INTEGER NOT NULL DEFAULT 0,
	host           TEXT    NOT NULL DEFAULT '',
	port           INTEGER NOT NULL DEFAULT 993,
	security       TEXT    NOT NULL DEFAULT 'tls',
	username       TEXT    NOT NULL DEFAULT '',
	auth           TEXT    NOT NULL DEFAULT 'password',
	secret         TEXT    NOT NULL DEFAULT '',
	token_url      TEXT    NOT NULL DEFAULT '',
	client_id      TEXT    NOT NULL DEFAULT '',
	client_secret  TEXT    NOT NULL DEFAULT '',
	folder         TEXT    NOT NULL DEFAULT 'INBOX',
	done_folder    TEXT    NOT NULL DEFAULT '',
	interval_s     INTEGER NOT NULL DEFAULT 300,
	reply          TEXT    NOT NULL DEFAULT 'none',
	reply_address  TEXT    NOT NULL DEFAULT '',
	smtp_host      TEXT    NOT NULL DEFAULT '',
	smtp_port      INTEGER NOT NULL DEFAULT 465,
	smtp_security  TEXT    NOT NULL DEFAULT 'tls',
	smtp_username  TEXT    NOT NULL DEFAULT '',
	smtp_secret    TEXT    NOT NULL DEFAULT '',
	smtp_from      TEXT    NOT NULL DEFAULT '',
	next_poll_at   INTEGER NOT NULL DEFAULT 0,
	last_poll_at   INTEGER,
	last_error     TEXT    NOT NULL DEFAULT '',
	updated_at     INTEGER NOT NULL
);
CREATE INDEX mail_accounts_due ON mail_accounts (enabled, next_poll_at);

CREATE TABLE mail_messages (
	id             INTEGER PRIMARY KEY,
	tenant_id      INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	message_key    TEXT    NOT NULL,
	sender         TEXT    NOT NULL DEFAULT '',
	subject        TEXT    NOT NULL DEFAULT '',
	jobs           TEXT    NOT NULL DEFAULT '',
	skipped        TEXT    NOT NULL DEFAULT '',
	reply_to       TEXT    NOT NULL DEFAULT '',
	reply_state    TEXT    NOT NULL DEFAULT 'none' CHECK (reply_state IN ('none', 'pending', 'sent', 'failed')),
	reply_attempts INTEGER NOT NULL DEFAULT 0,
	reply_error    TEXT    NOT NULL DEFAULT '',
	created_at     INTEGER NOT NULL,
	expires_at     INTEGER NOT NULL,
	replied_at     INTEGER,
	UNIQUE (tenant_id, message_key)
);
CREATE INDEX mail_messages_reply ON mail_messages (reply_state, tenant_id);
CREATE INDEX mail_messages_tenant ON mail_messages (tenant_id, created_at DESC);

ALTER TABLE jobs ADD COLUMN origin TEXT NOT NULL DEFAULT '';
