-- Whether the bot given a connector asks before a call of it that is no
-- certain read (ADR-0483). It is kept on the grant, so a connector taken
-- back and given again is "always allow", as one already given is.
ALTER TABLE grants ADD COLUMN asks INTEGER NOT NULL DEFAULT 0;

-- A turn can ask several calls, so the one open question to a
-- conversation leaves them out, as it does held sends.
DROP INDEX cards_open;
CREATE UNIQUE INDEX cards_open ON cards (bot) WHERE state = 'open' AND kind NOT IN ('send', 'call');
