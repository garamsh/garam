-- A choice a bot asks the owner (ADR-0281): the question, the choices it
-- offers, and which the owner took. A task is the one the bot had in hand
-- when it asked, which a retry runs again. A bot has one open ask: a
-- newer one withdraws the one before.
CREATE TABLE owner_asks (
    seq INTEGER PRIMARY KEY,
    id TEXT NOT NULL UNIQUE,
    bot TEXT NOT NULL REFERENCES participants (id),
    task TEXT REFERENCES messages (id),
    question TEXT NOT NULL,
    choices TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('open', 'answered', 'withdrawn')),
    choice TEXT NOT NULL DEFAULT '',
    asked_at INTEGER NOT NULL,
    answered_at INTEGER
) STRICT;
CREATE INDEX owner_asks_open ON owner_asks (state, seq);
