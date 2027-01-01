-- ADR-0475 decision 19: what waited for the owner on this PC, so that a
-- row of it that has been answered stays among those put away. It keeps
-- no words of the thing, which may come from what is sealed. Times are
-- in nanoseconds; ended is 0 while the thing waits.
CREATE TABLE inbox_waiting (
    id     TEXT PRIMARY KEY,
    source TEXT NOT NULL,
    kind   TEXT NOT NULL,
    of_id  TEXT NOT NULL,
    bot    TEXT NOT NULL,
    at     INTEGER NOT NULL,
    ended  INTEGER NOT NULL DEFAULT 0
);
