-- PostgreSQL version of ../0016_check_slots.sql (same version number).
-- Checks at once per tenant across gateways (HA): each gateway keeps a
-- row per tenant with the number n of the tenant's checks it runs, held
-- until the Unix second until (renewed while the gateway lives), so a
-- dead gateway's slots run out. A tenant's checks running are the sum of
-- its live rows.

CREATE TABLE check_slots (
	tenant_id BIGINT NOT NULL,
	holder    TEXT   NOT NULL,
	n         BIGINT NOT NULL,
	until     BIGINT NOT NULL,
	PRIMARY KEY (tenant_id, holder)
);
