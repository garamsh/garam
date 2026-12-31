-- ADR-0451: how the bot's isolation stood when it made the wait, empty
-- where it had never been switched. A wait made under another is
-- dropped. A wait of before this column holds "before": nothing says
-- how its bot stood.
ALTER TABLE wake_events ADD COLUMN isolation TEXT NOT NULL DEFAULT '';
UPDATE wake_events SET isolation = 'before' WHERE due != 0;
