-- Documents edited together, in folders, with suggestions and draft
-- copies (ADR-0228). Times are nanoseconds since the epoch.
--
-- A folder sits in at most one other. A rule sets one participant's
-- level in a folder, or at the top where its folder is empty, so it
-- names no folder row.
CREATE TABLE document_folders (
	seq        INTEGER PRIMARY KEY,
	id         TEXT NOT NULL UNIQUE,
	name       TEXT NOT NULL,
	parent     TEXT REFERENCES document_folders (id),
	creator    TEXT NOT NULL REFERENCES participants (id),
	created_at INTEGER NOT NULL
);
CREATE INDEX document_folders_parent ON document_folders (parent);
CREATE TABLE document_rules (
	folder      TEXT NOT NULL,
	participant TEXT NOT NULL REFERENCES participants (id) ON DELETE CASCADE,
	level       TEXT NOT NULL CHECK (level IN ('edit', 'suggest')),
	PRIMARY KEY (folder, participant)
);
-- A document's content is Yjs state: state, then the updates after it
-- in order. revision moves with every write to either, and pending is
-- the participant whose live edits no version records yet. version is
-- the latest version's number, and content its content.
ALTER TABLE documents ADD COLUMN folder TEXT REFERENCES document_folders (id);
ALTER TABLE documents ADD COLUMN state BLOB;
ALTER TABLE documents ADD COLUMN revision INTEGER NOT NULL DEFAULT 0;
ALTER TABLE documents ADD COLUMN pending TEXT NOT NULL DEFAULT '';
ALTER TABLE documents ADD COLUMN version INTEGER NOT NULL DEFAULT 1;
CREATE INDEX documents_folder ON documents (folder);
CREATE TABLE document_updates (
	seq      INTEGER PRIMARY KEY,
	document TEXT NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
	data     BLOB NOT NULL
);
CREATE INDEX document_updates_document ON document_updates (document, seq);
-- Every change is a version, the document as it left it. A document
-- kept before versions starts with one, as it stood.
CREATE TABLE document_versions (
	document         TEXT NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
	number           INTEGER NOT NULL,
	kind             TEXT NOT NULL CHECK (kind IN ('create', 'edit', 'suggestion', 'copy', 'undo')),
	author           TEXT NOT NULL REFERENCES participants (id),
	from_participant TEXT NOT NULL DEFAULT '',
	source           TEXT NOT NULL DEFAULT '',
	undoes           INTEGER NOT NULL DEFAULT 0,
	at               INTEGER NOT NULL,
	title            TEXT NOT NULL,
	description      TEXT NOT NULL,
	format           TEXT NOT NULL,
	content          TEXT NOT NULL,
	PRIMARY KEY (document, number)
);
INSERT INTO document_versions (document, number, kind, author, at, title, description, format, content)
	SELECT id, 1, 'create', editor, changed_at, title, description, format, content FROM documents;
-- A suggestion replaces the span start to end of its version's content,
-- counted in UTF-16 code units, old there, with new.
CREATE TABLE document_suggestions (
	seq        INTEGER PRIMARY KEY,
	id         TEXT NOT NULL UNIQUE,
	document   TEXT NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
	author     TEXT NOT NULL REFERENCES participants (id),
	version    INTEGER NOT NULL,
	span_start INTEGER NOT NULL,
	span_end   INTEGER NOT NULL,
	old        TEXT NOT NULL,
	new        TEXT NOT NULL,
	note       TEXT NOT NULL,
	state      TEXT NOT NULL CHECK (state IN ('open', 'accepted', 'refused', 'withdrawn')),
	decided_by TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	decided_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX document_suggestions_open ON document_suggestions (document, seq) WHERE state = 'open';
-- A draft copy is a rewrite of its version's content.
CREATE TABLE document_copies (
	seq        INTEGER PRIMARY KEY,
	id         TEXT NOT NULL UNIQUE,
	document   TEXT NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
	author     TEXT NOT NULL REFERENCES participants (id),
	version    INTEGER NOT NULL,
	content    TEXT NOT NULL,
	note       TEXT NOT NULL,
	state      TEXT NOT NULL CHECK (state IN ('open', 'accepted', 'refused', 'withdrawn')),
	decided_by TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	changed_at INTEGER NOT NULL,
	decided_at INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX document_copies_open ON document_copies (document, seq) WHERE state = 'open';
