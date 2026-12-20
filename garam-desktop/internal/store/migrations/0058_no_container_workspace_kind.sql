-- No workspace kind is a container's any more (#3161): the desktop's
-- default is the host sandbox, and a microVM comes back as a provider
-- of its own (#3007). A bot or a registered bot that named a container
-- follows the PC's default, and a default of one is the host sandbox
-- again.
UPDATE participants SET workspace_kind = '' WHERE workspace_kind = 'container';
UPDATE registered_bots SET workspace_kind = '' WHERE workspace_kind = 'container';
UPDATE workspace_default SET kind = 'host-sandbox' WHERE kind = 'container';
