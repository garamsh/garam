-- The bots of this PC's errands (ADR-0398 decision 10): one for each
-- task and personal bot, kept while its conversation is. message is
-- what the run at work gave it, and empty while none is. why is why the
-- last run ended without a word of the bot's, where that is known.
-- stopped_at is when it did, 0 where none did, and day_limits what the
-- bot could use of its model keys in a day then, where that ended it.
CREATE TABLE errand_workspaces (
  name TEXT PRIMARY KEY,
  org TEXT NOT NULL,
  page TEXT NOT NULL,
  bot TEXT NOT NULL,
  bot_name TEXT NOT NULL,
  conversation INTEGER NOT NULL,
  errand TEXT NOT NULL,
  run INTEGER NOT NULL,
  message TEXT NOT NULL,
  last_run_at INTEGER NOT NULL,
  why TEXT NOT NULL,
  stopped_at INTEGER NOT NULL,
  day_limits TEXT NOT NULL,
  UNIQUE (org, page, bot, conversation)
);

-- What a bot was to write that copies the owner's words of it, and
-- whether the owner let it. The words stay on this PC. question is
-- garam's id of the question whether they may be written, empty where it
-- was not read.
CREATE TABLE errand_passages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  workspace TEXT NOT NULL REFERENCES errand_workspaces (name) ON DELETE CASCADE,
  question TEXT NOT NULL,
  skill TEXT NOT NULL,
  text TEXT NOT NULL,
  let INTEGER NOT NULL DEFAULT 0 CHECK (let IN (0, 1))
);
CREATE INDEX errand_passages_workspace ON errand_passages (workspace);
