-- What passes between this PC and its owner's other devices (ADR-0447).
-- Every row goes with the device it is of: once the list no longer has
-- that one, nothing is kept of it.

-- What is counted for each other device. The first five are the marks of
-- what it sent, and the next three the last number this PC gave a word
-- to it, by class. sent_at is the time in the last envelope sealed to
-- it, and asked_at that of the last one taken of it, all in
-- milliseconds. opened_at and void are of a browser. erase is the number
-- of the word to delete that it has not confirmed, 0 for none.
CREATE TABLE remote_peers (
    folder    TEXT NOT NULL REFERENCES remote_devices (folder) ON DELETE CASCADE,
    device    BLOB NOT NULL,
    through   INTEGER NOT NULL DEFAULT 0,
    known     INTEGER NOT NULL DEFAULT 0,
    live      INTEGER NOT NULL DEFAULT 0,
    latest    INTEGER NOT NULL DEFAULT 0,
    received  INTEGER NOT NULL DEFAULT 0,
    kept      INTEGER NOT NULL DEFAULT 0,
    given_live   INTEGER NOT NULL DEFAULT 0,
    given_latest INTEGER NOT NULL DEFAULT 0,
    sent_at   INTEGER NOT NULL DEFAULT 0,
    asked_at  INTEGER NOT NULL DEFAULT 0,
    opened_at INTEGER NOT NULL DEFAULT 0,
    void      INTEGER NOT NULL DEFAULT 0,
    erase     INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (folder, device)
) STRICT;

-- The numbers of a device's kept words that were used or have ended,
-- each with the receipt it was given, as JSON.
CREATE TABLE remote_used (
    folder  TEXT NOT NULL,
    device  BLOB NOT NULL,
    number  INTEGER NOT NULL,
    word    BLOB,
    until   INTEGER NOT NULL,
    ended   INTEGER NOT NULL,
    receipt TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (folder, device, number),
    FOREIGN KEY (folder, device) REFERENCES remote_peers (folder, device) ON DELETE CASCADE
) STRICT;

-- This PC's own kept words, until the other device has them. until is 0
-- for one that was never sealed.
CREATE TABLE remote_outbox (
    folder  TEXT NOT NULL,
    device  BLOB NOT NULL,
    number  INTEGER NOT NULL,
    word    BLOB NOT NULL,
    name    TEXT NOT NULL,
    answers BLOB,
    data    TEXT NOT NULL,
    until   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (folder, device, number),
    FOREIGN KEY (folder, device) REFERENCES remote_peers (folder, device) ON DELETE CASCADE
) STRICT;

-- The owner's words from another device. message is the ID the hub's
-- message has or will have, drawn as the words came, so that no crash
-- sends them twice. body is emptied once the words are in the chat, and
-- the row stays: it says which messages, and which chains of wakes they
-- started, began away from this PC. Rows outlive the device. erase is
-- the number of the word that told the device they will not be done.
CREATE TABLE remote_said (
    message    TEXT NOT NULL PRIMARY KEY,
    device     BLOB NOT NULL,
    name       TEXT NOT NULL,
    number     INTEGER NOT NULL,
    word       BLOB NOT NULL,
    bot        TEXT NOT NULL,
    body       TEXT NOT NULL,
    replies_to TEXT NOT NULL,
    state      TEXT NOT NULL CHECK (state IN ('waiting', 'begun', 'undelivered', 'told')),
    erase      INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE INDEX remote_said_state ON remote_said (state, device, number);

-- The random ID the devices know a bot or its chat by: a bot's own is
-- made of its name.
CREATE TABLE remote_names (
    id   TEXT NOT NULL PRIMARY KEY,
    kind TEXT NOT NULL CHECK (kind IN ('bot', 'chat')),
    bot  TEXT NOT NULL,
    UNIQUE (bot, kind)
) STRICT;

-- How far a device was told of a chat: through is the hub's number, and
-- change and place are the last ones of the device's own.
CREATE TABLE remote_chats (
    folder  TEXT NOT NULL,
    device  BLOB NOT NULL,
    bot     TEXT NOT NULL,
    through INTEGER NOT NULL DEFAULT 0,
    change  INTEGER NOT NULL DEFAULT 0,
    place   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (folder, device, bot),
    FOREIGN KEY (folder, device) REFERENCES remote_peers (folder, device) ON DELETE CASCADE
) STRICT;

-- The messages of those chats with the device's own numbers, which have
-- no gap where something is not told.
CREATE TABLE remote_items (
    folder  TEXT NOT NULL,
    device  BLOB NOT NULL,
    bot     TEXT NOT NULL,
    message TEXT NOT NULL,
    change  INTEGER NOT NULL,
    place   INTEGER NOT NULL,
    gone    INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (folder, device, bot, message),
    FOREIGN KEY (folder, device, bot) REFERENCES remote_chats (folder, device, bot) ON DELETE CASCADE
) STRICT;

CREATE UNIQUE INDEX remote_items_change ON remote_items (folder, device, bot, change);
CREATE UNIQUE INDEX remote_items_place ON remote_items (folder, device, bot, place);

-- What a device is to delete, until it says that it did. number is that
-- of the last word that said so, 0 before the first.
CREATE TABLE remote_erases (
    folder TEXT NOT NULL,
    device BLOB NOT NULL,
    kind   TEXT NOT NULL,
    id     TEXT NOT NULL,
    number INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (folder, device, kind, id),
    FOREIGN KEY (folder, device) REFERENCES remote_peers (folder, device) ON DELETE CASCADE
) STRICT;

-- How many messages a browser was given, and when.
CREATE TABLE remote_given (
    folder   TEXT NOT NULL,
    device   BLOB NOT NULL,
    at       INTEGER NOT NULL,
    messages INTEGER NOT NULL,
    FOREIGN KEY (folder, device) REFERENCES remote_peers (folder, device) ON DELETE CASCADE
) STRICT;

CREATE INDEX remote_given_at ON remote_given (folder, device, at);

-- Whether this PC serves a browser, and which device named an entry of
-- the list that garam does not have, where that stopped remote use.
ALTER TABLE remote_use ADD COLUMN web INTEGER NOT NULL DEFAULT 0;
ALTER TABLE remote_use ADD COLUMN stopped_by BLOB;
-- The latest time this PC's clock showed while garam's agreed with it.
ALTER TABLE remote_use ADD COLUMN agreed_at INTEGER NOT NULL DEFAULT 0;
