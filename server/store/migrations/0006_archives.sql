-- Retention: the archived jobs of a tenant (the objects are in a storage
-- provider under key_prefix) and the storage a tenant uses.

CREATE TABLE archives (
	id          INTEGER PRIMARY KEY,
	tenant_id   INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	job_id      TEXT    NOT NULL,
	provider    TEXT    NOT NULL,
	key_prefix  TEXT    NOT NULL,
	files       TEXT    NOT NULL,
	objects     INTEGER NOT NULL,
	size_bytes  INTEGER NOT NULL,
	mode        TEXT    NOT NULL DEFAULT '',
	input_name  TEXT    NOT NULL DEFAULT '',
	verdict     TEXT    NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL,
	expires_at  INTEGER NOT NULL,
	UNIQUE (tenant_id, job_id)
);
CREATE INDEX archives_tenant_created ON archives (tenant_id, created_at DESC, id DESC);
CREATE INDEX archives_expires ON archives (expires_at);

CREATE TABLE usage (
	tenant_id  INTEGER PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
	bytes      INTEGER NOT NULL DEFAULT 0,
	objects    INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL
);
