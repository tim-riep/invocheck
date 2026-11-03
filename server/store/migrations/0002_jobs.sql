-- Jobs: every check (sync, poll, callback) with its state and the summary
-- of its report. The input and the reports are files in the buffer
-- directory, data_dir/buffer/{tenant slug}/{job id}/.

CREATE TABLE jobs (
	id           TEXT    PRIMARY KEY,
	tenant_id    INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	mode         TEXT    NOT NULL CHECK (mode IN ('sync', 'poll', 'callback')),
	state        TEXT    NOT NULL CHECK (state IN ('queued', 'running', 'done', 'failed', 'expired')),
	language     TEXT    NOT NULL DEFAULT '',
	html         INTEGER NOT NULL DEFAULT 0,
	input_size   INTEGER NOT NULL DEFAULT 0,
	input_name   TEXT    NOT NULL DEFAULT '',
	attempts     INTEGER NOT NULL DEFAULT 0,
	created_at   INTEGER NOT NULL,
	started_at   INTEGER,
	finished_at  INTEGER,
	expires_at   INTEGER NOT NULL,
	verdict      TEXT    NOT NULL DEFAULT '',
	valid        INTEGER,
	format       TEXT    NOT NULL DEFAULT '',
	en16931      TEXT    NOT NULL DEFAULT '',
	cius         TEXT    NOT NULL DEFAULT '',
	duration_ms  INTEGER,
	error        TEXT    NOT NULL DEFAULT '',
	callback_url TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX jobs_tenant_created ON jobs (tenant_id, created_at DESC, id DESC);
CREATE INDEX jobs_state_expires ON jobs (state, expires_at);
