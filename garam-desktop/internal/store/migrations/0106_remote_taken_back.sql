-- The words a device took back before this PC did anything with them
-- (chat.take_back), by the word's ID: one that comes is not done. at is
-- when the taking back came, in milliseconds, and a row goes once no word
-- of its time can still come.
CREATE TABLE remote_taken_back (
    folder TEXT NOT NULL,
    device BLOB NOT NULL,
    word   BLOB NOT NULL,
    at     INTEGER NOT NULL,
    PRIMARY KEY (folder, device, word),
    FOREIGN KEY (folder, device) REFERENCES remote_peers (folder, device) ON DELETE CASCADE
) STRICT;
