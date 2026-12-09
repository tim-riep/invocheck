-- Repeated invoices: a check whose invoice (by its counting key, seller
-- identifier and invoice number) the tenant had checked before is a
-- repeat of the first such check. The key's checks are found by this
-- index, in the order they came.
CREATE INDEX jobs_tenant_key ON jobs (tenant_id, count_key, created_at, id) WHERE count_key <> '';
