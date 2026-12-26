-- An organization's skill the person turned on for bots of their own
-- (ADR-0431 decision 4): which one and the version they accepted, and
-- none of its words, which are read from garam at each call.
CREATE TABLE skill_references (
    org TEXT NOT NULL,
    skill TEXT NOT NULL,
    version INTEGER NOT NULL CHECK (version > 0),
    all_bots INTEGER NOT NULL CHECK (all_bots IN (0, 1)),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (org, skill)
) STRICT;

-- The chosen bots of one that is not given to all of them.
CREATE TABLE skill_reference_bots (
    org TEXT NOT NULL,
    skill TEXT NOT NULL,
    bot TEXT NOT NULL REFERENCES participants (id) ON DELETE CASCADE,
    PRIMARY KEY (org, skill, bot),
    FOREIGN KEY (org, skill) REFERENCES skill_references (org, skill) ON DELETE CASCADE
) STRICT;

CREATE INDEX skill_reference_bots_bot ON skill_reference_bots (bot);
