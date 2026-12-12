-- name: HoldMembership :one
SELECT 1 FROM org_members WHERE org_grn = @org_grn AND user_grn = @user_grn FOR UPDATE;

-- name: CountRegistrations :one
SELECT (count(*) FILTER (WHERE state <> 'ended'))::int AS open, count(*)::int AS total
FROM registered_bots
WHERE org_grn = @org_grn AND owner_grn = @owner_grn;

-- name: InsertRegisteredBot :exec
INSERT INTO registered_bots (grn, org_grn, owner_grn, name, state, started_by, runs_on, isolation, soul, soul_version)
VALUES (@grn, @org_grn, @owner_grn, @name, @state, @started_by,
        sqlc.narg('runs_on'), sqlc.narg('isolation'), sqlc.narg('soul'), sqlc.narg('soul_version'));

-- name: GetRegisteredBot :one
SELECT sqlc.embed(b), u.nickname AS owner_name
FROM registered_bots b JOIN users u ON u.grn = b.owner_grn
WHERE b.grn = @grn;

-- name: ListActiveRegisteredBots :many
SELECT sqlc.embed(b), u.nickname AS owner_name
FROM registered_bots b JOIN users u ON u.grn = b.owner_grn
WHERE b.org_grn = @org_grn AND b.state = 'active'
ORDER BY b.created_at, b.grn
LIMIT @max;

-- name: ListRegisteredBots :many
SELECT sqlc.embed(b), u.nickname AS owner_name
FROM registered_bots b JOIN users u ON u.grn = b.owner_grn
WHERE b.org_grn = @org_grn
  AND (sqlc.narg('owner_grn')::text IS NULL OR b.owner_grn = sqlc.narg('owner_grn')::text)
ORDER BY b.created_at DESC, b.grn
LIMIT @max;

-- name: ReviseRegisteredBotSoul :one
UPDATE registered_bots SET soul = @soul, soul_version = soul_version + 1
WHERE grn = @grn AND owner_grn = @owner_grn AND state = 'requested'
RETURNING grn;

-- name: ApproveRegisteredBot :one
UPDATE registered_bots SET state = 'active', decided_at = now()
WHERE grn = @grn AND state = 'requested' AND soul_version = @soul_version
RETURNING grn;

-- name: AcceptRegisteredBotInvitation :one
UPDATE registered_bots
SET state = 'active', decided_at = now(), name = @name, runs_on = @runs_on, isolation = @isolation,
    soul = @soul, soul_version = 1
WHERE grn = @grn AND owner_grn = @owner_grn AND state = 'invited'
RETURNING grn;

-- name: SetRegisteredBotIsolation :one
UPDATE registered_bots SET isolation = @isolation
WHERE grn = @grn AND owner_grn = @owner_grn AND state IN ('requested', 'active')
RETURNING grn;

-- name: EndRegisteredBot :exec
UPDATE registered_bots SET state = 'ended', ended_at = now()
WHERE grn = @grn AND state <> 'ended';

-- name: SendRegisteredBotMail :one
INSERT INTO registered_bot_mail (bot_grn, person_grn, direction, body)
SELECT b.grn, @person_grn::text, 'in', @body::text
FROM registered_bots b
WHERE b.grn = @bot_grn AND b.state = 'active'
  AND (SELECT count(*) FROM registered_bot_mail w
       WHERE w.bot_grn = b.grn AND w.direction = 'in' AND w.taken_at IS NULL) < @max_waiting::bigint
RETURNING id, bot_grn, person_grn, direction, body, in_reply_to, created_at;

-- name: ListWaitingMailOfBot :many
SELECT m.id, m.bot_grn, m.person_grn, m.direction, m.body, m.in_reply_to, m.created_at
FROM registered_bot_mail m JOIN registered_bots b ON b.grn = m.bot_grn
JOIN org_members s ON s.org_grn = b.org_grn AND s.user_grn = m.person_grn
WHERE m.bot_grn = @bot_grn AND b.state = 'active'
  AND m.direction = 'in' AND m.taken_at IS NULL
ORDER BY m.created_at, m.id
LIMIT @max;

-- name: TakeRegisteredBotMail :one
UPDATE registered_bot_mail m SET taken_at = COALESCE(m.taken_at, now())
FROM registered_bots b
WHERE m.id = @id AND m.direction = 'in' AND b.grn = m.bot_grn
  AND m.bot_grn = @bot_grn AND b.state = 'active'
RETURNING m.id;

-- name: ReplyRegisteredBotMail :one
INSERT INTO registered_bot_mail (bot_grn, person_grn, direction, body, in_reply_to)
SELECT m.bot_grn, m.person_grn, 'out', @body, m.id
FROM registered_bot_mail m JOIN registered_bots b ON b.grn = m.bot_grn
JOIN org_members s ON s.org_grn = b.org_grn AND s.user_grn = m.person_grn
WHERE m.id = @id AND m.direction = 'in' AND m.bot_grn = @bot_grn AND b.state = 'active'
RETURNING id, bot_grn, person_grn, direction, body, in_reply_to, created_at;

-- name: ListRegisteredBotReplies :many
SELECT id, bot_grn, person_grn, direction, body, in_reply_to, created_at
FROM registered_bot_mail
WHERE person_grn = @person_grn AND direction = 'out' AND created_at < @before
ORDER BY created_at DESC, id
LIMIT @max;
