-- A registered bot fills a seat of its organization (ADR-0394). seat is
-- the seat's identifier, empty for a registration garam has not yet
-- answered as a seat. personal is the owner's bot it is shown as one
-- with, whose workspace it does not share. paused says why this PC does
-- not carry for the bot, empty where it does.
ALTER TABLE registered_bots ADD COLUMN seat TEXT NOT NULL DEFAULT '';
ALTER TABLE registered_bots ADD COLUMN personal TEXT NOT NULL DEFAULT '';
ALTER TABLE registered_bots ADD COLUMN paused TEXT NOT NULL DEFAULT '' CHECK (paused IN ('', 'elsewhere', 'developer_mode'));

-- What the owner chose to fill a seat with, kept before garam is
-- answered so that an answer cut short is finished by the same request
-- (ADR-0394 decision 6). request is the organization's request, or the
-- empty string for a bot the owner brought to this PC.
CREATE TABLE seat_choices (
    organization TEXT NOT NULL,
    seat TEXT NOT NULL,
    request TEXT NOT NULL,
    version INTEGER NOT NULL,
    engine TEXT NOT NULL,
    model TEXT NOT NULL,
    account TEXT NOT NULL,
    workspace_kind TEXT NOT NULL,
    personal TEXT NOT NULL,
    -- bot_key names the bot made of the choice before it is made, so
    -- that a stop between making and keeping it makes no second one.
    bot_key TEXT NOT NULL,
    PRIMARY KEY (organization, seat)
) STRICT;
