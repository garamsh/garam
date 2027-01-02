-- The branches each bot made by push_branch, the commit it left each at
-- and the one it set out to push without hearing of the end: a forced push
-- goes only to a branch still at one of them (ADR-0506 decision 6).
CREATE TABLE github_own_branches (
    bot TEXT NOT NULL,
    -- GitHub's number of the repository, which stays with it where its
    -- name passes to another.
    repository_id INTEGER NOT NULL,
    branch TEXT NOT NULL,
    left_at TEXT NOT NULL,
    pushing TEXT NOT NULL,
    PRIMARY KEY (bot, repository_id, branch)
) STRICT;
