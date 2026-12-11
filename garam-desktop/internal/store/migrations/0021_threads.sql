-- A bot's conversations with the owner: its default one, which has no
-- record, and topic threads, each with its own messages (#2487). The
-- messages kept before are in the default thread.
CREATE TABLE threads (
	id         TEXT PRIMARY KEY,
	bot        TEXT NOT NULL REFERENCES participants (id),
	title      TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	closed     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX threads_of_a_bot ON threads (bot, created_at);
ALTER TABLE messages ADD COLUMN thread TEXT NOT NULL DEFAULT 'default';
CREATE INDEX messages_in_a_thread ON messages (thread, seq);
