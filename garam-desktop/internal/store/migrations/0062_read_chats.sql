-- The owner's chats now count what is unread. What came before the
-- count was shown in the chat as it came, so it starts as read.
UPDATE messages SET read = 1 WHERE kind = 'chat' AND recipient = 'owner';
