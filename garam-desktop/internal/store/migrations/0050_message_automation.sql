-- The automation whose firing a message is, empty for none: the task it
-- gives may call only what that automation allows (ADR-0320).
ALTER TABLE messages ADD COLUMN automation TEXT NOT NULL DEFAULT '';
