-- A registered bot holds no credential of its own: it acts by the
-- delegated token the session's key asks garam for (garam-server
-- ADR-0374), so there is nothing for this column to say.
ALTER TABLE registered_bots DROP COLUMN has_credential;
