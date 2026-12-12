-- The record of every open of another bot's mailbox or chat on this PC
-- (ADR-0258), and where each entry stands with the organization of a
-- registered bot: waiting to be told, told, merged into a told entry of
-- the same open, kept here alone (a bot of no organization), or left
-- when its registration ended and there is no credential to tell it
-- with.
CREATE TABLE bot_access (
    seq INTEGER PRIMARY KEY,
    id TEXT NOT NULL UNIQUE,
    bot TEXT NOT NULL,
    subject TEXT NOT NULL CHECK (subject IN ('owner', 'personal_bot')),
    actor TEXT NOT NULL,
    target TEXT NOT NULL CHECK (target IN ('mailbox', 'chat')),
    opened_at INTEGER NOT NULL,
    delivery TEXT NOT NULL CHECK (delivery IN ('waiting', 'told', 'merged', 'local', 'ended')),
    sent_at INTEGER,
    -- opens is how many opens the entry stands for: one, but more where a
    -- long outage filled the queue and a repeated open was folded in.
    opens INTEGER NOT NULL DEFAULT 1
) STRICT;
CREATE INDEX bot_access_bot ON bot_access (bot, seq);
CREATE INDEX bot_access_told ON bot_access (bot, actor, target, seq) WHERE delivery = 'told';
CREATE INDEX bot_access_waiting ON bot_access (bot, seq) WHERE delivery = 'waiting';

-- Where telling one registered bot's organization has got to: the
-- failures in a row, when to try next, since when it has failed and
-- why. There is one row per bot and it goes when a send succeeds, so one
-- organization failing holds back no other.
CREATE TABLE bot_trace (
    bot TEXT PRIMARY KEY,
    failures INTEGER NOT NULL,
    next_at INTEGER NOT NULL,
    since INTEGER NOT NULL,
    error TEXT NOT NULL
) STRICT;
