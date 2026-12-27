-- The other device of the owner's that a card was answered on, by its
-- name, and the press there, by which one that comes again is known
-- (ADR-0447). Both are empty for an answer on this PC.
ALTER TABLE cards ADD COLUMN device TEXT NOT NULL DEFAULT '';
ALTER TABLE cards ADD COLUMN press TEXT NOT NULL DEFAULT '';

-- The bots that a word to a device names besides that of its chat, as a
-- JSON list, so that it is taken back with any of them.
ALTER TABLE remote_outbox ADD COLUMN names TEXT NOT NULL DEFAULT '[]';
