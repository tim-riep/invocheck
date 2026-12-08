-- The tenant's sellers page groups its checked invoices by seller.
CREATE INDEX jobs_tenant_seller ON jobs (tenant_id, inv_seller);
