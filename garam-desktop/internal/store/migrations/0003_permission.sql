-- A group acts through its one lead, who is also its member (ADR-0219
-- decision 5). A group's identifier is no participant's.
CREATE TABLE groups (
	id   TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	lead TEXT NOT NULL REFERENCES participants (id)
);
CREATE TABLE group_members (
	group_id    TEXT NOT NULL REFERENCES groups (id),
	participant TEXT NOT NULL REFERENCES participants (id),
	PRIMARY KEY (group_id, participant)
);
-- A standing grant is for one principal, action and resource (decision
-- 12). The resource is a participant or a connector.
CREATE TABLE grants (
	principal TEXT NOT NULL REFERENCES participants (id),
	action    TEXT NOT NULL CHECK (action IN ('chat.send', 'mail.send', 'wake', 'tool.call')),
	resource  TEXT NOT NULL,
	PRIMARY KEY (principal, action, resource)
);
-- The one row of what the owner changes (decision 13).
CREATE TABLE settings (
	id             INTEGER PRIMARY KEY CHECK (id = 1),
	bot_to_bot     INTEGER NOT NULL DEFAULT 1 CHECK (bot_to_bot IN (0, 1)),
	mails_per_hour INTEGER NOT NULL DEFAULT 30 CHECK (mails_per_hour >= 0),
	wake_depth     INTEGER NOT NULL DEFAULT 8 CHECK (wake_depth >= 0),
	wakes          INTEGER NOT NULL DEFAULT 32 CHECK (wakes >= 0)
);
INSERT INTO settings (id) VALUES (1);
