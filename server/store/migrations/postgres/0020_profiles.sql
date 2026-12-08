-- PostgreSQL version of ../0020_profiles.sql (same version number).
-- Tenant rule profiles: how a tenant's invoices are judged. cius is the
-- specification identifier (BT-24) of a CIUS to check when the invoice
-- names none, or always with force_cius; severities a JSON object of rule
-- to severity ("fatal", "warning", "info"); rules the source of the
-- tenant's own rules (XSLT reporting SVRL, or ISO Schematron), checked on
-- the BillingDocument. Changes are recorded in the audit log.

CREATE TABLE tenant_profiles (
	tenant_id   BIGINT  PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
	cius        TEXT    NOT NULL DEFAULT '',
	force_cius  BIGINT  NOT NULL DEFAULT 0,
	severities  TEXT    NOT NULL DEFAULT '{}',
	rules_name  TEXT    NOT NULL DEFAULT '',
	rules       TEXT    NOT NULL DEFAULT '',
	updated_at  BIGINT  NOT NULL,
	updated_by  TEXT    NOT NULL DEFAULT ''
);
