-- A bot registered with an organization is a second local bot seeded with
-- the SOUL alone (ADR-0258). The link names the organization's record of
-- it; its credential is in the keyring, never here.
CREATE TABLE registered_bots (
    seq INTEGER PRIMARY KEY,
    id TEXT NOT NULL UNIQUE,
    organization TEXT NOT NULL,
    slug TEXT NOT NULL,
    name TEXT NOT NULL,
    soul TEXT NOT NULL,
    soul_version INTEGER NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('requested', 'invited', 'active', 'ended')),
    started_by TEXT NOT NULL CHECK (started_by IN ('owner', 'organization')),
    bot TEXT UNIQUE REFERENCES participants (id),
    has_credential INTEGER NOT NULL DEFAULT 0,
    isolation TEXT NOT NULL DEFAULT '',
    removed INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    ended_at INTEGER,
    UNIQUE (organization, slug)
) STRICT;

-- The organization's mail to a registered bot and the bot's replies, by
-- the message each is in the hub and the id the organization knows it by.
CREATE TABLE registered_bot_mail (
    message TEXT PRIMARY KEY REFERENCES messages (id),
    registration TEXT NOT NULL REFERENCES registered_bots (id),
    remote TEXT NOT NULL,
    direction TEXT NOT NULL CHECK (direction IN ('in', 'out')),
    UNIQUE (registration, direction, remote)
) STRICT;
