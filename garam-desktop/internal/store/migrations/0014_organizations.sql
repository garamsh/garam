-- The organizations this PC joined and what each sees of it (ADR-0225).
-- representative is the bot the owner chose, NULL for the default.
-- Leaving deletes the row, which takes its registered bots with it and
-- leaves this PC's bots and documents as they are.
CREATE TABLE organizations (
	seq            INTEGER PRIMARY KEY,
	id             TEXT NOT NULL UNIQUE,
	name           TEXT NOT NULL,
	joined_at      INTEGER NOT NULL,
	representative TEXT REFERENCES participants (id)
);

CREATE TABLE organization_bots (
	organization TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
	bot          TEXT NOT NULL REFERENCES participants (id),
	PRIMARY KEY (organization, bot)
);

-- The one organization the app works in now, NULL for this PC only.
CREATE TABLE current_organization (
	id           INTEGER PRIMARY KEY CHECK (id = 1),
	organization TEXT REFERENCES organizations (id) ON DELETE SET NULL
);
INSERT INTO current_organization (id, organization) VALUES (1, NULL);
