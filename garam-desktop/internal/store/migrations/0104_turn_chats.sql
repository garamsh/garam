-- What a bot chatted to the owner in a turn, by the message of its
-- task, so that a final answer in the same words is kept once.
CREATE TABLE turn_chats (
    message TEXT PRIMARY KEY REFERENCES messages (id) ON DELETE CASCADE,
    task    TEXT NOT NULL
);
CREATE INDEX turn_chats_task ON turn_chats (task);
