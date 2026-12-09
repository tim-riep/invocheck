-- Seller contacts: a tenant's own address of a seller (by the seller's
-- name in its invoices, BT-27, compared by name_key: trimmed, spaces
-- collapsed, lower case) for the report mails, and whether the automatic
-- report mails leave the seller out.
CREATE TABLE seller_contacts (
	id           TEXT    PRIMARY KEY,
	tenant_id    INTEGER NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
	name         TEXT    NOT NULL,
	name_key     TEXT    NOT NULL,
	email        TEXT    NOT NULL DEFAULT '',
	no_auto_mail INTEGER NOT NULL DEFAULT 0,
	updated_by   TEXT    NOT NULL DEFAULT '',
	updated_at   INTEGER NOT NULL
);
CREATE UNIQUE INDEX seller_contacts_key ON seller_contacts (tenant_id, name_key);
