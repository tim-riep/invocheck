-- The history of a callback delivery: one row per attempt (when, the HTTP
-- status or none, the error, how long it took), the newest 50 of a
-- delivery kept; deleted with the delivery (and so with its job or batch).
CREATE TABLE callback_attempts (
	id          INTEGER PRIMARY KEY,
	delivery_id INTEGER NOT NULL REFERENCES callback_deliveries(id) ON DELETE CASCADE,
	tenant_id   INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	attempt     INTEGER NOT NULL,
	attempted_at INTEGER NOT NULL,
	status      INTEGER NOT NULL DEFAULT 0,
	error       TEXT    NOT NULL DEFAULT '',
	duration_ms INTEGER NOT NULL DEFAULT 0,
	state       TEXT    NOT NULL
);
CREATE INDEX callback_attempts_delivery ON callback_attempts (delivery_id, id);
