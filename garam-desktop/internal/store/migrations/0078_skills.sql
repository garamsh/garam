-- The person's own skills (ADR-0431 decision 2): a text and, for one
-- taken from elsewhere, where it is from, which version and its
-- SHA-256, so that what was added can be told from what its source says
-- now.
CREATE TABLE skills (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    summary TEXT NOT NULL,
    body TEXT NOT NULL,
    sha256 TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('own', 'file', 'github', 'public')),
    -- The public list's ID of the skill, by which a newer version of it
    -- is found.
    source_id TEXT NOT NULL DEFAULT '',
    source_url TEXT NOT NULL DEFAULT '',
    source_path TEXT NOT NULL DEFAULT '',
    source_commit TEXT NOT NULL DEFAULT '',
    source_version INTEGER NOT NULL DEFAULT 0,
    author TEXT NOT NULL DEFAULT '',
    license TEXT NOT NULL DEFAULT '',
    license_text TEXT NOT NULL DEFAULT '',
    left_out INTEGER NOT NULL DEFAULT 0,
    all_bots INTEGER NOT NULL CHECK (all_bots IN (0, 1)),
    created_at INTEGER NOT NULL,
    changed_at INTEGER NOT NULL,
    -- 1 where the skill is given to all bots and that is turned off.
    all_off INTEGER NOT NULL DEFAULT 0 CHECK (all_off IN (0, 1))
) STRICT;

-- The chosen bots of a skill that is not given to all of them.
CREATE TABLE skill_bots (
    skill TEXT NOT NULL REFERENCES skills (id) ON DELETE CASCADE,
    bot TEXT NOT NULL REFERENCES participants (id) ON DELETE CASCADE,
    PRIMARY KEY (skill, bot)
) STRICT;

CREATE INDEX skill_bots_bot ON skill_bots (bot);

-- The bots a skill is turned off for, whether it reaches them as chosen
-- ones or as some of all. Turning off forgets nothing.
CREATE TABLE skill_off (
    skill TEXT NOT NULL REFERENCES skills (id) ON DELETE CASCADE,
    bot TEXT NOT NULL REFERENCES participants (id) ON DELETE CASCADE,
    PRIMARY KEY (skill, bot)
) STRICT;
