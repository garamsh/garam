-- The moment of the last run-time stop of an organization's bots that
-- this PC told its owner or administrator of, so that a stop is told
-- once and one that happened while the app was closed is told when it
-- opens.
CREATE TABLE usage_told (
    organization TEXT PRIMARY KEY,
    told_at INTEGER NOT NULL
) STRICT;
