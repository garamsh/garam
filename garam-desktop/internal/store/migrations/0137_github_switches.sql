-- What the owner turned on for the heavy writes of a picked repository
-- (ADR-0506 decision 6). Each is off as a repository is picked.
ALTER TABLE github_repositories ADD COLUMN merge_on INTEGER NOT NULL DEFAULT 0;
ALTER TABLE github_repositories ADD COLUMN workflows_on INTEGER NOT NULL DEFAULT 0;
ALTER TABLE github_repositories ADD COLUMN releases_on INTEGER NOT NULL DEFAULT 0;
