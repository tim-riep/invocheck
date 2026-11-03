-- The e-mail domains of shared mode: a domain belongs to one tenant.

CREATE TABLE tenant_domains (
	domain     TEXT    PRIMARY KEY,
	tenant_id  INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	created_at INTEGER NOT NULL
);
CREATE INDEX tenant_domains_tenant ON tenant_domains (tenant_id);
