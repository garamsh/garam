-- The bots that may ask a bot that runs without isolation (ADR-0451
-- decision 13): empty until the owner adds one, and by_itself is set
-- where the owner lets that one's requests start by themselves.
CREATE TABLE bot_askers (
    bot       TEXT NOT NULL,
    asker     TEXT NOT NULL,
    by_itself INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (bot, asker)
);

-- The requests of such a bot's askers that were started: the message, or
-- the page of the task, by its ID, and who started it. The bot is read
-- the words of no other in it.
CREATE TABLE started_requests (
    bot   TEXT NOT NULL,
    ref   TEXT NOT NULL,
    asker TEXT NOT NULL,
    PRIMARY KEY (bot, ref, asker)
);

-- Kept by the database, so that an earlier version of the app, which
-- knows neither table, leaves none of a deleted bot's for one made later
-- under its ID.
CREATE TRIGGER participants_forget_askers AFTER DELETE ON participants BEGIN
    DELETE FROM bot_askers WHERE bot = OLD.id OR asker = OLD.id;
    DELETE FROM started_requests WHERE bot = OLD.id OR asker = OLD.id;
END;
