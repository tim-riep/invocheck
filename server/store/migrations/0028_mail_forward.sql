-- Forwarding of a tenant's mailed invoices: to an address of its own
-- (the accounts payable system's inbox, say), the valid ones only or all
-- that were checked. Each mail records where it goes and how it went.
ALTER TABLE mail_accounts ADD COLUMN forward TEXT NOT NULL DEFAULT 'none' CHECK (forward IN ('none', 'valid', 'all'));
ALTER TABLE mail_accounts ADD COLUMN forward_address TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_messages ADD COLUMN forward_to TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_messages ADD COLUMN forward_mode TEXT NOT NULL DEFAULT 'none';
ALTER TABLE mail_messages ADD COLUMN forward_state TEXT NOT NULL DEFAULT 'none'
	CHECK (forward_state IN ('none', 'pending', 'sent', 'failed', 'skipped'));
ALTER TABLE mail_messages ADD COLUMN forward_attempts INTEGER NOT NULL DEFAULT 0;
ALTER TABLE mail_messages ADD COLUMN forward_error TEXT NOT NULL DEFAULT '';
ALTER TABLE mail_messages ADD COLUMN forwarded INTEGER NOT NULL DEFAULT 0;
CREATE INDEX mail_messages_forward ON mail_messages (forward_state, tenant_id);
