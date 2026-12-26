-- The tokens each bot used of each model key on each day by UTC, by the
-- gateway's name of the bot's copy of the key (ADR-0444): what holds
-- the owner's limit of a day where the app starts again.
CREATE TABLE model_key_tokens (
    binding TEXT NOT NULL,
    day TEXT NOT NULL,
    tokens INTEGER NOT NULL,
    PRIMARY KEY (binding, day)
) STRICT;

-- How far the records of a gateway are counted in, for one that holds
-- them still.
CREATE TABLE model_key_counted (
    epoch TEXT NOT NULL PRIMARY KEY,
    through INTEGER NOT NULL
) STRICT;
