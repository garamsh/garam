-- A document may be a canvas (ADR-0229): the check on its format gains
-- it. SQLite changes a check only by rebuilding the table, which the
-- store does with foreign keys off, so that dropping the old table
-- deletes none of the versions, suggestions and copies that refer to it.
CREATE TABLE documents_canvas (
	seq         INTEGER PRIMARY KEY,
	id          TEXT NOT NULL UNIQUE,
	title       TEXT NOT NULL,
	description TEXT NOT NULL,
	format      TEXT NOT NULL CHECK (format IN ('md', 'html', 'txt', 'canvas')),
	content     TEXT NOT NULL,
	author      TEXT NOT NULL REFERENCES participants (id),
	editor      TEXT NOT NULL REFERENCES participants (id),
	created_at  INTEGER NOT NULL,
	changed_at  INTEGER NOT NULL,
	folder      TEXT REFERENCES document_folders (id),
	state       BLOB,
	revision    INTEGER NOT NULL DEFAULT 0,
	pending     TEXT NOT NULL DEFAULT '',
	version     INTEGER NOT NULL DEFAULT 1
);
INSERT INTO documents_canvas
	(seq, id, title, description, format, content, author, editor, created_at, changed_at, folder, state, revision, pending, version)
	SELECT seq, id, title, description, format, content, author, editor, created_at, changed_at, folder, state, revision, pending, version
	FROM documents;
DROP TABLE documents;
ALTER TABLE documents_canvas RENAME TO documents;
CREATE INDEX documents_folder ON documents (folder);
