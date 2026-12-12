-- The organization of each mail, chat message and document a bot has
-- handled, so that the notice of several organizations' material counts
-- them and not only the orders delivered (ADR-0262). One row per bot and
-- item; the organization is the one the item came from when it was
-- handled.
CREATE TABLE bot_material (
    bot TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('mail', 'chat', 'document')),
    item TEXT NOT NULL,
    organization TEXT NOT NULL,
    handled_at INTEGER NOT NULL,
    PRIMARY KEY (bot, kind, item, organization)
) STRICT;

CREATE INDEX bot_material_organization ON bot_material (bot, organization);
