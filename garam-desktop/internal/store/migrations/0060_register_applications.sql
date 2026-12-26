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

-- Whether the owner wrote a message themselves, which alone makes the
-- task it gives a bot the owner's own chat (ADR-0377 decision 6). The
-- messages of before are not marked: which the hub sent as the owner is
-- not recorded.
ALTER TABLE messages ADD COLUMN own INTEGER NOT NULL DEFAULT 0 CHECK (own IN (0, 1));

-- What a bot sent others in tasks, by when: it counts to the sender's
-- limit of mail in an hour. The words are the Cowork's and not here.
CREATE TABLE task_sends (
    seq     INTEGER PRIMARY KEY,
    sender  TEXT NOT NULL REFERENCES participants (id),
    sent_at INTEGER NOT NULL
) STRICT;
CREATE INDEX task_sends_of_sender ON task_sends (sender, sent_at);
