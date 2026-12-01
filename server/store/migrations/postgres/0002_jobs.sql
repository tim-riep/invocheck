-- PostgreSQL version of ../0002_jobs.sql (same version number).
-- Jobs: every check (sync, poll, callback) with its state and the summary
-- of its report. The input and the reports are files in the buffer
-- directory, data_dir/buffer/{tenant slug}/{job id}/.

CREATE TABLE jobs (
	id           TEXT    PRIMARY KEY,
	tenant_id    BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	mode         TEXT    NOT NULL CHECK (mode IN ('sync', 'poll', 'callback')),
	state        TEXT    NOT NULL CHECK (state IN ('queued', 'running', 'done', 'failed', 'expired')),
	language     TEXT    NOT NULL DEFAULT '',
	html         BIGINT NOT NULL DEFAULT 0,
	input_size   BIGINT NOT NULL DEFAULT 0,
	input_name   TEXT    NOT NULL DEFAULT '',
	attempts     BIGINT NOT NULL DEFAULT 0,
	created_at   BIGINT NOT NULL,
	started_at   BIGINT,
	finished_at  BIGINT,
	expires_at   BIGINT NOT NULL,
	verdict      TEXT    NOT NULL DEFAULT '',
	valid        BIGINT,
	format       TEXT    NOT NULL DEFAULT '',
	en16931      TEXT    NOT NULL DEFAULT '',
	cius         TEXT    NOT NULL DEFAULT '',
	duration_ms  BIGINT,
	error        TEXT    NOT NULL DEFAULT '',
	callback_url TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX jobs_tenant_created ON jobs (tenant_id, created_at DESC, id DESC);
CREATE INDEX jobs_state_expires ON jobs (state, expires_at);
