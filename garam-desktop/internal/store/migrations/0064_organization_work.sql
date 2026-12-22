-- Whether a message is recorded as an organization's work: mail it
-- carried to the bot, or the owner's Check tasks now. An organization is
-- told a bot is working for those alone, and what was sent before this is
-- the owner's (ADR-0398 decision 6).
ALTER TABLE messages ADD COLUMN for_organization INTEGER NOT NULL DEFAULT 0;
