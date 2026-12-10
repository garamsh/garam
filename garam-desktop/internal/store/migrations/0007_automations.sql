-- The owner's scheduled automations (ADR-0219 decision 17). since is the
-- instant after which a due time is still to be fired.
CREATE TABLE automations (
	seq           INTEGER PRIMARY KEY,
	id            TEXT NOT NULL UNIQUE,
	bot           TEXT NOT NULL REFERENCES participants (id),
	schedule      TEXT NOT NULL,
	text          TEXT NOT NULL,
	enabled       INTEGER NOT NULL,
	since         INTEGER NOT NULL,
	last_fired_at INTEGER
);
