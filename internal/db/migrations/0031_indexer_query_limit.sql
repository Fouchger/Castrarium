-- The most searches an indexer is asked per hour (0 = no limit), so interactive searches cannot use up a tracker's allowance.
ALTER TABLE indexers ADD COLUMN query_limit INT NOT NULL DEFAULT 0;
