-- Comments of the tenant's users (and API keys) on a check, such as
-- "asked the supplier for a corrected invoice": kept with the check,
-- shown in its history. n numbers the comments of a check in order.
CREATE TABLE job_comments (
	id         TEXT    PRIMARY KEY,
	tenant_id  INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	job_id     TEXT    NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
	n          INTEGER NOT NULL,
	author     TEXT    NOT NULL DEFAULT '',
	at         INTEGER NOT NULL,
	body       TEXT    NOT NULL
);
CREATE UNIQUE INDEX job_comments_job ON job_comments (tenant_id, job_id, n);
CREATE INDEX job_comments_tenant ON job_comments (tenant_id, at);
