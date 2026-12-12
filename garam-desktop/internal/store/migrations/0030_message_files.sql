-- A chat message carries files: their name, type and bytes, kept with the
-- message and read in the order of position.
CREATE TABLE message_files (
  message  TEXT NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  name     TEXT NOT NULL,
  type     TEXT NOT NULL,
  size     INTEGER NOT NULL,
  data     BLOB NOT NULL,
  PRIMARY KEY (message, position)
) WITHOUT ROWID;
