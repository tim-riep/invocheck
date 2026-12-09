-- The user of the tenant responsible for a seller: its invalid and
-- rejected checks are assigned to that user when they end. 0 is nobody.
ALTER TABLE seller_contacts ADD COLUMN assignee_id INTEGER NOT NULL DEFAULT 0;
