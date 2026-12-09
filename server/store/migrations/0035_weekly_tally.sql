-- What the weekly summary mail tells a tenant of its jobs: the done and
-- failed jobs of an ISO week (such as 2026-W49) counted by verdict, by
-- channel, by seller and by broken rule, added up as each job finishes,
-- so the counts outlive the jobs (and their invoice facts) in the buffer.
-- problems counts the invalid or rejected ones. Weeks older than eight
-- are purged.
CREATE TABLE weekly_tally (
	tenant_id INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	week      TEXT NOT NULL,
	kind      TEXT NOT NULL,
	name      TEXT NOT NULL,
	checks    INTEGER NOT NULL,
	problems  INTEGER NOT NULL,
	PRIMARY KEY (tenant_id, week, kind, name)
);
CREATE INDEX weekly_tally_week ON weekly_tally (week);
