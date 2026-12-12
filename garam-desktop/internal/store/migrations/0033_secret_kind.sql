-- What a secret is (ADR-0247): a model key, an http secret or another.
-- A secret kept before this is an http secret, as every one was. A model
-- key has its provider, the models it allows and the owner's own limits
-- for their bot; zero is no limit.
ALTER TABLE secrets ADD COLUMN kind TEXT NOT NULL DEFAULT 'http' CHECK (kind IN ('model', 'http', 'other'));
ALTER TABLE secrets ADD COLUMN provider TEXT NOT NULL DEFAULT '';
ALTER TABLE secrets ADD COLUMN requests_per_minute INTEGER NOT NULL DEFAULT 0;
ALTER TABLE secrets ADD COLUMN tokens_per_day INTEGER NOT NULL DEFAULT 0;
CREATE TABLE secret_models (
	secret TEXT NOT NULL REFERENCES secrets (id) ON DELETE CASCADE,
	model  TEXT NOT NULL,
	PRIMARY KEY (secret, model)
);
