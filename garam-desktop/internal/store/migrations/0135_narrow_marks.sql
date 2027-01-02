-- The repository, by GitHub's number of it, whose writers wrote all that
-- a row's mark of outside words stands for (ADR-0510). Zero is none: a
-- mark of a row that has it is of any other outside words.
ALTER TABLE tasks ADD COLUMN writers INTEGER NOT NULL DEFAULT 0;
ALTER TABLE messages ADD COLUMN writers INTEGER NOT NULL DEFAULT 0;
ALTER TABLE wake_events ADD COLUMN writers INTEGER NOT NULL DEFAULT 0;
ALTER TABLE workers ADD COLUMN writers INTEGER NOT NULL DEFAULT 0;
