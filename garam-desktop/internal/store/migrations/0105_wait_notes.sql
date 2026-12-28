-- What a bot wrote of a wait it made, shown to its owner as text, and
-- when it made it, in unix milliseconds; zero for a wait of before
-- (ADR-0474).
ALTER TABLE wake_events ADD COLUMN note TEXT NOT NULL DEFAULT '';
ALTER TABLE wake_events ADD COLUMN made INTEGER NOT NULL DEFAULT 0;
