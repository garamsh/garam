-- The engine account a bot had gone on to by itself when it handled the
-- task, by its name then, and empty where it had not.
ALTER TABLE tasks ADD COLUMN moved_to TEXT NOT NULL DEFAULT '';
