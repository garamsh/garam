-- How the bot's isolation stood when a turn was given. A wait the turn
-- asks for holds this, not how the bot stands when it asks.
ALTER TABLE tasks ADD COLUMN isolation TEXT;
UPDATE tasks SET isolation = 'before' WHERE state = 'given';
