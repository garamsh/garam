-- The repositories the owner picked for garam's GitHub tools, the apps
-- they trust to write in each and the workflows whose logs may be read
-- (ADR-0506 decisions 1 to 3).
CREATE TABLE github_repositories (
    name TEXT NOT NULL PRIMARY KEY COLLATE NOCASE,
    -- GitHub's number of the repository, which stays with it where its
    -- name passes to another.
    id INTEGER NOT NULL
) STRICT;

CREATE TABLE github_repository_apps (
    repository TEXT NOT NULL COLLATE NOCASE
        REFERENCES github_repositories (name) ON DELETE CASCADE,
    slug TEXT NOT NULL COLLATE NOCASE,
    -- GitHub's numbers of the account the app writes as and of the app,
    -- which stay with it where its slug passes to another. The second is
    -- absent where GitHub does not show the app.
    bot_id INTEGER NOT NULL,
    app_id INTEGER,
    PRIMARY KEY (repository, slug)
) STRICT;

CREATE TABLE github_repository_workflows (
    repository TEXT NOT NULL COLLATE NOCASE
        REFERENCES github_repositories (name) ON DELETE CASCADE,
    path TEXT NOT NULL,
    PRIMARY KEY (repository, path)
) STRICT;
