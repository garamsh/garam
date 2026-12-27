-- A message that is garam's line to a bot that what happened to it is
-- waiting: a turn of the bot's chat that no one wrote (ADR-0450
-- decisions 2 and 6).
ALTER TABLE messages ADD COLUMN wake INTEGER NOT NULL DEFAULT 0;

-- What happened to a bot that may wake it: wake is the message that
-- announced it, empty while it waits to be announced.
CREATE TABLE wake_events (
    -- Never used again, so that a read drops only what came before it.
    id     INTEGER PRIMARY KEY AUTOINCREMENT,
    bot    TEXT NOT NULL,
    sender TEXT NOT NULL,
    ref    TEXT NOT NULL,
    wake   TEXT NOT NULL DEFAULT '',
    -- One a wake named is announced again if that wake is cut short,
    -- though the bot read what it is of.
    announced INTEGER NOT NULL DEFAULT 0,
    -- A task's event names its page in ref, and keeps the chain, depth
    -- and marks of what wrote it, which a message keeps itself.
    task   INTEGER NOT NULL DEFAULT 0,
    chain  TEXT NOT NULL DEFAULT '',
    depth  INTEGER NOT NULL DEFAULT 0,
    marks  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX wake_events_waiting ON wake_events (wake, bot);

-- One row for each sender a wake named, which the hour's limits count.
CREATE TABLE wakes_made (
    wake    TEXT NOT NULL,
    bot     TEXT NOT NULL,
    sender  TEXT NOT NULL,
    made_at INTEGER NOT NULL
);
CREATE INDEX wakes_made_bot ON wakes_made (bot, made_at);

-- What holds a bot's wakes back, the hour's limit or wakes failing in a
-- row, and when the owner was last told of it.
CREATE TABLE wake_limited (
    bot     TEXT NOT NULL,
    failing INTEGER NOT NULL,
    held    INTEGER NOT NULL DEFAULT 1,
    told    INTEGER NOT NULL DEFAULT 0,
    told_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (bot, failing)
);

-- A letter that only says where things stand wakes nobody (ADR-0450
-- decision 4).
ALTER TABLE messages ADD COLUMN status_only INTEGER NOT NULL DEFAULT 0;
