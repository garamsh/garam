-- The bots the owner stopped next-message suggestions for (ADR-0424
-- decision 1); a bot with no row is asked for one.
CREATE TABLE suggestions_off (
    bot TEXT PRIMARY KEY REFERENCES participants (id) ON DELETE CASCADE
) STRICT;
