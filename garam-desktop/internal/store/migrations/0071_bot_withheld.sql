-- What of the owner's connectors and secrets was taken from a
-- registered bot and they have not been shown to have seen (ADR-0394
-- decision 7), as a JSON array.
ALTER TABLE registered_bots ADD COLUMN withheld TEXT NOT NULL DEFAULT '[]';
