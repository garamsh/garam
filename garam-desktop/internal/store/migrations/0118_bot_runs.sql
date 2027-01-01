-- The runs of this PC's bots of an organization that garam was not told
-- the end of (ADR-0481), one for each turn a bot was given. The request
-- is kept before it is sent, so that the same one sent again begins no
-- second run.
CREATE TABLE bot_runs (
  seq          INTEGER PRIMARY KEY AUTOINCREMENT,
  turn         TEXT NOT NULL UNIQUE,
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
