-- The owner's own bot is no longer shown to an organization: the only bot
-- an organization sees is a registered one (ADR-0268, #2799). Nothing
-- reads organizations.representative any more; its stored choices are
-- cleared so that no row holds a reference to a bot that is retired
-- later. SQLite cannot drop a column that carries a foreign key without
-- rebuilding the table and everything that references it, so the
-- empty column stays.
UPDATE organizations SET representative = NULL;
