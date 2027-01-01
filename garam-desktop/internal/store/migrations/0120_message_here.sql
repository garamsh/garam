-- Whether the owner gave the message in the chat of the app on this PC,
-- which lets the task it starts use the bot's screen. None before this
-- is taken as one.
ALTER TABLE messages ADD COLUMN here INTEGER NOT NULL DEFAULT 0;
