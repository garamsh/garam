-- No workspace kind is mvmd's any more (#3034): no provider on the PC
-- takes it since #2992, and #3007 brings a microVM back as a provider of
-- its own. A bot or a registered bot that named it follows the PC's
-- default, and a default of it is the host sandbox again.
UPDATE participants SET workspace_kind = '' WHERE workspace_kind = 'mvmd';
UPDATE registered_bots SET workspace_kind = '' WHERE workspace_kind = 'mvmd';
UPDATE workspace_default SET kind = 'host-sandbox' WHERE kind = 'mvmd';
