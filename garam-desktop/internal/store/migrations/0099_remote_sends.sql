-- When this PC took each send approval of a browser, in milliseconds,
-- for as long as one counts for its limit (ADR-0457 decision 10).
CREATE TABLE remote_sends (
    folder TEXT NOT NULL,
    device BLOB NOT NULL,
    at     INTEGER NOT NULL,
    FOREIGN KEY (folder, device) REFERENCES remote_peers (folder, device) ON DELETE CASCADE
) STRICT;
CREATE INDEX remote_sends_device ON remote_sends (folder, device, at);
