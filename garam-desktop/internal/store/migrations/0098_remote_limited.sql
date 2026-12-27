-- When the person was last told that a browser met a limit of
-- messages, in milliseconds.
ALTER TABLE remote_peers ADD COLUMN limited_at INTEGER NOT NULL DEFAULT 0;
