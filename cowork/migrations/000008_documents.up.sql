-- A page becomes a document (ADR-0215): it keeps its identifier,
-- content, links and GRN, and gains a kind, a scope with its team, an
-- owner, attendees, and for a task an assignee, a status and a due
-- date. A page that exists is an organisation note owned by its
-- creator, which is what the defaults and the backfill make it.
--
-- The scope places a document and restricts nobody; the reader list
-- that restricts is the owner's and attendees' on a `mine` document.
-- A team is cowork's own (ADR-0215 §2) and is named by an identifier
-- the team table, once there is one, keeps; a team scope names it and
-- no other scope does.
ALTER TABLE pages
    ADD COLUMN kind     text NOT NULL DEFAULT 'note',
    ADD COLUMN scope    text NOT NULL DEFAULT 'organisation',
    ADD COLUMN team     text NOT NULL DEFAULT '',
    ADD COLUMN owner    text,
    ADD COLUMN assignee text,
    ADD COLUMN status   text,
    ADD COLUMN due      date;

UPDATE pages SET owner = created_by;

ALTER TABLE pages
    ALTER COLUMN owner SET NOT NULL,
    ADD CONSTRAINT pages_kind CHECK (kind IN ('note', 'meeting', 'task', 'conversation')),
    ADD CONSTRAINT pages_scope CHECK (scope IN ('mine', 'team', 'organisation')),
    ADD CONSTRAINT pages_team CHECK ((scope = 'team') = (team <> '')),
    ADD CONSTRAINT pages_task_status CHECK (status IS NULL OR status IN ('todo', 'doing', 'done')),
    ADD CONSTRAINT pages_task_fields CHECK (
        (kind = 'task' AND status IS NOT NULL)
        OR (kind <> 'task' AND status IS NULL AND assignee IS NULL AND due IS NULL));

-- Who a document's meeting or conversation is with, in the order they
-- were named. A document holds its attendees as a folder holds files.
CREATE TABLE document_attendees (
    org         text    NOT NULL,
    document_id text    NOT NULL,
    attendee    text    NOT NULL,
    position    integer NOT NULL,
    PRIMARY KEY (org, document_id, attendee),
    FOREIGN KEY (org, document_id) REFERENCES pages (org, id) ON DELETE CASCADE,
    CONSTRAINT document_attendees_position CHECK (position >= 0)
);

CREATE INDEX pages_by_scope ON pages (org, scope, kind);
CREATE INDEX pages_by_assignee ON pages (org, assignee) WHERE assignee IS NOT NULL;
