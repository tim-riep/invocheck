-- Forwarding of submissions: a submission link may name an address (the
-- tenant's accounts payable inbox) to which the valid invoices uploaded
-- through it are mailed. One row per forwarded check, delivered at once
-- and retried with backoff; the state is pending, sent, failed or
-- skipped (the same file was forwarded before).
ALTER TABLE submit_links ADD COLUMN forward_to TEXT NOT NULL DEFAULT '';
CREATE TABLE submit_forwards (
	job_id     TEXT    PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
	tenant_id  INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	link_id    TEXT    NOT NULL,
	link_name  TEXT    NOT NULL DEFAULT '',
	recipient  TEXT    NOT NULL,
	state      TEXT    NOT NULL,
	attempts   INTEGER NOT NULL DEFAULT 0,
	next_at    INTEGER NOT NULL,
	error      TEXT    NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	sent_at    INTEGER
);
CREATE INDEX submit_forwards_due ON submit_forwards (state, next_at);
