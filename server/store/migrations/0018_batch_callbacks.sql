-- A batch with a callback URL gets one delivery once its last file has
-- ended: a row of callback_deliveries with batch_id instead of job_id.
-- SQLite cannot drop the NOT NULL of job_id, so the table is made anew.

CREATE TABLE callback_deliveries_new (
	id          INTEGER PRIMARY KEY,
	tenant_id   INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	job_id      TEXT    UNIQUE REFERENCES jobs(id) ON DELETE CASCADE,
	batch_id    TEXT    UNIQUE REFERENCES batches(id) ON DELETE CASCADE,
	state       TEXT    NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'delivered', 'failed')),
	attempts    INTEGER NOT NULL DEFAULT 0,
	next_at     INTEGER NOT NULL,
	last_at     INTEGER,
	last_status INTEGER,
	last_error  TEXT    NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL,
	done_at     INTEGER,
	CHECK ((job_id IS NULL) <> (batch_id IS NULL))
);
INSERT INTO callback_deliveries_new (id, tenant_id, job_id, state, attempts, next_at, last_at, last_status, last_error, created_at, done_at)
	SELECT id, tenant_id, job_id, state, attempts, next_at, last_at, last_status, last_error, created_at, done_at FROM callback_deliveries;
DROP TABLE callback_deliveries;
ALTER TABLE callback_deliveries_new RENAME TO callback_deliveries;
CREATE INDEX callback_deliveries_due ON callback_deliveries (state, next_at);
