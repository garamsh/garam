-- The tools a bot used in a task, which a conversation shows as events.
-- task is the message the task handled; it names no row, so a task the
-- store no longer holds leaves its uses unshown.
CREATE TABLE tool_uses (
	seq     INTEGER PRIMARY KEY,
	id      TEXT NOT NULL UNIQUE,
	bot     TEXT NOT NULL,
	task    TEXT NOT NULL,
	tool    TEXT NOT NULL,
	used_at INTEGER NOT NULL
);
CREATE INDEX tool_uses_task ON tool_uses (task);
