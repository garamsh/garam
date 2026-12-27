-- A wait a bot made is an event that wakes it once, when due, in unix
-- milliseconds, has come (ADR-0450 decision 21). Zero is no wait.
ALTER TABLE wake_events ADD COLUMN due INTEGER NOT NULL DEFAULT 0;
