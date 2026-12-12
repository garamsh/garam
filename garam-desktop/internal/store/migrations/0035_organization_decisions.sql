-- What an organization last decided about a bot it is shown, with the
-- time it was fetched and the account it was fetched for, so that a PC that cannot reach garam.sh keeps
-- applying the last decision (bot ADR 0080).
CREATE TABLE organization_decisions (
    account TEXT NOT NULL,
    organization TEXT NOT NULL,
    bot TEXT NOT NULL,
    action TEXT NOT NULL,
    target TEXT NOT NULL,
    allowed INTEGER NOT NULL,
    fetched_at INTEGER NOT NULL,
    PRIMARY KEY (account, organization, bot, action, target)
) STRICT;
