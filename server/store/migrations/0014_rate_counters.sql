-- Rate limits shared by several gateways (HA milestone H4): requests
-- counted per key (a tenant, an API key, a login address) in fixed
-- windows; win is the Unix second the window starts.

CREATE TABLE rate_counters (
	key TEXT    NOT NULL,
	win INTEGER NOT NULL,
	n   INTEGER NOT NULL,
	PRIMARY KEY (key, win)
);
CREATE INDEX rate_counters_win ON rate_counters (win);
