-- What the owner keeps of a chat beside its messages (ADR-0413): the name
-- they gave it, and whether they archived it. A chat message of either side
-- takes an archived chat out of the archive.
CREATE TABLE chat_settings (
    participant TEXT PRIMARY KEY REFERENCES participants (id) ON DELETE CASCADE,
    name TEXT NOT NULL DEFAULT '',
    archived INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TRIGGER chat_unarchives AFTER INSERT ON messages
WHEN (NEW.kind = 'chat' OR NEW.result = 1) AND NEW.state = 'sent'
    AND (NEW.sender = 'owner' OR NEW.recipient = 'owner')
BEGIN
    UPDATE chat_settings SET archived = 0
    WHERE participant = CASE WHEN NEW.sender = 'owner' THEN NEW.recipient ELSE NEW.sender END;
END;

-- Deleting messages looks for what answers each of them.
CREATE INDEX messages_replied_to ON messages (replied_to);
