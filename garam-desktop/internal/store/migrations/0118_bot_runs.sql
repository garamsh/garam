-- The runs of this PC's bots of an organization that garam was not told
-- the end of (ADR-0481), one for each turn a bot was given. The request
-- is kept before it is sent, so that the same one sent again begins no
-- second run. One that is apart is of no turn, and its turn is a name of
-- its own.
CREATE TABLE bot_runs (
  seq          INTEGER PRIMARY KEY AUTOINCREMENT,
  turn         TEXT NOT NULL UNIQUE,
  apart        INTEGER NOT NULL DEFAULT 0,
  bot          TEXT NOT NULL,
  organization TEXT NOT NULL,
  slug         TEXT NOT NULL,
  request      TEXT NOT NULL,
  after_run    TEXT NOT NULL DEFAULT '',
  run          TEXT NOT NULL DEFAULT '',
  by_person    INTEGER NOT NULL DEFAULT 0,
  outside      INTEGER NOT NULL DEFAULT 0,
  stopping     INTEGER NOT NULL DEFAULT 0,
  renewed_at   INTEGER NOT NULL DEFAULT 0
) STRICT;

-- The turn a bot wrote a letter in, by the message of its task: what it
-- answers its organization goes out under that turn's run.
CREATE TABLE turn_letters (
  message TEXT PRIMARY KEY REFERENCES messages (id) ON DELETE CASCADE,
  task    TEXT NOT NULL
) STRICT;

-- Whether the message holds garam's words of the owner's press of a card,
-- which a person did not write.
ALTER TABLE messages ADD COLUMN pressed INTEGER NOT NULL DEFAULT 0;
