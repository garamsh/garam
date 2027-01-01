-- The rows of the bot's Inbox that began the run, apart by a space, empty
-- for a run of a turn that was there before it.
ALTER TABLE bot_runs ADD COLUMN rows TEXT NOT NULL DEFAULT '';
