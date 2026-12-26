-- Why a bot's daemon says a task waits or failed, in the daemon's own
-- word for it, such as signInLost, and empty where it says none.
ALTER TABLE tasks ADD COLUMN reason TEXT NOT NULL DEFAULT '';
