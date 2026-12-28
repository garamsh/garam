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
-- the page of the task, by its ID. The bot is read no other.
CREATE TABLE started_requests (
    bot TEXT NOT NULL,
    ref TEXT NOT NULL,
    PRIMARY KEY (bot, ref)
);
