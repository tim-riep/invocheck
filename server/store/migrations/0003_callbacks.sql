-- Callback deliveries: one row per callback job once it is done or failed.
-- The delivery loop sends the job to its callback URL until a 2xx answer
-- (delivered) or the end of the schedule (failed).

CREATE TABLE callback_deliveries (
	id          INTEGER PRIMARY KEY,
	tenant_id   INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	job_id      TEXT    NOT NULL UNIQUE REFERENCES jobs(id) ON DELETE CASCADE,
	state       TEXT    NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'delivered', 'failed')),
	attempts    INTEGER NOT NULL DEFAULT 0,
	next_at     INTEGER NOT NULL,
	last_at     INTEGER,
	last_status INTEGER,
	last_error  TEXT    NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL,
	done_at     INTEGER
);
CREATE INDEX callback_deliveries_due ON callback_deliveries (state, next_at);
