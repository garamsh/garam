-- The side Bot a run of a bot's is of, empty for a turn of the bot itself.
ALTER TABLE bot_runs ADD COLUMN lane TEXT NOT NULL DEFAULT '';
