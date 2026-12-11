-- How a bot is drawn, as the page wrote it (#2460). Empty for a bot
-- nobody decorated, which the page draws by its identifier.
ALTER TABLE participants ADD COLUMN look TEXT NOT NULL DEFAULT '';
