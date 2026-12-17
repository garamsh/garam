-- No PC hosts an organization's bot, and an organization invites no
-- member to register one (ADR-0335): an organization's bots run on its
-- cluster, and a bot on a PC is its owner's, offered by its owner.
DROP TABLE hosted_bots;
DELETE FROM registered_bots WHERE state = 'invited';
ALTER TABLE registered_bots DROP COLUMN started_by;
