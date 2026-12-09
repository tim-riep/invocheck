-- Submission links: whoever has one (a supplier of the tenant) uploads
-- invoices to the tenant's checks without an account and sees each
-- report, until the link expires or is deleted. Only the SHA-256 of the
-- token is kept; the link is shown once.
CREATE TABLE submit_links (
	id             TEXT    PRIMARY KEY,
	tenant_id      INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	name           TEXT    NOT NULL,
	token_hash     TEXT    NOT NULL UNIQUE,
	hint           TEXT    NOT NULL DEFAULT '',
	created_by     TEXT    NOT NULL DEFAULT '',
	created_at     INTEGER NOT NULL,
	expires_at     INTEGER NOT NULL,
	uploads        INTEGER NOT NULL DEFAULT 0,
	last_upload_at INTEGER
);
CREATE INDEX submit_links_tenant ON submit_links (tenant_id, created_at);
