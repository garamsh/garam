-- What the owner said from this PC to another PC of theirs and is not yet
-- among a chat's items there, with the text, so that it can be shown as it
-- waits and kept apart where it will not be done. state is how far it is,
-- reason why it was refused, taking the chat.take_back that names it, and
-- at when it was written, in milliseconds. pc is that PC's name as it was
-- written, since a PC that left the list leaves the text here.
CREATE TABLE remote_wrote (
    folder TEXT NOT NULL,
    device BLOB NOT NULL,
    word   BLOB NOT NULL,
    pc     TEXT NOT NULL DEFAULT '',
    bot    TEXT NOT NULL DEFAULT '',
    chat   TEXT NOT NULL DEFAULT '',
    card   TEXT NOT NULL DEFAULT '',
    pick   TEXT NOT NULL DEFAULT '',
    body   TEXT NOT NULL DEFAULT '',
    state  TEXT NOT NULL CHECK (state IN ('waiting', 'received', 'taken_back', 'refused', 'undelivered')),
    reason TEXT NOT NULL DEFAULT '',
    taking BLOB,
    at     INTEGER NOT NULL,
    PRIMARY KEY (folder, device, word),
    FOREIGN KEY (folder) REFERENCES remote_devices (folder) ON DELETE CASCADE
) STRICT;
