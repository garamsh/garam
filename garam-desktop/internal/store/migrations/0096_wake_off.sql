-- The bots whose owner turned off that the owner's other bots wake them
-- (ADR-0450 decision 6).
CREATE TABLE wake_off (bot TEXT PRIMARY KEY);

-- What a wake's line counts and names, as JSON, so a screen says it in
-- its own words; empty on every other message.
ALTER TABLE messages ADD COLUMN woke TEXT NOT NULL DEFAULT '';
