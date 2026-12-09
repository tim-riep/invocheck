-- Handled checks: a user of the tenant (or an API key) marks a finished
-- check as dealt with, such as an invalid invoice sent back to its
-- supplier, with an optional note. handled_at is 0 for an open check.
ALTER TABLE jobs ADD COLUMN handled_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE jobs ADD COLUMN handled_by TEXT NOT NULL DEFAULT '';
ALTER TABLE jobs ADD COLUMN handled_note TEXT NOT NULL DEFAULT '';
