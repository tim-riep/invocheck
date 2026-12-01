-- PostgreSQL version of ../0005_oidc.sql (same version number).
-- The OIDC login of a tenant's panel, and the subject of the users that
-- logged in with it.

CREATE TABLE oidc_configs (
	tenant_id      BIGINT PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
	enabled        BIGINT NOT NULL DEFAULT 0,
	issuer         TEXT    NOT NULL DEFAULT '',
	client_id      TEXT    NOT NULL DEFAULT '',
	client_secret  TEXT    NOT NULL DEFAULT '',
	scopes         TEXT    NOT NULL DEFAULT '',
	email_claim    TEXT    NOT NULL DEFAULT '',
	name_claim     TEXT    NOT NULL DEFAULT '',
	groups_claim   TEXT    NOT NULL DEFAULT '',
	allowed_groups TEXT    NOT NULL DEFAULT '',
	auto_provision BIGINT NOT NULL DEFAULT 0,
	updated_at     BIGINT NOT NULL
);

CREATE UNIQUE INDEX users_tenant_oidc_subject ON users (tenant_id, oidc_subject) WHERE oidc_subject IS NOT NULL;
