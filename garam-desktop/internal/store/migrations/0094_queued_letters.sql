-- A letter between the owner's bots past what its sender may send in an
-- hour, kept until the hour allows it (ADR-0450 decision 19). Until then
-- its message stands held; released_at is when its wait ended, and is
-- what the hour counts it by.
CREATE TABLE queued_letters (
    message     TEXT PRIMARY KEY REFERENCES messages (id) ON DELETE CASCADE,
    released_at INTEGER,
    -- Set where the hub refused it, which is not the owner's refusal.
    dropped     INTEGER NOT NULL DEFAULT 0
);
