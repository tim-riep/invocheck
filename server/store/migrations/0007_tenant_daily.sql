-- Tenant limits: the checks of each tenant per day (UTC), counted when a
-- check is accepted, for the daily quota and the usage in the panels.

CREATE TABLE tenant_daily (
	tenant_id INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	day       TEXT    NOT NULL,
	checks    INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (tenant_id, day)
);
