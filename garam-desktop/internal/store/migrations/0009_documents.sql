-- The hub's documents (ADR-0219 decision 18). author is the participant
-- that created one and editor the one that last changed it; times are
-- nanoseconds since the epoch.
CREATE TABLE documents (
	seq         INTEGER PRIMARY KEY,
	id          TEXT NOT NULL UNIQUE,
	title       TEXT NOT NULL,
	description TEXT NOT NULL,
	format      TEXT NOT NULL CHECK (format IN ('md', 'html', 'txt')),
	content     TEXT NOT NULL,
	author      TEXT NOT NULL REFERENCES participants (id),
	editor      TEXT NOT NULL REFERENCES participants (id),
	created_at  INTEGER NOT NULL,
	changed_at  INTEGER NOT NULL
);
