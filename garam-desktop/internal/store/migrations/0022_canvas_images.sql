-- The bytes of the images a canvas holds (ADR-0238): an image element
-- names its file by id, and the bytes live here, beside the document and
-- outside its 128 KiB. They go with the document.
CREATE TABLE canvas_images (
	document   TEXT NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
	id         TEXT NOT NULL,
	mime       TEXT NOT NULL CHECK (mime IN ('image/png', 'image/jpeg', 'image/gif', 'image/webp')),
	data       BLOB NOT NULL,
	created_at INTEGER NOT NULL,
	PRIMARY KEY (document, id)
);
