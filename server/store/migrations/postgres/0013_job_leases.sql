-- PostgreSQL version of ../0013_job_leases.sql (same version number).
-- The job queue in the database (HA milestone H2): a process that claims
-- a queued job holds it under a lease (lease_owner until lease_until,
-- Unix seconds), which it renews while the check runs; a job whose lease
-- ran out is queued again. 0 and '': no lease.

ALTER TABLE jobs ADD COLUMN lease_owner TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN lease_until BIGINT NOT NULL DEFAULT 0;
-- The claim takes the oldest queued job of the tenant started least
-- recently; the lease sweep looks for running jobs whose lease ran out.
CREATE INDEX jobs_queued ON jobs (state, created_at, id);
CREATE INDEX jobs_tenant_started ON jobs (tenant_id, started_at);
