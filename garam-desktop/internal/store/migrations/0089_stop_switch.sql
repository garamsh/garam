-- The owner's switch that stops all that starts by itself (ADR-0450
-- decision 23), and when it was last turned off, 0 for never.
CREATE TABLE stop_switch (
    id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1),
    is_on INTEGER NOT NULL DEFAULT 0,
    released_at INTEGER NOT NULL DEFAULT 0
) STRICT;
INSERT INTO stop_switch (id) VALUES (1);

-- Whether the message started its task by itself, with nobody having
-- pressed or said anything. An automation's firing did, and what the
-- owner ran again or answered on a card did not. A meeting's start kept
-- before this was told apart by nothing.
ALTER TABLE messages ADD COLUMN by_itself INTEGER NOT NULL DEFAULT 0;
UPDATE messages SET by_itself = 1 WHERE automation <> '' AND replied_to IS NULL AND card = '' AND sender = 'owner';
