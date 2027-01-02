-- What a card's question holds beside its words (ADR-0520): the situation
-- the person decides from, and whether they may take more than one choice.
ALTER TABLE cards ADD COLUMN context TEXT NOT NULL DEFAULT '';
ALTER TABLE cards ADD COLUMN multiple INTEGER NOT NULL DEFAULT 0;
