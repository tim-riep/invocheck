-- Share links of a job's HTML report: whoever has the link reads the
-- report without an account, until the link expires or is revoked. Only
-- the SHA-256 of the token is kept; the link is shown once.
CREATE TABLE report_shares (
	id             TEXT    PRIMARY KEY,
	tenant_id      INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	job_id         TEXT    NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
	token_hash     TEXT    NOT NULL UNIQUE,
	hint           TEXT    NOT NULL DEFAULT '',
	created_by     TEXT    NOT NULL DEFAULT '',
	created_at     INTEGER NOT NULL,
	expires_at     INTEGER NOT NULL,
	views          INTEGER NOT NULL DEFAULT 0,
	last_viewed_at INTEGER
);
CREATE INDEX report_shares_job ON report_shares (tenant_id, job_id);
CREATE INDEX report_shares_expires ON report_shares (expires_at);
