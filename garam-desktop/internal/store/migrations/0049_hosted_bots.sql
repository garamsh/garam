-- The bots this PC hosts for organizations that asked the person to
-- create them (ADR-0315). The supervisor credential and the bootstrap
-- secret are in the keyring, never here: enrollment is only the
-- identifier the PC chose for its approval, which is no secret.
CREATE TABLE hosted_bots (
    seq INTEGER PRIMARY KEY,
    id TEXT NOT NULL UNIQUE,
    request TEXT NOT NULL,
    organization TEXT NOT NULL,
    name TEXT NOT NULL,
    soul TEXT NOT NULL,
    agent TEXT NOT NULL DEFAULT '',
    supervisor TEXT NOT NULL DEFAULT '',
    bot TEXT UNIQUE REFERENCES participants (id),
    state TEXT NOT NULL CHECK (state IN ('hosting', 'stopped', 'returned')),
    enrollment TEXT NOT NULL DEFAULT '',
    expires_at INTEGER,
    approved INTEGER NOT NULL DEFAULT 0,
    enrollment_url TEXT NOT NULL DEFAULT '',
    has_credential INTEGER NOT NULL DEFAULT 0,
    isolation TEXT NOT NULL DEFAULT '',
    removed INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL
) STRICT;

-- A request is hosted at most once at a time on this PC; one given back
-- may be hosted again.
CREATE UNIQUE INDEX hosted_bots_held ON hosted_bots (request) WHERE state <> 'returned';
