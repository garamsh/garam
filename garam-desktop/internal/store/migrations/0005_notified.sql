-- Whether the person was told of a reply (ADR-0219 decision 11).
ALTER TABLE messages ADD COLUMN notified INTEGER NOT NULL DEFAULT 0;
-- Replies kept before this are in the conversation already.
UPDATE messages SET notified = 1 WHERE result = 1;
CREATE INDEX unnotified_replies ON messages (seq) WHERE result = 1 AND kind = 'chat' AND notified = 0;
