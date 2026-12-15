-- Chat is between a person and a bot, bots message each other through
-- the Inbox, and the PC grants nothing because two bots share it
-- (ADR-0321).
--
-- The bot-to-bot switch goes: no rule reads it. The grants for one bot
-- to chat with or wake another go too, since a bot's chat or wake to a
-- bot is denied whatever it holds; a bot's grant to message another
-- stays, the one way one bot reaches another.
ALTER TABLE settings DROP COLUMN bot_to_bot;

DELETE FROM grants
WHERE action IN ('chat.send', 'wake')
  AND principal IN (SELECT id FROM participants WHERE kind = 'bot')
  AND resource IN (SELECT id FROM participants WHERE kind = 'bot');

-- A bot's chat to a bot that waits for the owner's answer would wake
-- nobody now, so it is refused; a task one bot gave another and no
-- daemon took up yet fails. One a daemon already runs ends as before,
-- its result going back as mail.
UPDATE messages SET state = 'refused'
WHERE state = 'held' AND kind = 'chat'
  AND sender IN (SELECT id FROM participants WHERE kind = 'bot')
  AND recipient IN (SELECT id FROM participants WHERE kind = 'bot');

UPDATE tasks SET state = 'failed'
WHERE state = 'pending'
  AND message IN (SELECT id FROM messages WHERE sender IN (SELECT id FROM participants WHERE kind = 'bot'));

-- Where a message's sender stands to the recipient's organization, as
-- the message server marked it: in_org, out_of_org or unknown, and
-- empty for a message the hub keeps that no server marked.
ALTER TABLE messages ADD COLUMN standing TEXT NOT NULL DEFAULT ''
	CHECK (standing IN ('', 'in_org', 'out_of_org', 'unknown'));
