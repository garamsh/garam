-- What a bot's lead may not pick for its workers (ADR-0505 decision 15):
-- a secret, a connector, or a connection of its organization whose
-- switch "Give to workers too" is off. A switch is on at first, so only
-- those turned off are kept.
CREATE TABLE bot_worker_items (
    bot  TEXT NOT NULL REFERENCES participants (id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('secret', 'connector', 'connection')),
    item TEXT NOT NULL,
    PRIMARY KEY (bot, kind, item)
) STRICT;

-- A switch goes with its grant, by whatever way the grant goes, so one
-- given again starts on. A connection has no grant on this PC. A later
-- migration that makes grants anew makes this trigger anew.
CREATE TRIGGER grants_drop_worker_item AFTER DELETE ON grants
WHEN OLD.action IN ('secret.use', 'tool.call') BEGIN
    DELETE FROM bot_worker_items WHERE bot = OLD.principal AND item = OLD.resource
        AND kind = CASE OLD.action WHEN 'secret.use' THEN 'secret' ELSE 'connector' END;
END;
