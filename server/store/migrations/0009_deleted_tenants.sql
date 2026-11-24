-- The tenants deleted with all their data: their ids are not given to a
-- new tenant, whose counts in the measurement (kept by tenant id) would
-- otherwise add to the deleted tenant's.

CREATE TABLE deleted_tenants (
	id         INTEGER PRIMARY KEY,
	slug       TEXT    NOT NULL,
	deleted_at INTEGER NOT NULL
);
