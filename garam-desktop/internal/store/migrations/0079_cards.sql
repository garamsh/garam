-- The cards bots ask the owner with (ADR-0432). task is the message ID
-- of the turn that asked; effect is what a press does, which no screen
-- is answered; ref_kind and ref name what is already kept elsewhere.
CREATE TABLE cards (
    id          TEXT PRIMARY KEY,
    bot         TEXT NOT NULL,
    task        TEXT NOT NULL,
    kind        TEXT NOT NULL,
    message     TEXT NOT NULL,
    choices     TEXT NOT NULL,
    facts       TEXT NOT NULL,
    effect      BLOB NOT NULL,
    revision    TEXT NOT NULL,
    state       TEXT NOT NULL,
    answer      TEXT NOT NULL DEFAULT '',
    ref_kind    TEXT NOT NULL DEFAULT '',
    ref         TEXT NOT NULL DEFAULT '',
    -- told is set once the bot was given the answer.
    told        INTEGER NOT NULL DEFAULT 0,
    asked_at    INTEGER NOT NULL,
    answered_at INTEGER NOT NULL DEFAULT 0,
    -- gone is a card withdrawn because what it asked about no longer
    -- waits; unsent an allowed send that could no longer be done; and
    -- deferred one of a deleted chat whose target is still to be refused.
    gone        INTEGER NOT NULL DEFAULT 0,
    unsent      INTEGER NOT NULL DEFAULT 0,
    deferred    INTEGER NOT NULL DEFAULT 0
);

-- One open question to a conversation; held sends are counted apart.
CREATE UNIQUE INDEX cards_open ON cards (bot) WHERE state = 'open' AND kind <> 'send';
CREATE INDEX cards_of_bot ON cards (bot, state);

ALTER TABLE messages ADD COLUMN card TEXT NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN card_note TEXT NOT NULL DEFAULT '';
