-- When this PC took each send approval of a browser, in milliseconds,
-- for as long as one counts for its limit (ADR-0457 decision 10).
CREATE TABLE remote_sends (
    folder TEXT NOT NULL,
    device BLOB NOT NULL,
    at     INTEGER NOT NULL,
    FOREIGN KEY (folder, device) REFERENCES remote_peers (folder, device) ON DELETE CASCADE
) STRICT;
CREATE INDEX remote_sends_device ON remote_sends (folder, device, at);

-- The time of the look that a span was first seen at, in milliseconds.
-- Where it is not known when the span began, what was made from then on
-- is of it. 0 is not known.
ALTER TABLE remote_spans ADD COLUMN looked INTEGER NOT NULL DEFAULT 0;
