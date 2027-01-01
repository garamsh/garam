-- The workers a bot starts (ADR-0505 decisions 8 to 23). Times are in
-- nanoseconds, 0 for none.
CREATE TABLE workers (
    id            TEXT PRIMARY KEY,
    bot           TEXT NOT NULL REFERENCES participants (id) ON DELETE CASCADE,
    -- The lead's chat it is of. The first chat's ID is the bot's.
    chat          TEXT NOT NULL,
    -- The name of its Bot at the daemon.
    side_bot      TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL,
    work          TEXT NOT NULL,
    model         TEXT NOT NULL,
    state         TEXT NOT NULL CHECK (state IN
        ('working', 'waiting', 'asking', 'done', 'failed', 'stopped', 'dismissed')),
    why           TEXT NOT NULL,
    why_until     INTEGER NOT NULL,
    since         INTEGER NOT NULL,
    -- Marks of outside words, only ever added to.
    marks         INTEGER NOT NULL,
    -- The five below are as the worker started and are never changed.
    started_by    TEXT NOT NULL,
    beginner_kind TEXT NOT NULL CHECK (beginner_kind IN ('owner', 'automation', 'bot', 'given')),
    beginner      TEXT NOT NULL,
    held_any      INTEGER NOT NULL,
    isolation     TEXT NOT NULL,
    created_at    INTEGER NOT NULL,
    spoken_at     INTEGER NOT NULL,
    -- The size of the files its dismissal left behind, null where none.
    kept_bytes    INTEGER,
    CHECK ((beginner_kind = 'owner') = (beginner = ''))
) STRICT;

-- A dismissed worker's name may be used again.
CREATE UNIQUE INDEX worker_names ON workers (bot, chat, name) WHERE state != 'dismissed';

CREATE TABLE worker_turns (
    place     INTEGER PRIMARY KEY AUTOINCREMENT,
    id        TEXT NOT NULL UNIQUE,
    worker    TEXT NOT NULL REFERENCES workers (id) ON DELETE CASCADE,
    words     TEXT NOT NULL,
    state     TEXT NOT NULL CHECK (state IN ('queued', 'given', 'ended', 'dropped')),
    queued_at INTEGER NOT NULL,
    began_at  INTEGER NOT NULL DEFAULT 0,
    ended_at  INTEGER NOT NULL DEFAULT 0,
    result    TEXT NOT NULL DEFAULT '',
    -- Why it failed, which the worker's state no longer says once its
    -- next turn waits.
    failed    TEXT NOT NULL DEFAULT '',
    told      INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX worker_turns_of ON worker_turns (worker);
CREATE UNIQUE INDEX worker_turn_given ON worker_turns (worker) WHERE state = 'given';

CREATE TABLE worker_questions (
    id          TEXT PRIMARY KEY,
    worker      TEXT NOT NULL REFERENCES workers (id) ON DELETE CASCADE,
    turn        TEXT NOT NULL REFERENCES worker_turns (id) ON DELETE CASCADE,
    question    TEXT NOT NULL,
    asked_at    INTEGER NOT NULL,
    answer      TEXT NOT NULL DEFAULT '',
    answered_at INTEGER NOT NULL DEFAULT 0
) STRICT;

-- The names of what the lead picked for a worker. No value is kept.
CREATE TABLE worker_given (
    worker TEXT NOT NULL REFERENCES workers (id) ON DELETE CASCADE,
    kind   TEXT NOT NULL CHECK (kind IN ('secret', 'connector', 'connection')),
    item   TEXT NOT NULL,
    name   TEXT NOT NULL,
    PRIMARY KEY (worker, kind, item)
) STRICT;

CREATE TABLE worker_clones (
    worker TEXT NOT NULL REFERENCES workers (id) ON DELETE CASCADE,
    folder TEXT NOT NULL,
    name   TEXT NOT NULL,
    branch TEXT NOT NULL,
    base   TEXT NOT NULL,
    taken  TEXT NOT NULL,
    PRIMARY KEY (worker, name)
) STRICT;
