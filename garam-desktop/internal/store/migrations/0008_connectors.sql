-- A personal connector the owner added by hand (ADR-0219 decision 16).
-- Its token is in the Secret Service keyring under keyring_ref, empty
-- where it has none; no token is kept here. The bots given it are the
-- tool.call grants on its identifier.
CREATE TABLE connectors (
	id          TEXT PRIMARY KEY,
	name        TEXT NOT NULL,
	server_url  TEXT NOT NULL,
	keyring_ref TEXT NOT NULL DEFAULT ''
);
