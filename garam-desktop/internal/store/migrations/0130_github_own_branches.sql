-- The branches each bot made by push_branch, and the commit it left each
-- at: a forced push goes only to one still there (ADR-0506 decision 6).
CREATE TABLE github_own_branches (
    bot TEXT NOT NULL,
    -- GitHub's number of the repository, which stays with it where its
    -- name passes to another.
    repository_id INTEGER NOT NULL,
    branch TEXT NOT NULL,
    left_at TEXT NOT NULL,
    PRIMARY KEY (bot, repository_id, branch)
) STRICT;
