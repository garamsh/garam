-- given_at is when the hub gave the task to the bot's daemon, which is
-- when the bot's worker started it; the conversation shows it as an
-- event. A task given before this column existed has none.
ALTER TABLE tasks ADD COLUMN given_at INTEGER;
