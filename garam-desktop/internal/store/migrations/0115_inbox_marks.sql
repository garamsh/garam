-- ADR-0475 decision 19: the reader's three marks on a row of the Inbox
-- that garam keeps none for, one this PC made. later is in nanoseconds,
-- 0 where the row is not put off.
CREATE TABLE inbox_marks (
    id    TEXT PRIMARY KEY,
    read  INTEGER NOT NULL DEFAULT 0,
    done  INTEGER NOT NULL DEFAULT 0,
    later INTEGER NOT NULL DEFAULT 0
);
