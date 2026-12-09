-- The tenant's sellers page groups its checked invoices by seller, with
-- the rules their invoices broke most (fatal_rules: the distinct rules of
-- a job's fatal findings, separated by spaces).
ALTER TABLE jobs ADD COLUMN fatal_rules TEXT NOT NULL DEFAULT '';
CREATE INDEX jobs_tenant_seller ON jobs (tenant_id, inv_seller);
