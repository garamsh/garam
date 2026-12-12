-- The owner's own bot is no longer shown to an organization: the only bot
-- an organization sees is a registered one (ADR-0268, #2799).
--
-- organization_bots held the owner's own bots put there by the retired
-- SetRegistered, beside the registered bots the handshake tags (ADR-0258).
-- Only the rows a registration backs stay; the others are deleted, so that
-- no organization lists a bot of the owner's after the upgrade. The bot
-- itself, its chats and its memory are not touched.
DELETE FROM organization_bots
WHERE NOT EXISTS (
    SELECT 1 FROM registered_bots r
    WHERE r.organization = organization_bots.organization
      AND r.bot = organization_bots.bot
      AND r.state = 'active'
);

-- Nothing reads organizations.representative any more; its stored choices
-- are cleared. SQLite cannot drop a column that carries a foreign key
-- without rebuilding the table and everything that references it, so the
-- empty column stays.
UPDATE organizations SET representative = NULL;
