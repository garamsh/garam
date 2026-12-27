-- The number each change of a chat has (ADR-0447 section 4.4). One row
-- names one thing and holds the number of its latest change; a change
-- replaces the row, so the number rises and is never used again. gone
-- says the thing is no longer part of a chat, and its row stays for a
-- reader that still holds it. A later kind of thing is a later value of
-- kind, numbered in the same sequence. side_a and side_b are the IDs of
-- the two sides of the chat the thing is in, side_a the lesser, so that
-- a thing gone still says whose chat it was. No words, name or title of
-- the thing are kept here.
CREATE TABLE changes (
    number INTEGER PRIMARY KEY AUTOINCREMENT,
    kind   TEXT NOT NULL,
    item   TEXT NOT NULL,
    gone   INTEGER NOT NULL DEFAULT 0,
    side_a TEXT NOT NULL,
    side_b TEXT NOT NULL,
    UNIQUE (kind, item)
) STRICT;

-- One chat's changes are read by themselves.
CREATE INDEX changes_of_chat ON changes (side_a, side_b, number);

-- What there is already, so that a read from 0 reaches all of it.
INSERT INTO changes (kind, item, side_a, side_b)
SELECT 'message', id, min(sender, recipient), max(sender, recipient) FROM messages
WHERE (kind = 'chat' OR result = 1) AND state = 'sent' ORDER BY seq;
INSERT INTO changes (kind, item, side_a, side_b)
SELECT 'work', t.message, min(m.sender, m.recipient), max(m.sender, m.recipient)
FROM tasks t JOIN messages m ON m.id = t.message ORDER BY m.seq;
INSERT INTO changes (kind, item, side_a, side_b)
SELECT 'chat', participant, min('owner', participant), max('owner', participant)
FROM chat_settings WHERE name <> '' OR archived <> 0;
INSERT INTO changes (kind, item, gone, side_a, side_b)
SELECT 'card', id, deferred <> 0, min('owner', bot), max('owner', bot)
FROM cards ORDER BY asked_at, rowid;

-- Triggers number the changes, so that no path that writes, of this
-- version or of one before it, leaves a change without a number. Each
-- drops the thing's row and adds it anew, rather than OR REPLACE, which
-- the conflict clause of the statement that fired it would override. A
-- migration that rebuilds one of these tables makes its triggers again.

CREATE TRIGGER changes_message_added AFTER INSERT ON messages
WHEN (NEW.kind = 'chat' OR NEW.result = 1) AND NEW.state = 'sent'
BEGIN
    DELETE FROM changes WHERE kind = 'message' AND item = NEW.id;
    INSERT INTO changes (kind, item, side_a, side_b)
    VALUES ('message', NEW.id,
        min(NEW.sender, NEW.recipient), max(NEW.sender, NEW.recipient));
END;

CREATE TRIGGER changes_message_changed
AFTER UPDATE OF body, replied_to, state, read, card ON messages
WHEN (NEW.kind = 'chat' OR NEW.result = 1) AND NEW.state = 'sent' AND (
    NEW.body IS NOT OLD.body OR NEW.replied_to IS NOT OLD.replied_to OR
    NEW.state IS NOT OLD.state OR NEW.read IS NOT OLD.read OR NEW.card IS NOT OLD.card)
BEGIN
    DELETE FROM changes WHERE kind = 'message' AND item = NEW.id;
    INSERT INTO changes (kind, item, side_a, side_b)
    VALUES ('message', NEW.id,
        min(NEW.sender, NEW.recipient), max(NEW.sender, NEW.recipient));
END;

CREATE TRIGGER changes_message_deleted AFTER DELETE ON messages
WHEN (OLD.kind = 'chat' OR OLD.result = 1) AND OLD.state = 'sent'
BEGIN
    DELETE FROM changes WHERE kind = 'message' AND item = OLD.id;
    INSERT INTO changes (kind, item, gone, side_a, side_b)
    VALUES ('message', OLD.id, 1,
        min(OLD.sender, OLD.recipient), max(OLD.sender, OLD.recipient));
END;

CREATE TRIGGER changes_work_added AFTER INSERT ON tasks
BEGIN
    DELETE FROM changes WHERE kind = 'work' AND item = NEW.message;
    INSERT INTO changes (kind, item, side_a, side_b)
    SELECT 'work', id, min(sender, recipient), max(sender, recipient)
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
    INSERT INTO changes (kind, item, side_a, side_b)
    SELECT 'work', id, min(sender, recipient), max(sender, recipient)
    FROM messages WHERE id = NEW.message;
END;

CREATE TRIGGER changes_work_deleted AFTER DELETE ON tasks
BEGIN
    DELETE FROM changes WHERE kind = 'work' AND item = OLD.message;
    INSERT INTO changes (kind, item, gone, side_a, side_b)
    SELECT 'work', id, 1, min(sender, recipient), max(sender, recipient)
    FROM messages WHERE id = OLD.message;
END;

-- A message of a chat says how its task stands.
CREATE TRIGGER changes_message_task_changed
AFTER UPDATE OF state, reason, moved_to, restarted, began, would_forget ON tasks
WHEN (NEW.state IS NOT OLD.state OR NEW.reason IS NOT OLD.reason OR
    NEW.moved_to IS NOT OLD.moved_to OR NEW.restarted IS NOT OLD.restarted OR
    NEW.began IS NOT OLD.began OR NEW.would_forget IS NOT OLD.would_forget)
    AND EXISTS (SELECT 1 FROM messages WHERE id = NEW.message
        AND (kind = 'chat' OR result = 1) AND state = 'sent')
BEGIN
    DELETE FROM changes WHERE kind = 'message' AND item = NEW.message;
    INSERT INTO changes (kind, item, side_a, side_b)
    SELECT 'message', id, min(sender, recipient), max(sender, recipient)
    FROM messages WHERE id = NEW.message;
END;

-- Settings are inserted as none and then updated.
CREATE TRIGGER changes_chat_changed AFTER UPDATE OF name, archived ON chat_settings
WHEN NEW.name IS NOT OLD.name OR NEW.archived IS NOT OLD.archived
BEGIN
    DELETE FROM changes WHERE kind = 'chat' AND item = NEW.participant;
    INSERT INTO changes (kind, item, side_a, side_b)
    VALUES ('chat', NEW.participant,
        min('owner', NEW.participant), max('owner', NEW.participant));
END;

-- Dropped settings are a change back to none, not a thing gone.
CREATE TRIGGER changes_chat_dropped AFTER DELETE ON chat_settings
WHEN OLD.name <> '' OR OLD.archived <> 0
BEGIN
    DELETE FROM changes WHERE kind = 'chat' AND item = OLD.participant;
    INSERT INTO changes (kind, item, side_a, side_b)
    VALUES ('chat', OLD.participant,
        min('owner', OLD.participant), max('owner', OLD.participant));
END;

CREATE TRIGGER changes_card_added AFTER INSERT ON cards
BEGIN
    DELETE FROM changes WHERE kind = 'card' AND item = NEW.id;
    INSERT INTO changes (kind, item, side_a, side_b)
    VALUES ('card', NEW.id, min('owner', NEW.bot), max('owner', NEW.bot));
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
    INSERT INTO changes (kind, item, gone, side_a, side_b)
    VALUES ('card', NEW.id, NEW.deferred <> 0,
        min('owner', NEW.bot), max('owner', NEW.bot));
END;

CREATE TRIGGER changes_card_deleted AFTER DELETE ON cards
BEGIN
    DELETE FROM changes WHERE kind = 'card' AND item = OLD.id;
    INSERT INTO changes (kind, item, gone, side_a, side_b)
    VALUES ('card', OLD.id, 1, min('owner', OLD.bot), max('owner', OLD.bot));
END;
