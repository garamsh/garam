-- Another person's message wakes nobody, and the owner is told of it
-- once (ADR-0450 decision 27): a row is one the owner is not told of.
CREATE TABLE untold_mail (
    bot    TEXT NOT NULL,
    sender TEXT NOT NULL,
    PRIMARY KEY (bot, sender)
);
