-- The repositories the owner picked for garam's GitHub tools, and the
-- apps they trust to write in each (ADR-0506 decisions 1 and 2).
CREATE TABLE github_repositories (
    name TEXT NOT NULL PRIMARY KEY COLLATE NOCASE,
    -- GitHub's number of the repository, which stays with it where its
    -- name passes to another.
    id INTEGER NOT NULL
) STRICT;

CREATE TABLE github_repository_apps (
    repository TEXT NOT NULL COLLATE NOCASE
        REFERENCES github_repositories (name) ON DELETE CASCADE,
    app TEXT NOT NULL COLLATE NOCASE,
    PRIMARY KEY (repository, app)
) STRICT;
