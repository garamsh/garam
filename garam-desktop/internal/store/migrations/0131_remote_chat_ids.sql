-- A bot has several chats with its owner (ADR-0505): what is kept for
-- the other devices of a chat goes by the chat and no more by its bot.
-- The chats there were are each bot's first, which has the bot's ID.
ALTER TABLE remote_chats RENAME COLUMN bot TO chat;
ALTER TABLE remote_items RENAME COLUMN bot TO chat;

ALTER TABLE remote_said ADD COLUMN chat TEXT NOT NULL DEFAULT '';
UPDATE remote_said SET chat = bot;

-- The random ID the devices know a bot or a chat by. bot is the bot or
-- the chat's bot, and chat is empty for a bot's.
CREATE TABLE remote_named (
    id   TEXT NOT NULL PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('bot', 'chat')),
    bot  TEXT NOT NULL,
    chat TEXT NOT NULL,
    UNIQUE (kind, bot, chat)
) STRICT;
INSERT INTO remote_named (id, kind, bot, chat)
    SELECT id, kind, bot, CASE kind WHEN 'chat' THEN bot ELSE '' END FROM remote_names;
DROP TABLE remote_names;
ALTER TABLE remote_named RENAME TO remote_names;

-- A name says what was said in its chat, so the other devices are told it
-- by when it was given. One given before this is not told to them.
ALTER TABLE chats ADD COLUMN named_at INTEGER NOT NULL DEFAULT 0;

CREATE TRIGGER chats_named_made AFTER INSERT ON chats
WHEN NEW.name <> ''
BEGIN
    UPDATE chats SET named_at = CAST(unixepoch('subsec') * 1000 AS INTEGER) WHERE id = NEW.id;
END;

CREATE TRIGGER chats_named AFTER UPDATE OF name ON chats
WHEN NEW.name IS NOT OLD.name
BEGIN
    UPDATE chats SET named_at = CAST(unixepoch('subsec') * 1000 AS INTEGER) WHERE id = NEW.id;
END;
