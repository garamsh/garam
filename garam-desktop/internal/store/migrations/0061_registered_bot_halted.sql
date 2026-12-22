-- Whether an ended registration's bot was stopped, which is done once:
-- the owner may start the bot again while the rest of the end is
-- repeated (ADR-0394 decision 14).
ALTER TABLE registered_bots ADD COLUMN halted INTEGER NOT NULL DEFAULT 0 CHECK (halted IN (0, 1));
