-- The name of the conversation the owner's chat with a bot is, random and
-- the PC's own: the bot's engine continues one conversation for it. A chat
-- that is deleted takes its name with it, so the next one resumes nothing.
CREATE TABLE chat_conversations (
    bot TEXT PRIMARY KEY REFERENCES participants (id) ON DELETE CASCADE,
    name TEXT NOT NULL UNIQUE
) STRICT;

-- The conversation a message was given as a turn of, empty for one of its
-- own; whether the bot forgets words of the chat if the conversation begins
-- anew with it; and whether it did begin with it.
ALTER TABLE tasks ADD COLUMN conversation TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN would_forget INTEGER NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN began INTEGER NOT NULL DEFAULT 0;
