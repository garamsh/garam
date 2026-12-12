-- The record of a cross-bot open (ADR-0258).
-- Who opened another bot's mailbox, chat or workspace on this PC, and
-- whether the organization of a registered bot was told.
CREATE TABLE bot_access (
    seq INTEGER PRIMARY KEY,
    id TEXT NOT NULL UNIQUE,
    bot TEXT NOT NULL,
    subject TEXT NOT NULL CHECK (subject IN ('owner', 'personal_bot', 'registered_bot')),
    actor TEXT NOT NULL,
    target TEXT NOT NULL CHECK (target IN ('mailbox', 'chat', 'workspace')),
    opened_at INTEGER NOT NULL,
    sent_at INTEGER
) STRICT;
CREATE INDEX bot_access_bot ON bot_access (bot, actor, target, seq);
CREATE INDEX bot_access_unsent ON bot_access (seq) WHERE sent_at IS NULL;
