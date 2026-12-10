-- People and bots (ADR-0219 decision 3). An identifier is never reused.
CREATE TABLE participants (
	id   TEXT PRIMARY KEY,
	kind TEXT NOT NULL CHECK (kind IN ('person', 'bot')),
	name TEXT NOT NULL,
	role TEXT NOT NULL,
	soul TEXT NOT NULL
);
