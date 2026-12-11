-- The owner's secrets (ADR-0227). A secret's value is in the Secret
-- Service keyring, under the reference secret/ and its identifier; no
-- value is kept here.
CREATE TABLE secrets (
	id   TEXT PRIMARY KEY,
	name TEXT NOT NULL
);
-- The sites a secret goes to through the hub: a host, *. and a domain
-- for its subdomains, each with :port where it is not 443.
CREATE TABLE secret_sites (
	secret TEXT NOT NULL REFERENCES secrets (id) ON DELETE CASCADE,
	site   TEXT NOT NULL,
	PRIMARY KEY (secret, site)
);
-- The bots given a secret are the secret.use grants on its identifier.
-- A bot whose code is given the value as an environment variable has
-- its variable here; the use is then not protected.
CREATE TABLE secret_variables (
	secret   TEXT NOT NULL REFERENCES secrets (id) ON DELETE CASCADE,
	bot      TEXT NOT NULL REFERENCES participants (id),
	variable TEXT NOT NULL,
	PRIMARY KEY (secret, bot)
);

-- A grant, and a grant request, may be of secret.use. SQLite changes a
-- CHECK only by making the table again.
CREATE TABLE grants_new (
	principal TEXT NOT NULL REFERENCES participants (id),
	action    TEXT NOT NULL CHECK (action IN ('chat.send', 'mail.send', 'wake', 'tool.call', 'secret.use')),
	resource  TEXT NOT NULL,
	PRIMARY KEY (principal, action, resource)
);
INSERT INTO grants_new SELECT principal, action, resource FROM grants;
DROP TABLE grants;
ALTER TABLE grants_new RENAME TO grants;

CREATE TABLE grant_requests_new (
    id        TEXT PRIMARY KEY,
    principal TEXT NOT NULL REFERENCES participants (id),
    action    TEXT NOT NULL CHECK (action IN ('tool.call', 'secret.use')),
    resource  TEXT NOT NULL,
    state     TEXT NOT NULL CHECK (state IN ('open', 'granted', 'refused')),
    asked_at  INTEGER NOT NULL
);
INSERT INTO grant_requests_new SELECT id, principal, action, resource, state, asked_at FROM grant_requests;
DROP TABLE grant_requests;
ALTER TABLE grant_requests_new RENAME TO grant_requests;
CREATE UNIQUE INDEX one_open_request ON grant_requests (principal, action, resource) WHERE state = 'open';
