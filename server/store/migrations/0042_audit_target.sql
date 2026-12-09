-- The history of a check reads the audit events whose target is the
-- check's id.
CREATE INDEX audit_log_target ON audit_log (tenant_id, target, id);
