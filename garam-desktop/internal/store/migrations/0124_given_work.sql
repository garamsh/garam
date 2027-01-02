-- The rows of the bot's Inbox that began the run, apart by a space, empty
-- for a run of a turn that was there before it.
ALTER TABLE bot_runs ADD COLUMN rows TEXT NOT NULL DEFAULT '';

-- Whose work starts a registered bot by itself, off where no row is.
CREATE TABLE given_work (
  bot TEXT PRIMARY KEY,
  started INTEGER NOT NULL,
  everybody INTEGER NOT NULL,
  -- The people, teams and bots chosen, as JSON.
  chosen TEXT NOT NULL,
  -- What the bot reached its model by as it was turned on.
  basis TEXT NOT NULL,
  -- Whether the owner was told that work waits while it is off.
  told INTEGER NOT NULL
);

-- The turn that asked for each call of a connection a person is asked
-- about, which the turn that goes on with its answer is bound as.
CREATE TABLE given_calls (
  bot TEXT NOT NULL,
  call TEXT NOT NULL,
  turn TEXT NOT NULL,
  PRIMARY KEY (bot, call)
);
