-- The service a connector was signed in to (ADR-0222), empty for one the
-- owner added by hand. Its refresh token, where it has one, is in the
-- Secret Service keyring beside its token; none is kept here.
ALTER TABLE connectors ADD COLUMN provider TEXT NOT NULL DEFAULT '';
