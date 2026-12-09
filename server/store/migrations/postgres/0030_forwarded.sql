-- The invoices the e-mail ingestion forwarded: the SHA-256 of the file
-- of each check whose invoice went out. A file forwarded before is not
-- forwarded again in the mode "valid" (only the same bytes, and only
-- once they were really sent: a corrected invoice under the same number,
-- or one received while forwarding was off or failed, still goes).
ALTER TABLE jobs ADD COLUMN forwarded_hash TEXT NOT NULL DEFAULT '';
CREATE INDEX jobs_forwarded ON jobs (tenant_id, forwarded_hash) WHERE forwarded_hash <> '';
