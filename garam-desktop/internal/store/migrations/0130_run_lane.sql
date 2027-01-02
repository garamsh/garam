-- The side Bot a run of a bot's is of, empty for a turn of the bot itself.
ALTER TABLE bot_runs ADD COLUMN lane TEXT NOT NULL DEFAULT '';

-- The run of given work this one is split from, empty for none, and that
-- the turn was taken back so that its run is to end.
ALTER TABLE bot_runs ADD COLUMN split_from TEXT NOT NULL DEFAULT '';
ALTER TABLE bot_runs ADD COLUMN leaving INTEGER NOT NULL DEFAULT 0;

-- The run of given work the worker's runs are split from (ADR-0505
-- decision 22), empty for a worker of no given work.
ALTER TABLE workers ADD COLUMN split_from TEXT NOT NULL DEFAULT '';
