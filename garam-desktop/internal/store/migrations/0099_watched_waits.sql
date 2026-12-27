-- A wait for something outside garam (ADR-0450 decisions 21 and 22) is
-- due at its deadline, or once ended. watch is what reads it, about its
-- name in a wake's line, ended how it ended before the deadline, and
-- seen when it was last read.
ALTER TABLE wake_events ADD COLUMN watch TEXT NOT NULL DEFAULT '';
ALTER TABLE wake_events ADD COLUMN about TEXT NOT NULL DEFAULT '';
ALTER TABLE wake_events ADD COLUMN ended TEXT NOT NULL DEFAULT '';
ALTER TABLE wake_events ADD COLUMN seen INTEGER NOT NULL DEFAULT 0;
