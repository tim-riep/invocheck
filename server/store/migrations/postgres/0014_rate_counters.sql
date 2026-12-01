-- PostgreSQL version of ../0014_rate_counters.sql (same version number).
-- Rate limits shared by several gateways (HA milestone H4): requests
-- counted per key (a tenant, an API key, a login address) in fixed
-- windows; win is the Unix second the window starts.

CREATE TABLE rate_counters (
	key TEXT    NOT NULL,
	win BIGINT NOT NULL,
	n   BIGINT NOT NULL,
	PRIMARY KEY (key, win)
);
CREATE INDEX rate_counters_win ON rate_counters (win);
