-- PostgreSQL version of ../0011_encryption.sql (same version number).
-- Encryption at rest of the archive: the data keys of each tenant,
-- wrapped by a master key of the configuration (master_id), and whether
-- an archive's objects are sealed.

CREATE TABLE data_keys (
	id         TEXT    PRIMARY KEY,
	tenant_id  BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	master_id  TEXT    NOT NULL,
	wrapped    BYTEA    NOT NULL,
	created_at BIGINT NOT NULL,
	-- SQLite's implicit rowid, which the queries use as the insertion order.
	rowid      BIGINT GENERATED ALWAYS AS IDENTITY
);
CREATE INDEX data_keys_tenant ON data_keys (tenant_id, created_at DESC);

ALTER TABLE archives ADD COLUMN encrypted BIGINT NOT NULL DEFAULT 0;
