-- ADR-0451: how the bot's isolation stood when it made the wait, empty
-- where it had never been switched. A wait made under another is
-- dropped.
ALTER TABLE wake_events ADD COLUMN isolation TEXT NOT NULL DEFAULT '';
