-- A request from outside that started an automation (ADR-0428), kept
-- apart from the owner's words: body holds those alone.
ALTER TABLE messages ADD COLUMN outside TEXT NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN outside_cut INTEGER NOT NULL DEFAULT 0;

-- The confined Bot that does a message's outside request, written
-- before the Bot is declared, so that one message has one Bot across
-- restarts. given_at is in Unix nanoseconds, 0 until the Bot was given
-- the message.
CREATE TABLE outside_bots (
    message  TEXT PRIMARY KEY,
    name     TEXT NOT NULL UNIQUE,
    bot      TEXT NOT NULL,
    given_at INTEGER NOT NULL DEFAULT 0
) STRICT;
