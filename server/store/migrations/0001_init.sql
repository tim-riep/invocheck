-- Tenants, users, sessions and API keys. Times are Unix seconds (UTC).

CREATE TABLE tenants (
	id             INTEGER PRIMARY KEY,
	slug           TEXT    NOT NULL UNIQUE,
	name           TEXT    NOT NULL,
	enabled        INTEGER NOT NULL DEFAULT 1,
	language       TEXT    NOT NULL DEFAULT 'de',
	key_prefix     TEXT    NOT NULL UNIQUE,
	retention_days INTEGER NOT NULL DEFAULT 0,
	blob_provider  TEXT    NOT NULL DEFAULT '',
	callback_secret TEXT   NOT NULL DEFAULT '',
	settings_json  TEXT    NOT NULL DEFAULT '{}',
	created_at     INTEGER NOT NULL
);

-- tenant_id NULL: a platform administrator.
CREATE TABLE users (
	id            INTEGER PRIMARY KEY,
	tenant_id     INTEGER REFERENCES tenants(id) ON DELETE CASCADE,
	email         TEXT    NOT NULL,
	password_hash TEXT    NOT NULL DEFAULT '',
	role          TEXT    NOT NULL CHECK (role IN ('owner', 'member', 'admin')),
	enabled       INTEGER NOT NULL DEFAULT 1,
	oidc_subject  TEXT,
	created_at    INTEGER NOT NULL,
	last_login_at INTEGER
);
CREATE UNIQUE INDEX users_tenant_email ON users (ifnull(tenant_id, 0), email);

CREATE TABLE sessions (
	id           TEXT    PRIMARY KEY,
	user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	tenant_id    INTEGER REFERENCES tenants(id) ON DELETE CASCADE,
	csrf_token   TEXT    NOT NULL,
	created_at   INTEGER NOT NULL,
	expires_at   INTEGER NOT NULL,
	last_seen_at INTEGER NOT NULL,
	ip           TEXT    NOT NULL DEFAULT '',
	user_agent   TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX sessions_expires ON sessions (expires_at);

CREATE TABLE api_keys (
	id           INTEGER PRIMARY KEY,
	tenant_id    INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	name         TEXT    NOT NULL,
	key_hash     TEXT    NOT NULL UNIQUE,
	hint         TEXT    NOT NULL,
	created_at   INTEGER NOT NULL,
	last_used_at INTEGER,
	expires_at   INTEGER,
	revoked_at   INTEGER
);
CREATE INDEX api_keys_tenant ON api_keys (tenant_id);
