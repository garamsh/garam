-- The Bot of a bot whose creation has not declared it yet, so that an
-- interrupted one is declared at the next start.
CREATE TABLE pending_declarations (
	participant TEXT PRIMARY KEY REFERENCES participants (id) ON DELETE CASCADE,
	declaration TEXT NOT NULL
);
