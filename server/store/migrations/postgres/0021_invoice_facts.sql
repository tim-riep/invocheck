-- PostgreSQL version of ../0021_invoice_facts.sql (same version number).
-- Invoice facts: what a finished job's BillingDocument says about the
-- invoice (number BT-1, issue date BT-2, type BT-3, currency BT-5, seller
-- BT-27, buyer BT-44, amount due BT-115), shown in the panel and the API
-- and searched by the tenant. inv_search is the lower-cased number, seller
-- and buyer the search matches. They are cleared when the job expires.

ALTER TABLE jobs ADD COLUMN inv_number TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN inv_date TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN inv_type TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN inv_currency TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN inv_seller TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN inv_buyer TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN inv_amount TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN inv_search TEXT NOT NULL DEFAULT '';
