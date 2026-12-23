-- The ID this PC drew once, by which garam's record of a personal bot
-- says which PC the bot is of (ADR-0398 decision 15). It names no person
-- and no machine.
CREATE TABLE pc (
    only INTEGER PRIMARY KEY CHECK (only = 1),
    id TEXT NOT NULL
) STRICT;
