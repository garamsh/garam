-- The marks a turn took from what a hub tool gave it (ADR-0450 decision
-- 13): they are on all it writes from then on, and are not the marks of
-- the message that began it, which saying it again takes.
ALTER TABLE tasks ADD COLUMN marks INTEGER NOT NULL DEFAULT 0;

-- The marks of what a marked turn wrote that is no message: a Cowork
-- page, a document, by its ID. It is kept here, where no bot writes,
-- and not on the thing itself.
CREATE TABLE marked_items (
    item  TEXT PRIMARY KEY,
    marks INTEGER NOT NULL
) STRICT;
