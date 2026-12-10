-- Chat and the tasks it wakes (ADR-0219 decisions 9 to 11).
CREATE TABLE messages (
	seq        INTEGER PRIMARY KEY,
	id         TEXT NOT NULL UNIQUE,
	sender     TEXT NOT NULL REFERENCES participants (id),
	recipient  TEXT NOT NULL REFERENCES participants (id),
	body       TEXT NOT NULL,
	replied_to TEXT REFERENCES messages (id),
	sent_at    INTEGER NOT NULL
);
CREATE TABLE tasks (
	message TEXT PRIMARY KEY REFERENCES messages (id),
	bot     TEXT NOT NULL REFERENCES participants (id),
	state   TEXT NOT NULL CHECK (state IN ('pending', 'given', 'done', 'failed')),
	taken   INTEGER NOT NULL DEFAULT 0
);
-- A bot has one task at a time.
CREATE UNIQUE INDEX one_given_task ON tasks (bot) WHERE state = 'given';
