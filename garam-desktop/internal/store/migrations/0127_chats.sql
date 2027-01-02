-- The chats of a bot with its owner (ADR-0505 decisions 1 to 7). The
-- first chat of a bot has the bot's ID; another has an ID of its own and
-- a Bot of its own at the daemon, which side_bot names. Times are in
-- milliseconds, 0 for none.
CREATE TABLE chats (
    id           TEXT PRIMARY KEY,
    bot          TEXT NOT NULL REFERENCES participants (id) ON DELETE CASCADE,
    first        INTEGER NOT NULL,
    name         TEXT NOT NULL DEFAULT '',
    named_by     TEXT NOT NULL DEFAULT '' CHECK (named_by IN ('', 'message', 'bot', 'owner')),
    archived     INTEGER NOT NULL DEFAULT 0,
    side_bot     TEXT NOT NULL DEFAULT '',
    -- The name of the conversation the bot's engine continues for the chat,
    -- random and the PC's own, empty until its first turn.
    conversation TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL,
    turned_at    INTEGER NOT NULL DEFAULT 0,
    CHECK (first = (id = bot))
) STRICT;

-- The calls of the organization that a chat asked for and a person is
-- yet to allow, so that their answers are turns of that chat.
CREATE TABLE chat_calls (
    call TEXT PRIMARY KEY,
    chat TEXT NOT NULL REFERENCES chats (id) ON DELETE CASCADE
);

CREATE INDEX chats_of_bot ON chats (bot);
CREATE UNIQUE INDEX chats_side_bot ON chats (side_bot) WHERE side_bot <> '';

-- Every chat there is becomes its bot's first one.
INSERT INTO chats (id, bot, first, name, named_by, archived, conversation, created_at)
SELECT p.id, p.id, 1,
    COALESCE(s.name, ''), CASE WHEN COALESCE(s.name, '') <> '' THEN 'owner' ELSE '' END,
    COALESCE(s.archived, 0), COALESCE(c.name, ''),
    COALESCE((SELECT MIN(m.sent_at) FROM messages m
        WHERE (m.sender = 'owner' AND m.recipient = p.id) OR (m.sender = p.id AND m.recipient = 'owner')), 0)
FROM participants p
LEFT JOIN chat_settings s ON s.participant = p.id
LEFT JOIN chat_conversations c ON c.bot = p.id
WHERE p.id <> 'owner' AND (s.participant IS NOT NULL OR c.bot IS NOT NULL OR EXISTS (
    SELECT 1 FROM messages m WHERE (m.kind = 'chat' OR m.result = 1) AND
        ((m.sender = 'owner' AND m.recipient = p.id) OR (m.sender = p.id AND m.recipient = 'owner'))));

-- The chat a message is in, null for one that is in none: mail, what bots
-- chat to each other, and the line of the work a bot was given.
ALTER TABLE messages ADD COLUMN chat TEXT REFERENCES chats (id);
UPDATE messages SET chat = CASE WHEN sender = 'owner' THEN recipient ELSE sender END
WHERE (kind = 'chat' OR result = 1) AND (sender = 'owner') <> (recipient = 'owner');
CREATE INDEX messages_of_chat ON messages (chat, seq);

-- The lane a task runs in: the side Bot of its chat, and the bot itself
-- for the first chat. A lane has one task at a time.
ALTER TABLE tasks ADD COLUMN lane TEXT NOT NULL DEFAULT '';
UPDATE tasks SET lane = bot;
DROP INDEX one_given_task;
CREATE UNIQUE INDEX one_given_task ON tasks (lane) WHERE state = 'given';

-- A card is in a chat, and a chat has one open question.
ALTER TABLE cards ADD COLUMN chat TEXT NOT NULL DEFAULT '';
UPDATE cards SET chat = bot;
DROP INDEX cards_open;
CREATE UNIQUE INDEX cards_open ON cards (chat) WHERE state = 'open' AND kind NOT IN ('send', 'call');

-- A change says which chat it is in, empty for none.
ALTER TABLE changes ADD COLUMN chat TEXT NOT NULL DEFAULT '';
UPDATE changes SET chat = COALESCE(
    CASE kind
        WHEN 'message' THEN (SELECT m.chat FROM messages m WHERE m.id = changes.item)
        WHEN 'work' THEN (SELECT m.chat FROM messages m WHERE m.id = changes.item)
        WHEN 'card' THEN (SELECT c.chat FROM cards c WHERE c.id = changes.item)
        ELSE item
    END,
    CASE WHEN side_a = 'owner' THEN side_b WHEN side_b = 'owner' THEN side_a END,
    '');
CREATE INDEX changes_in_chat ON changes (chat, number);

DROP TRIGGER chat_unarchives;
DROP TRIGGER changes_chat_changed;
DROP TRIGGER changes_chat_dropped;
DROP TABLE chat_settings;
DROP TABLE chat_conversations;

-- A message of a chat takes it out of the archive.
CREATE TRIGGER chat_unarchives AFTER INSERT ON messages
WHEN NEW.chat IS NOT NULL AND NEW.state = 'sent'
BEGIN
    UPDATE chats SET archived = 0 WHERE id = NEW.chat;
END;

-- The change triggers again, each saying the chat.
DROP TRIGGER changes_message_added;
DROP TRIGGER changes_message_changed;
DROP TRIGGER changes_message_deleted;
DROP TRIGGER changes_work_added;
DROP TRIGGER changes_work_changed;
DROP TRIGGER changes_work_deleted;
DROP TRIGGER changes_message_task_changed;
DROP TRIGGER changes_card_added;
DROP TRIGGER changes_card_changed;
DROP TRIGGER changes_card_deleted;

CREATE TRIGGER changes_message_added AFTER INSERT ON messages
WHEN (NEW.kind = 'chat' OR NEW.result = 1) AND NEW.state = 'sent'
BEGIN
    DELETE FROM changes WHERE kind = 'message' AND item = NEW.id;
    INSERT INTO changes (kind, item, side_a, side_b, chat)
    VALUES ('message', NEW.id,
        min(NEW.sender, NEW.recipient), max(NEW.sender, NEW.recipient), COALESCE(NEW.chat, ''));
END;

CREATE TRIGGER changes_message_changed
AFTER UPDATE OF body, replied_to, state, read, card ON messages
WHEN (NEW.kind = 'chat' OR NEW.result = 1) AND NEW.state = 'sent' AND (
    NEW.body IS NOT OLD.body OR NEW.replied_to IS NOT OLD.replied_to OR
    NEW.state IS NOT OLD.state OR NEW.read IS NOT OLD.read OR NEW.card IS NOT OLD.card)
BEGIN
    DELETE FROM changes WHERE kind = 'message' AND item = NEW.id;
    INSERT INTO changes (kind, item, side_a, side_b, chat)
    VALUES ('message', NEW.id,
        min(NEW.sender, NEW.recipient), max(NEW.sender, NEW.recipient), COALESCE(NEW.chat, ''));
END;

CREATE TRIGGER changes_message_deleted AFTER DELETE ON messages
WHEN (OLD.kind = 'chat' OR OLD.result = 1) AND OLD.state = 'sent'
BEGIN
    DELETE FROM changes WHERE kind = 'message' AND item = OLD.id;
    INSERT INTO changes (kind, item, gone, side_a, side_b, chat)
    VALUES ('message', OLD.id, 1,
        min(OLD.sender, OLD.recipient), max(OLD.sender, OLD.recipient), COALESCE(OLD.chat, ''));
END;

CREATE TRIGGER changes_work_added AFTER INSERT ON tasks
BEGIN
    DELETE FROM changes WHERE kind = 'work' AND item = NEW.message;
    INSERT INTO changes (kind, item, side_a, side_b, chat)
    SELECT 'work', id, min(sender, recipient), max(sender, recipient), COALESCE(chat, '')
    FROM messages WHERE id = NEW.message;
END;

CREATE TRIGGER changes_work_changed
AFTER UPDATE OF state, stop, started_at, ended_at, news_at, work_name, work_done, work_total, steps_total ON tasks
WHEN NEW.state IS NOT OLD.state OR NEW.stop IS NOT OLD.stop OR
    NEW.started_at IS NOT OLD.started_at OR NEW.ended_at IS NOT OLD.ended_at OR
    NEW.news_at IS NOT OLD.news_at OR NEW.work_name IS NOT OLD.work_name OR
    NEW.work_done IS NOT OLD.work_done OR NEW.work_total IS NOT OLD.work_total OR
    NEW.steps_total IS NOT OLD.steps_total
BEGIN
    DELETE FROM changes WHERE kind = 'work' AND item = NEW.message;
    INSERT INTO changes (kind, item, side_a, side_b, chat)
    SELECT 'work', id, min(sender, recipient), max(sender, recipient), COALESCE(chat, '')
    FROM messages WHERE id = NEW.message;
END;

CREATE TRIGGER changes_work_deleted AFTER DELETE ON tasks
BEGIN
    DELETE FROM changes WHERE kind = 'work' AND item = OLD.message;
    INSERT INTO changes (kind, item, gone, side_a, side_b, chat)
    SELECT 'work', id, 1, min(sender, recipient), max(sender, recipient), COALESCE(chat, '')
    FROM messages WHERE id = OLD.message;
END;

-- A message of a chat says how its task stands.
CREATE TRIGGER changes_message_task_changed
AFTER UPDATE OF state, reason, moved_to, restarted, began, would_forget, stopped_for_memory ON tasks
WHEN (NEW.state IS NOT OLD.state OR NEW.reason IS NOT OLD.reason OR
    NEW.moved_to IS NOT OLD.moved_to OR NEW.restarted IS NOT OLD.restarted OR
    NEW.began IS NOT OLD.began OR NEW.would_forget IS NOT OLD.would_forget OR
    NEW.stopped_for_memory IS NOT OLD.stopped_for_memory)
    AND EXISTS (SELECT 1 FROM messages WHERE id = NEW.message
        AND (kind = 'chat' OR result = 1) AND state = 'sent')
BEGIN
    DELETE FROM changes WHERE kind = 'message' AND item = NEW.message;
    INSERT INTO changes (kind, item, side_a, side_b, chat)
    SELECT 'message', id, min(sender, recipient), max(sender, recipient), COALESCE(chat, '')
    FROM messages WHERE id = NEW.message;
END;

-- A first chat is there as soon as its bot is, so its own row says
-- nothing until the owner changes it; another chat is a change when made
-- and gone when deleted.
CREATE TRIGGER changes_chat_added AFTER INSERT ON chats
WHEN NEW.first = 0
BEGIN
    DELETE FROM changes WHERE kind = 'chat' AND item = NEW.id;
    INSERT INTO changes (kind, item, side_a, side_b, chat)
    VALUES ('chat', NEW.id, min('owner', NEW.bot), max('owner', NEW.bot), NEW.id);
END;

CREATE TRIGGER changes_chat_changed AFTER UPDATE OF name, archived ON chats
WHEN NEW.name IS NOT OLD.name OR NEW.archived IS NOT OLD.archived
BEGIN
    DELETE FROM changes WHERE kind = 'chat' AND item = NEW.id;
    INSERT INTO changes (kind, item, side_a, side_b, chat)
    VALUES ('chat', NEW.id, min('owner', NEW.bot), max('owner', NEW.bot), NEW.id);
END;

-- Dropping a first chat that had a name or was archived is a change back
-- to none, not a thing gone.
CREATE TRIGGER changes_chat_dropped AFTER DELETE ON chats
WHEN OLD.first = 0 OR OLD.name <> '' OR OLD.archived <> 0
BEGIN
    DELETE FROM changes WHERE kind = 'chat' AND item = OLD.id;
    INSERT INTO changes (kind, item, gone, side_a, side_b, chat)
    VALUES ('chat', OLD.id, OLD.first = 0, min('owner', OLD.bot), max('owner', OLD.bot), OLD.id);
END;

CREATE TRIGGER changes_card_added AFTER INSERT ON cards
BEGIN
    DELETE FROM changes WHERE kind = 'card' AND item = NEW.id;
    INSERT INTO changes (kind, item, side_a, side_b, chat)
    VALUES ('card', NEW.id, min('owner', NEW.bot), max('owner', NEW.bot), NEW.chat);
END;

-- effect and told are the PC's own, which no screen is answered.
CREATE TRIGGER changes_card_changed
AFTER UPDATE OF choices, facts, revision, state, answer, gone, unsent, deferred ON cards
WHEN NEW.choices IS NOT OLD.choices OR NEW.facts IS NOT OLD.facts OR
    NEW.revision IS NOT OLD.revision OR NEW.state IS NOT OLD.state OR
    NEW.answer IS NOT OLD.answer OR NEW.gone IS NOT OLD.gone OR
    NEW.unsent IS NOT OLD.unsent OR NEW.deferred IS NOT OLD.deferred
BEGIN
    DELETE FROM changes WHERE kind = 'card' AND item = NEW.id;
    INSERT INTO changes (kind, item, gone, side_a, side_b, chat)
    VALUES ('card', NEW.id, NEW.deferred <> 0,
        min('owner', NEW.bot), max('owner', NEW.bot), NEW.chat);
END;

CREATE TRIGGER changes_card_deleted AFTER DELETE ON cards
BEGIN
    DELETE FROM changes WHERE kind = 'card' AND item = OLD.id;
    INSERT INTO changes (kind, item, gone, side_a, side_b, chat)
    VALUES ('card', OLD.id, 1, min('owner', OLD.bot), max('owner', OLD.bot), OLD.chat);
END;
