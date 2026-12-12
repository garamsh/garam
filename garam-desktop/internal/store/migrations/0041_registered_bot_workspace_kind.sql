-- The kind of workspace the owner chose for the bot a registration makes
-- (ADR-0253, #2798). Empty follows the PC's default, as before.
ALTER TABLE registered_bots ADD COLUMN workspace_kind TEXT NOT NULL DEFAULT '';
