-- Assigned checks: a user of the tenant (or an API key) gives a check to
-- a user of the tenant to deal with. assignee_id is 0 for a check that
-- is nobody's, else the user's id; assigned_by names who assigned it.
ALTER TABLE jobs ADD COLUMN assignee_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE jobs ADD COLUMN assigned_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE jobs ADD COLUMN assigned_by TEXT NOT NULL DEFAULT '';
CREATE INDEX jobs_tenant_assignee ON jobs (tenant_id, assignee_id) WHERE assignee_id <> 0;
