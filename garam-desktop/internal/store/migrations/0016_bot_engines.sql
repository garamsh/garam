-- The engine each bot runs on, by its catalog ID (ADR-0226). Every bot
-- kept before this was declared with the one engine there was.
ALTER TABLE participants ADD COLUMN harness TEXT NOT NULL DEFAULT '';
UPDATE participants SET harness = 'claude-code' WHERE kind = 'bot';
