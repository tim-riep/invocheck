-- PostgreSQL version of ../0018_batch_callbacks.sql (same version number).
-- A batch with a callback URL gets one delivery once its last file has
-- ended: a row of callback_deliveries with batch_id instead of job_id.

ALTER TABLE callback_deliveries ALTER COLUMN job_id DROP NOT NULL;
ALTER TABLE callback_deliveries ADD COLUMN batch_id TEXT UNIQUE REFERENCES batches(id) ON DELETE CASCADE;
ALTER TABLE callback_deliveries ADD CONSTRAINT callback_deliveries_one CHECK ((job_id IS NULL) <> (batch_id IS NULL));
