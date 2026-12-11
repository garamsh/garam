-- A bot's own chat to a person is told of once, as a reply and a
-- hand-off are (ADR-0219 decision 10). The chats kept before this are
-- in the conversation already.
UPDATE messages SET notified = 1 WHERE kind = 'chat' AND result = 0 AND item = '';
DROP INDEX unnotified_replies;
DROP INDEX unnotified_hand_offs;
CREATE INDEX unnotified_chats ON messages (seq) WHERE kind = 'chat' AND state = 'sent' AND notified = 0;
