-- The applications to register one of their bots with an organization,
-- which a bot asked the owner to send (ADR-0335), in a table of their
-- own: a bot's question to its owner is a task's now (ADR-0377). offer
-- is the application as JSON, which the owner reads with its SOUL
-- before it is sent. A bot has one open application: a newer one
-- withdraws the one before.
CREATE TABLE register_applications (
    seq INTEGER PRIMARY KEY,
    id TEXT NOT NULL UNIQUE,
    bot TEXT NOT NULL REFERENCES participants (id),
    question TEXT NOT NULL,
    offer TEXT NOT NULL CHECK (offer <> ''),
    state TEXT NOT NULL CHECK (state IN ('open', 'answered', 'withdrawn')),
    choice TEXT NOT NULL DEFAULT '',
    asked_at INTEGER NOT NULL,
    answered_at INTEGER
) STRICT;
INSERT INTO register_applications (seq, id, bot, question, offer, state, choice, asked_at, answered_at)
SELECT seq, id, bot, question, offer, state, choice, asked_at, answered_at FROM owner_asks WHERE offer <> '';
CREATE INDEX register_applications_open ON register_applications (state, seq);
-- Every other ask goes with the table: the bot asks again in a task.
DROP TABLE owner_asks;

-- A bot that gives another a task outside the owner's own chat asks for
-- the grant its mail to them needs.
CREATE TABLE grant_requests_new (
    id        TEXT PRIMARY KEY,
    principal TEXT NOT NULL REFERENCES participants (id),
    action    TEXT NOT NULL CHECK (action IN ('tool.call', 'secret.use', 'mail.send')),
    resource  TEXT NOT NULL,
    state     TEXT NOT NULL CHECK (state IN ('open', 'granted', 'refused')),
    asked_at  INTEGER NOT NULL
);
INSERT INTO grant_requests_new SELECT id, principal, action, resource, state, asked_at FROM grant_requests ORDER BY rowid;
DROP TABLE grant_requests;
ALTER TABLE grant_requests_new RENAME TO grant_requests;
CREATE UNIQUE INDEX one_open_request ON grant_requests (principal, action, resource) WHERE state = 'open';
