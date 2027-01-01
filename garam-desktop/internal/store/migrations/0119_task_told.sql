-- The owner's acts on personal tasks that a bot was told of, so that each
-- wakes once though the app died before it was kept (ADR-0504). A task is
-- a sealed record beside this database, so no one transaction holds both:
-- what was done is compared with this at the app's start.
CREATE TABLE task_told (
    page TEXT NOT NULL,
    act  TEXT NOT NULL,
    bot  TEXT NOT NULL,
    PRIMARY KEY (page, act, bot)
);

-- What was done before this release wakes nobody.
CREATE TABLE task_told_since (
    at INTEGER NOT NULL
);
INSERT INTO task_told_since (at) VALUES (CAST(strftime('%s', 'now') AS INTEGER) * 1000);
