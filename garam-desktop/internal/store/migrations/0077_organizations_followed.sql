-- The list of organizations follows the signed-in account's (ADR-0434).
--
-- held marks a registration ended by the owner taking the organization
-- off this PC, which an earlier release offered. The list brings that
-- organization back, and the bot stays cut off until its owner starts
-- it. It is decided here, once: no later release can end one so. A
-- choice kept for a seat of such an organization is dropped, for the
-- same answer would otherwise be sent again by itself.
ALTER TABLE registered_bots ADD COLUMN held INTEGER NOT NULL DEFAULT 0;
UPDATE registered_bots SET held = 1
    WHERE state = 'ended' AND bot IS NOT NULL
    AND organization NOT IN (SELECT id FROM organizations);
DELETE FROM seat_choices WHERE organization NOT IN (SELECT id FROM organizations);

-- aside marks a registration with no seat ended because its organization
-- left the list, which another account signing in does too. It connects
-- again once garam answers it active.
ALTER TABLE registered_bots ADD COLUMN aside INTEGER NOT NULL DEFAULT 0;

-- The organizations a person chose, in the order last chosen, kept past
-- their leaving the list.
CREATE TABLE organization_used (
    organization TEXT PRIMARY KEY,
    used INTEGER NOT NULL
) STRICT;
INSERT INTO organization_used (organization, used)
    SELECT organization, 1 FROM current_organization WHERE organization IS NOT NULL;

-- confirmed is 0 from a sign-in or a sign-out until the account's list
-- is read, while what is kept may be another account's.
CREATE TABLE organization_list (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    confirmed INTEGER NOT NULL
) STRICT;
INSERT INTO organization_list (id, confirmed) VALUES (1, 1);
