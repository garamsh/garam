-- The organizations of every item of a kind are read in one query,
-- ordered by item, for the lists to show the organization of a mail or a
-- document (ADR-0270). The primary key leads with the bot, so this index
-- leads with the kind and holds the whole answer.
CREATE INDEX bot_material_kind ON bot_material (kind, item, organization);
