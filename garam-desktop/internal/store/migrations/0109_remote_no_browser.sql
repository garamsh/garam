-- No browser is one of the devices (ADR-0476), so nothing is kept of what
-- one was given, approved or left behind, and no PC serves one.
DROP TABLE remote_given;
DROP TABLE remote_sends;
DROP TABLE remote_untold;
DROP TABLE remote_leavings;
ALTER TABLE remote_peers DROP COLUMN asked_at;
ALTER TABLE remote_peers DROP COLUMN opened_at;
ALTER TABLE remote_peers DROP COLUMN void;
ALTER TABLE remote_peers DROP COLUMN limited_at;
ALTER TABLE remote_chats DROP COLUMN shown;
ALTER TABLE remote_use DROP COLUMN web;
ALTER TABLE remote_use DROP COLUMN agreed_at;
