-- The reasons a message is held back for, a bit each (ADR-0450 decision
-- 12): 1 is begun outside. A later reason is a later bit.
ALTER TABLE messages ADD COLUMN marks INTEGER NOT NULL DEFAULT 0;

-- What the message server carried, and what was sent in a wake chain a
-- request from outside started, began outside.
UPDATE messages SET marks = 1 WHERE standing <> ''
    OR chain IN (SELECT chain FROM messages WHERE outside <> '');
