-- The chat a wait was made in, whose turn its wake is (ADR-0505
-- decision 4), empty for the first chat.
ALTER TABLE wake_events ADD COLUMN chat TEXT NOT NULL DEFAULT '';
