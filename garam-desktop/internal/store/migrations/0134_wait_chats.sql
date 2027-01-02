-- The chat a wait was made in, whose turn its wake is (ADR-0505
-- decision 4), empty for the first chat.
-- A release that turns further chats on raises oldestReader past this
-- form: an app before it knows no further chat.
ALTER TABLE wake_events ADD COLUMN chat TEXT NOT NULL DEFAULT '';
