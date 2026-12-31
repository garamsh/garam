-- Whether the bot given a connector asks before a call of it that is no
-- certain read (ADR-0483). It is kept on the grant, so a connector taken
-- back and given again is "always allow", as one already given is.
ALTER TABLE grants ADD COLUMN asks INTEGER NOT NULL DEFAULT 0;

-- A turn can ask several calls, so the one open question to a
-- conversation leaves them out, as it does held sends.
DROP INDEX cards_open;
CREATE UNIQUE INDEX cards_open ON cards (bot) WHERE state = 'open' AND kind NOT IN ('send', 'call');

-- ended_at is when a card was taken back, and told_in the message that
-- told the bot of a card: what a call was answered with is deleted by
-- them.
ALTER TABLE cards ADD COLUMN ended_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE cards ADD COLUMN told_in TEXT NOT NULL DEFAULT '';

-- A value that changes each time a person adds a connector or signs in
-- to it, so a call asked before that is not made after.
ALTER TABLE connectors ADD COLUMN connected TEXT NOT NULL DEFAULT '';
