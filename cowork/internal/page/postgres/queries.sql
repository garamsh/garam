-- name: LockTree :exec
-- Serializes every write to one organization's tree, so a position is
-- read and written by one transaction at a time.
SELECT pg_advisory_xact_lock(hashtextextended('cowork-pages/' || @org::text, 0));

-- name: ListPages :many
SELECT * FROM pages WHERE org = $1 ORDER BY parent_id NULLS FIRST, position;

-- name: GetPage :one
SELECT * FROM pages WHERE org = $1 AND id = $2;

-- name: ListSiblingIDs :many
SELECT id FROM pages
WHERE org = @org AND parent_id IS NOT DISTINCT FROM sqlc.narg(parent_id)::text
ORDER BY position, id;

-- name: CountSiblings :one
SELECT count(*) FROM pages
WHERE org = @org AND parent_id IS NOT DISTINCT FROM sqlc.narg(parent_id)::text;

-- name: InsertPage :one
INSERT INTO pages (org, id, parent_id, title, position, created_by, created_at, updated_at,
                   kind, scope, team, owner, assignee, status, due)
VALUES (@org, @id, sqlc.narg(parent_id), @title, @position, @created_by, @created_at, @created_at,
        @kind, @scope, @team, @owner, sqlc.narg(assignee), sqlc.narg(status), sqlc.narg(due))
RETURNING *;

-- name: SetPosition :exec
UPDATE pages SET position = $3 WHERE org = $1 AND id = $2;

-- name: UpdatePage :one
UPDATE pages SET title = @title, parent_id = sqlc.narg(parent_id), position = @position, updated_at = @updated_at,
    scope = @scope, team = @team, owner = @owner, assignee = sqlc.narg(assignee),
    status = sqlc.narg(status), due = sqlc.narg(due)
WHERE org = @org AND id = @id
RETURNING *;

-- name: SetSubtreeScope :exec
-- Gives every page beneath the page the scope and team of the page, as
-- a page beneath another takes its parent's (ADR-0215 §4).
WITH RECURSIVE down (id) AS (
    SELECT p.id FROM pages p WHERE p.org = @org AND p.id = @id
    UNION ALL
    SELECT p.id FROM pages p JOIN down ON p.org = @org AND p.parent_id = down.id
)
UPDATE pages SET scope = @scope, team = @team
WHERE pages.org = @org AND pages.id IN (SELECT down.id FROM down) AND pages.id <> @id;

-- name: ListAttendees :many
SELECT document_id, attendee FROM document_attendees WHERE org = @org ORDER BY document_id, position;

-- name: GetAttendees :many
SELECT attendee FROM document_attendees WHERE org = @org AND document_id = @id ORDER BY position;

-- name: InsertAttendee :exec
INSERT INTO document_attendees (org, document_id, attendee, position) VALUES (@org, @id, @attendee, @position);

-- name: DeleteAttendees :exec
DELETE FROM document_attendees WHERE org = @org AND document_id = @id;

-- name: AncestorIDs :many
-- The page and every page above it, nearest first.
WITH RECURSIVE up (id, parent_id) AS (
    SELECT p.id, p.parent_id FROM pages p WHERE p.org = @org AND p.id = @id
    UNION ALL
    SELECT p.id, p.parent_id FROM pages p JOIN up ON p.org = @org AND p.id = up.parent_id
)
SELECT up.id FROM up;

-- name: SubtreeIDs :many
-- The page and every page beneath it.
WITH RECURSIVE down (id) AS (
    SELECT p.id FROM pages p WHERE p.org = @org AND p.id = @id
    UNION ALL
    SELECT p.id FROM pages p JOIN down ON p.org = @org AND p.parent_id = down.id
)
SELECT down.id FROM down;

-- name: DeletePage :execrows
DELETE FROM pages WHERE org = $1 AND id = $2;
