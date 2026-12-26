-- A reference is its acceptor's alone (ADR-0431 decision 4: the version
-- that member accepted). The tables of 0080 say nothing of who accepted
-- a row, so these take their place, with nothing carried over: the
-- person turns a skill on again. Those of 0080 are left for a version
-- before this one (ADR-0395).
CREATE TABLE skill_acceptances (
    account TEXT NOT NULL CHECK (account <> ''),
    org TEXT NOT NULL,
    skill TEXT NOT NULL,
    version INTEGER NOT NULL CHECK (version > 0),
    all_bots INTEGER NOT NULL CHECK (all_bots IN (0, 1)),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (account, org, skill)
) STRICT;

-- The chosen bots of one that is not given to all of them.
CREATE TABLE skill_acceptance_bots (
    account TEXT NOT NULL,
    org TEXT NOT NULL,
    skill TEXT NOT NULL,
    bot TEXT NOT NULL REFERENCES participants (id) ON DELETE CASCADE,
    PRIMARY KEY (account, org, skill, bot),
    FOREIGN KEY (account, org, skill) REFERENCES skill_acceptances (account, org, skill) ON DELETE CASCADE
) STRICT;

CREATE INDEX skill_acceptance_bots_bot ON skill_acceptance_bots (bot);
