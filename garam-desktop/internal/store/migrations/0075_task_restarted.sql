-- Whether the task of a message ran again from its start, for what it was
-- running in was gone.
ALTER TABLE tasks ADD COLUMN restarted INTEGER NOT NULL DEFAULT 0;
