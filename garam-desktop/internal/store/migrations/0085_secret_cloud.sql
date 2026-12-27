-- Which cloud a model key is of, empty for one the owner typed in (bot ADR
-- 0137). A version before it reads the key by its provider, whose value
-- its keyring does not hold, and has the bots wait.
ALTER TABLE secrets ADD COLUMN cloud TEXT NOT NULL DEFAULT '';
