-- The tenant's list of its callback deliveries (panel), newest first.
CREATE INDEX callback_deliveries_tenant ON callback_deliveries (tenant_id, state, id);
