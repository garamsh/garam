-- The deletions of chats that were asked for and have not ended, so that
-- one that was cut off is finished (ADR-0505 decision 4). It takes what
-- the chat held when it was asked for: messages up to seq upto, which is
-- zero once they are gone, and cards asked by asked_at. next_at is when it
-- is tried again after tries that failed. Times are in milliseconds.
CREATE TABLE chat_deletions (
    chat     TEXT PRIMARY KEY,
    bot      TEXT NOT NULL,
    asked_at INTEGER NOT NULL,
    upto     INTEGER NOT NULL,
    tries    INTEGER NOT NULL DEFAULT 0,
    next_at  INTEGER NOT NULL DEFAULT 0
) STRICT;

-- What a deletion that was finished with nobody waiting left on this PC,
-- until the chat with bot says it once.
CREATE TABLE chat_left (
    chat        TEXT PRIMARY KEY,
    bot         TEXT NOT NULL,
    kept_by     TEXT NOT NULL,
    missing     TEXT NOT NULL,
    retries     INTEGER NOT NULL,
    bot_removed INTEGER NOT NULL
) STRICT;
