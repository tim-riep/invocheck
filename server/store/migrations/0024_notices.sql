-- E-mail notifications of a tenant: the events (a callback failed for
-- good, an API key about to expire, the mailbox failing, the daily quota
-- used up) already notified, so each is sent once. A notice whose event
-- is over (the key expired, the mailbox works again) is removed.
CREATE TABLE notices (
	tenant_id  INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	notice_key TEXT    NOT NULL,
	created_at INTEGER NOT NULL,
	PRIMARY KEY (tenant_id, notice_key)
);
