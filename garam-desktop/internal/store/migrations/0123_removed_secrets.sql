-- The identifiers of the secrets removed. None is used again: what was
-- picked for a worker names a secret by it (ADR-0505 decision 15), and
-- must not come to name one the owner added later.
CREATE TABLE removed_secrets (
    id TEXT PRIMARY KEY
) STRICT;

CREATE TRIGGER secrets_removed AFTER DELETE ON secrets BEGIN
    INSERT OR IGNORE INTO removed_secrets (id) VALUES (OLD.id);
END;
