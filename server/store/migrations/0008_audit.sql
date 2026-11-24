-- The audit log: actions in the panels and on the command line, and
-- security events (logins, failed logins). tenant_id is the tenant the
-- event belongs to, NULL for the platform (the admin panel, the command
-- line on the platform, the deletion of a tenant). A tenant's events go
-- with the tenant; the platform's entry of its deletion stays.

CREATE TABLE audit_log (
	id        INTEGER PRIMARY KEY,
	at        INTEGER NOT NULL,
	tenant_id INTEGER REFERENCES tenants(id) ON DELETE CASCADE,
	actor     TEXT    NOT NULL,
	action    TEXT    NOT NULL,
	target    TEXT    NOT NULL DEFAULT '',
	detail    TEXT    NOT NULL DEFAULT '',
	ip        TEXT    NOT NULL DEFAULT ''
);

CREATE INDEX audit_log_tenant ON audit_log (tenant_id, id);
CREATE INDEX audit_log_at ON audit_log (at);
