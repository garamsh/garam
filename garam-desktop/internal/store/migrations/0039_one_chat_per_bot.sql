-- A bot has one chat with the owner (ADR-0265). The messages a topic
-- thread kept are in that chat now, in the order they were sent; the
-- threads and the column that placed a message in one are gone.
DROP INDEX messages_in_a_thread;
ALTER TABLE messages DROP COLUMN thread;
DROP TABLE threads;
-- A tool use was kept under its bot and thread; now under its bot.
UPDATE tool_uses SET scope = bot || char(0);
