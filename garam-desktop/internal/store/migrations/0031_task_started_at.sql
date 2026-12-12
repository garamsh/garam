-- started_at is when the bot's worker began the task, as its daemon
-- reports it with the message; the conversation shows it as an event.
-- It replaces given_at, which was when the hub gave the task over and
-- said nothing of a task the daemon held waiting. A task whose start the
-- daemon has not reported has none.
ALTER TABLE tasks DROP COLUMN given_at;
ALTER TABLE tasks ADD COLUMN started_at INTEGER;
