-- PostgreSQL version of ../0010_audit_admin.sql (same version number).
-- An entry of the audit log made by a platform administrator in a
-- tenant's log: the tenant's owners see the change and who made it, not
-- the administrator's address.

ALTER TABLE audit_log ADD COLUMN by_admin BIGINT NOT NULL DEFAULT 0;
