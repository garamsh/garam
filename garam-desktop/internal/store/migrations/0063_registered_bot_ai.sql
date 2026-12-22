-- What the organization was last told a registered bot runs on, and
-- when, by garam's clock (ADR-0394 decision 19). An empty engine is a
-- bot it was not told of, an empty company one not known, and an empty
-- model the engine's own choice.
ALTER TABLE registered_bots ADD COLUMN ai_engine TEXT NOT NULL DEFAULT '';
ALTER TABLE registered_bots ADD COLUMN ai_company TEXT NOT NULL DEFAULT '';
ALTER TABLE registered_bots ADD COLUMN ai_model TEXT NOT NULL DEFAULT '';
ALTER TABLE registered_bots ADD COLUMN ai_told_at INTEGER;
