-- PostgreSQL version of ../0015_job_turns.sql (same version number).
-- The round robin of the job queue in the database (HA milestone H2):
-- turn is when a job entered the queue (its creation, or its requeue) and,
-- once claimed, when it was claimed, in Unix nanoseconds. The claim takes
-- the tenant whose turn came longest ago: the later of its last claim and
-- its oldest queued job. For a queued job, lease_until is the time before
-- which it may not be claimed (a job waiting for a healthy worker).

ALTER TABLE jobs ADD COLUMN turn BIGINT NOT NULL DEFAULT 0;
CREATE INDEX jobs_tenant_turn ON jobs (tenant_id, state, turn);
