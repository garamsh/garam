-- How long a turn ran before it was last taken back, in nanoseconds,
-- which its limit counts and its wait does not.
ALTER TABLE worker_turns ADD COLUMN ran INTEGER NOT NULL DEFAULT 0;
