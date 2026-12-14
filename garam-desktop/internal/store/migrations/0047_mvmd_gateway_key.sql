-- The path of the gateway key's public half that mvmd's setup gave
-- garam (ADR-0297), which the hub seals each HTTP secret to; empty for a
-- setup that gave none. A path, not a key.
ALTER TABLE mvmd_host ADD COLUMN gateway_key TEXT NOT NULL DEFAULT '';
