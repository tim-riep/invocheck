-- A user of a tenant who gets a mail of its open checks each weekday
-- morning (its own choice on the account page). 0 is off.
ALTER TABLE users ADD COLUMN reminder INTEGER NOT NULL DEFAULT 0;
