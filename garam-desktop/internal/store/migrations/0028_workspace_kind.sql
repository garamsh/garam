-- Where a bot's work runs (ADR-0220 decision 3). A bot's own kind is
-- one of host-sandbox, container and mvmd, and none follows the PC's
-- default, which is the one row of workspace_default.
ALTER TABLE participants ADD COLUMN workspace_kind TEXT NOT NULL DEFAULT '';
CREATE TABLE workspace_default (
	id   INTEGER PRIMARY KEY CHECK (id = 1),
	kind TEXT NOT NULL DEFAULT 'host-sandbox'
);
INSERT INTO workspace_default (id) VALUES (1);
