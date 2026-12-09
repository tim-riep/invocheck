-- Reports mailed to the supplier (or anyone) from a job's page: one row
-- per mail, kept with the job, to show what went where and to bound the
-- mails of a tenant per day and of a job.
CREATE TABLE report_mails (
	id         TEXT    PRIMARY KEY,
	tenant_id  INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	job_id     TEXT    NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
	recipient  TEXT    NOT NULL,
	sent_by    TEXT    NOT NULL DEFAULT '',
	sent_at    INTEGER NOT NULL,
	error      TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX report_mails_job ON report_mails (tenant_id, job_id);
CREATE INDEX report_mails_sent ON report_mails (tenant_id, sent_at);
