-- tool_uses keeps the tools bots called in a task, for the conversation
-- to show. scope is the conversation of the task, its bot and thread;
-- AddToolUse keeps the newest rows of each scope and drops the rest.
CREATE TABLE tool_uses (
	seq     INTEGER PRIMARY KEY,
	id      TEXT NOT NULL UNIQUE,
	bot     TEXT NOT NULL,
	task    TEXT NOT NULL,
	tool    TEXT NOT NULL,
	scope   TEXT NOT NULL,
	used_at INTEGER NOT NULL
);
CREATE INDEX tool_uses_task ON tool_uses (task);
CREATE INDEX tool_uses_scope ON tool_uses (scope, seq);
