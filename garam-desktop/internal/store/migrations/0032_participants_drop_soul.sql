-- A bot's SOUL is the Bot's persona.soul at the place, read and written
-- through Describe and UpdateBot (bot ADR 0074 decision 5). The hub's
-- copy was read nowhere and went stale on the first edit.
ALTER TABLE participants DROP COLUMN soul;
