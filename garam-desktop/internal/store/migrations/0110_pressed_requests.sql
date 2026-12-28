-- ADR-0451 decisions 13 and 15: what waits for the owner's press to
-- start a bot that runs without isolation, and the record of each press.
CREATE TABLE held_requests (
    bot    TEXT NOT NULL,
    ref    TEXT NOT NULL,
    sender TEXT NOT NULL,
    -- failed says that a press was spent on it and its turn did not end.
    failed INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (bot, ref)
);

-- Kept by the database, as 0108 keeps a deleted bot's askers.
CREATE TRIGGER participants_forget_held AFTER DELETE ON participants BEGIN
    DELETE FROM held_requests WHERE bot = OLD.id OR sender = OLD.id;
    DELETE FROM wake_events WHERE pressed = 1 AND (bot = OLD.id OR sender = OLD.id);
END;

-- digest is of the text the owner was shown, so that no other text is
-- read out for the press.
CREATE TABLE pressed_requests (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    bot        TEXT NOT NULL,
    sender     TEXT NOT NULL,
    ref        TEXT NOT NULL,
    digest     TEXT NOT NULL,
    pressed_at INTEGER NOT NULL
);
CREATE INDEX pressed_requests_ref ON pressed_requests (bot, ref);

ALTER TABLE wake_events ADD COLUMN pressed INTEGER NOT NULL DEFAULT 0;
-- given says that the turn of the event reached its bot.
ALTER TABLE wake_events ADD COLUMN given INTEGER NOT NULL DEFAULT 0;
-- quiet is a letter that wakes nobody: a result, or one of a status alone.
ALTER TABLE wake_events ADD COLUMN quiet INTEGER NOT NULL DEFAULT 0;
