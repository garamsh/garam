-- The pages of a registered bot's memory written on this PC, at the
-- version written, so that one the bot forgot since is not written again
-- (ADR-0394 decision 9).
CREATE TABLE registered_bot_moved_memory (
    registration TEXT NOT NULL,
    page         TEXT NOT NULL,
    version      INTEGER NOT NULL,
    PRIMARY KEY (registration, page)
);

-- A registered bot its owner deleted: it is brought no memory, and a
-- seat it fills is given up.
ALTER TABLE registered_bots ADD COLUMN bot_gone INTEGER NOT NULL DEFAULT 0;
