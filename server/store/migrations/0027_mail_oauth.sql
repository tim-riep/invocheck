-- The OAuth2 provider of the configuration (mail.oauth) a tenant's mailbox
-- was connected with in the panel; '' for a mailbox set up by hand.
ALTER TABLE mail_accounts ADD COLUMN oauth_provider TEXT NOT NULL DEFAULT '';
