-- PostgreSQL version of ../0012_leader_leases.sql (same version number).
-- Leader leases: one row per periodic task (a sweeper) that only one
-- process of several on the same database should run at a time. The
-- holder renews its lease before it runs out; another process takes it
-- over once it has. fence grows by one with every change of holder.

CREATE TABLE leader_leases (
	name   TEXT    PRIMARY KEY,
	holder TEXT    NOT NULL,
	fence  BIGINT NOT NULL,
	until  BIGINT NOT NULL
);
