-- A hosted bot's organization record is named for what it is: the
-- GRN of the bot record the acceptance created (#2161), not an agent.
ALTER TABLE hosted_bots RENAME COLUMN agent TO record;
