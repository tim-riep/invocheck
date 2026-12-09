-- Automatic report mails: what became of the mail of an invalid check to
-- its supplier, sent by the sweep when the tenant's owners turned them
-- on (settings_json auto_mail). '' not handled yet, pending while being
-- sent, else the outcome (sent, failed, no_address, repeat, limit,
-- unreadable).
ALTER TABLE jobs ADD COLUMN auto_mail TEXT NOT NULL DEFAULT '';
