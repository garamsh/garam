-- Mail, held messages, wake chains and grant requests.
ALTER TABLE messages ADD COLUMN kind TEXT NOT NULL DEFAULT 'chat' CHECK (kind IN ('chat', 'mail'));
-- The group a message was addressed to, its recipient being the lead.
ALTER TABLE messages ADD COLUMN group_id TEXT NOT NULL DEFAULT '';
-- A held message waits for the owner, and its recipient has not received it.
ALTER TABLE messages ADD COLUMN state TEXT NOT NULL DEFAULT 'sent' CHECK (state IN ('sent', 'held', 'refused'));
-- The wake chain, named by the message that started it, and the depth of
-- what sent the message: a wake it causes is one deeper. The chain's
-- wakes are its tasks.
ALTER TABLE messages ADD COLUMN chain TEXT NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN depth INTEGER NOT NULL DEFAULT 0;
-- A task's result is no reply and no send of its sender's.
ALTER TABLE messages ADD COLUMN result INTEGER NOT NULL DEFAULT 0;
ALTER TABLE messages ADD COLUMN read INTEGER NOT NULL DEFAULT 0;

-- What the hub kept before is the owner's chat and the results of it.
UPDATE messages SET chain = COALESCE(replied_to, id), result = replied_to IS NOT NULL,
    depth = replied_to IS NOT NULL;

CREATE INDEX chain_messages ON messages (chain);

CREATE TABLE grant_requests (
    id        TEXT PRIMARY KEY,
    principal TEXT NOT NULL REFERENCES participants (id),
    action    TEXT NOT NULL CHECK (action = 'tool.call'),
    resource  TEXT NOT NULL,
    state     TEXT NOT NULL CHECK (state IN ('open', 'granted', 'refused')),
    asked_at  INTEGER NOT NULL
);

CREATE UNIQUE INDEX one_open_request ON grant_requests (principal, action, resource) WHERE state = 'open';
