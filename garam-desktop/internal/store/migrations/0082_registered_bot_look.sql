-- How an organization was last told a registered bot is drawn, as the
-- JSON of its parts. Empty is a bot it was not told of.
ALTER TABLE registered_bots ADD COLUMN look TEXT NOT NULL DEFAULT '';
