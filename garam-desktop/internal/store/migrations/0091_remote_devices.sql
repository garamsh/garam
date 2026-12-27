-- This PC as one of the devices of its owner (ADR-0447). No private key
-- is here: folder names where the keyring keeps them.

-- One row says whether remote use is on. stopped says why it stands
-- still until the owner chooses, and removed_at when another device
-- took this PC out of the list. tries counts the wrong numbers typed in
-- approvals, as JSON.
CREATE TABLE remote_use (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    is_on      INTEGER NOT NULL DEFAULT 0,
    stopped    TEXT NOT NULL DEFAULT '',
    removed_at INTEGER NOT NULL DEFAULT 0,
    tries      TEXT NOT NULL DEFAULT ''
) STRICT;

-- The devices this PC is or was. One that is made is in no list yet,
-- and one that ended waits for its keys to be deleted. entry is the
-- first entry of a list this PC begins, kept before garam is given it.
CREATE TABLE remote_devices (
    folder          TEXT NOT NULL PRIMARY KEY,
    state           TEXT NOT NULL CHECK (state IN ('made', 'listed', 'ended')),
    account         TEXT NOT NULL,
    device          BLOB NOT NULL,
    entry           BLOB,
    entry_signature BLOB
) STRICT;

CREATE UNIQUE INDEX remote_devices_one ON remote_devices (state) WHERE state <> 'ended';

-- The numbers of the receiving keys, with when each was made and when a
-- newer one took its place (0 for the one in use), in milliseconds.
CREATE TABLE remote_receiving_keys (
    folder      TEXT NOT NULL REFERENCES remote_devices (folder) ON DELETE CASCADE,
    number      INTEGER NOT NULL,
    made_at     INTEGER NOT NULL,
    replaced_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (folder, number)
) STRICT;

-- The signed list, as far as this PC took it. told is 0 for an entry
-- that added a device the person has not yet said they saw.
CREATE TABLE remote_entries (
    folder    TEXT NOT NULL REFERENCES remote_devices (folder) ON DELETE CASCADE,
    sequence  INTEGER NOT NULL,
    document  BLOB NOT NULL,
    signature BLOB NOT NULL,
    told      INTEGER NOT NULL,
    PRIMARY KEY (folder, sequence)
) STRICT;

-- The leavings of the listed browsers that signed out.
CREATE TABLE remote_leavings (
    folder    TEXT NOT NULL REFERENCES remote_devices (folder) ON DELETE CASCADE,
    device    BLOB NOT NULL,
    document  BLOB NOT NULL,
    signature BLOB NOT NULL,
    PRIMARY KEY (folder, device)
) STRICT;

-- The last key document taken of each device, this PC's own among them.
-- published is 0 for an own one that garam has not taken yet.
CREATE TABLE remote_key_documents (
    folder    TEXT NOT NULL REFERENCES remote_devices (folder) ON DELETE CASCADE,
    device    BLOB NOT NULL,
    document  BLOB NOT NULL,
    signature BLOB NOT NULL,
    published INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (folder, device)
) STRICT;
