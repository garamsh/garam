-- What a bot does for a message (ADR-0417): the name it gave it, when it
-- ended and whether the owner stopped it, and its steps as the daemon
-- answers them. A step's output is kept apart from the rest of the step,
-- so that it is dropped by itself and leaves its size.
ALTER TABLE tasks ADD COLUMN work_name TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN work_done INTEGER;
ALTER TABLE tasks ADD COLUMN work_total INTEGER;
ALTER TABLE tasks ADD COLUMN stop INTEGER NOT NULL DEFAULT 0;
-- A stop the daemon has not heard yet.
ALTER TABLE tasks ADD COLUMN stop_owed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN ended_at INTEGER;
ALTER TABLE tasks ADD COLUMN news_at INTEGER;
ALTER TABLE tasks ADD COLUMN steps_revision INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN steps_total INTEGER NOT NULL DEFAULT 0;
CREATE TABLE work_steps (
	message      TEXT NOT NULL REFERENCES tasks (message),
	step         TEXT NOT NULL,
	started_at   INTEGER NOT NULL,
	ended_at     INTEGER,
	body         TEXT NOT NULL,
	output       TEXT NOT NULL DEFAULT '',
	output_bytes INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (message, step)
);
CREATE INDEX work_steps_with_output ON work_steps (ended_at) WHERE output <> '';
