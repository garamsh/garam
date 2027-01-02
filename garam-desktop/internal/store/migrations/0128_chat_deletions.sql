-- The deletions of chats that were asked for and have not answered, so
-- that one the app's end cut off is finished when the app starts again
-- (ADR-0505 decision 4). asked_at is in milliseconds.
CREATE TABLE chat_deletions (
    chat     TEXT PRIMARY KEY,
    bot      TEXT NOT NULL,
    asked_at INTEGER NOT NULL
) STRICT;
