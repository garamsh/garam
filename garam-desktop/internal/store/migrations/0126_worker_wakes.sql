-- Who began a turn (ADR-0505 decision 8). A wake keeps it, as its line
-- is of no sender, and a wait keeps that of the turn that made it.
ALTER TABLE messages ADD COLUMN beginner_kind TEXT NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN beginner TEXT NOT NULL DEFAULT '';
ALTER TABLE wake_events ADD COLUMN beginner_kind TEXT NOT NULL DEFAULT '';
ALTER TABLE wake_events ADD COLUMN beginner TEXT NOT NULL DEFAULT '';

-- The worker the owner's message is about, empty for none.
ALTER TABLE messages ADD COLUMN about_worker TEXT NOT NULL DEFAULT '';

-- The worker an event is of, whose turn ref is then, and empty for every
-- other event. A quiet one wakes nobody and is told in the next turn.
ALTER TABLE wake_events ADD COLUMN worker TEXT NOT NULL DEFAULT '';

-- The turns of workers a lead was told of or read itself, each once.
CREATE TABLE worker_told (
    bot  TEXT NOT NULL,
    turn TEXT NOT NULL,
    PRIMARY KEY (bot, turn)
);

-- The wakes by workers, which are counted until the owner writes in the
-- chat (decision 11).
CREATE TABLE worker_wakes (
    wake    TEXT PRIMARY KEY,
    bot     TEXT NOT NULL,
    chat    TEXT NOT NULL,
    made_at INTEGER NOT NULL
);
CREATE INDEX worker_wakes_chat ON worker_wakes (bot, chat, made_at);
