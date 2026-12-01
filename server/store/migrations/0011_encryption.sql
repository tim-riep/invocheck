-- Encryption at rest of the archive: the data keys of each tenant,
-- wrapped by a master key of the configuration (master_id), and whether
-- an archive's objects are sealed.

CREATE TABLE data_keys (
	id         TEXT    PRIMARY KEY,
	tenant_id  INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	master_id  TEXT    NOT NULL,
	wrapped    BLOB    NOT NULL,
	created_at INTEGER NOT NULL
);
CREATE INDEX data_keys_tenant ON data_keys (tenant_id, created_at DESC);

ALTER TABLE archives ADD COLUMN encrypted INTEGER NOT NULL DEFAULT 0;
