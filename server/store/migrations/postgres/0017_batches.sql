-- PostgreSQL version of ../0017_batches.sql (same version number).
-- Batches: many invoices uploaded at once (a ZIP or a multipart form).
-- Each file is a job of its own (mode poll) with the batch's id and its
-- place in the batch, so the files share the fair queue, the limits and
-- the statistics of single jobs; the batch row holds what the upload
-- adds: its name, the files that were skipped and its callback URL.
-- count_key is the hash of a finished job's document key (as counted by
-- the measurements), empty if the document is not countable: the batch
-- summary tells duplicates from it.

CREATE TABLE batches (
	id           TEXT    PRIMARY KEY,
	tenant_id    BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	input_name   TEXT    NOT NULL DEFAULT '',
	files        BIGINT NOT NULL DEFAULT 0,
	skipped      TEXT    NOT NULL DEFAULT '',
	language     TEXT    NOT NULL DEFAULT '',
	html         BIGINT NOT NULL DEFAULT 0,
	callback_url TEXT    NOT NULL DEFAULT '',
	created_at   BIGINT NOT NULL,
	expires_at   BIGINT NOT NULL,
	ended_at     BIGINT
);
CREATE INDEX batches_tenant_created ON batches (tenant_id, created_at DESC, id DESC);

ALTER TABLE jobs ADD COLUMN batch_id TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN batch_pos BIGINT NOT NULL DEFAULT 0;
ALTER TABLE jobs ADD COLUMN count_key TEXT NOT NULL DEFAULT '';
CREATE INDEX jobs_batch ON jobs (batch_id, batch_pos) WHERE batch_id <> '';
