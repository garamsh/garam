-- name: UpsertRegisteredBot :one
INSERT INTO registered_bots (grn, org_grn, owner_grn, desktop, local_id, kind, name)
VALUES (@grn, @org_grn, @owner_grn, @desktop, @local_id, @kind, @name)
ON CONFLICT (org_grn, owner_grn, desktop, local_id)
DO UPDATE SET kind = EXCLUDED.kind, name = EXCLUDED.name
RETURNING grn;

-- name: DeleteRegisteredBotsExcept :exec
DELETE FROM registered_bots
WHERE org_grn = @org_grn AND owner_grn = @owner_grn AND desktop = @desktop
  AND NOT (local_id = ANY (@keep::text[]));

-- name: ListRegisteredBotsOfDesktop :many
SELECT b.grn, b.org_grn, b.owner_grn, u.nickname AS owner_name, b.desktop, b.local_id,
       b.kind, b.name, b.registered_at
FROM registered_bots b JOIN users u ON u.grn = b.owner_grn
WHERE b.org_grn = @org_grn AND b.owner_grn = @owner_grn AND b.desktop = @desktop
ORDER BY b.registered_at, b.grn;

-- name: CountOtherDesktops :one
SELECT count(DISTINCT desktop)::int FROM registered_bots
WHERE org_grn = @org_grn AND owner_grn = @owner_grn AND desktop <> @desktop;

-- name: ListRegisteredBotsOfOrg :many
SELECT b.grn, b.org_grn, b.owner_grn, u.nickname AS owner_name, b.desktop, b.local_id,
       b.kind, b.name, b.registered_at
FROM registered_bots b JOIN users u ON u.grn = b.owner_grn
WHERE b.org_grn = @org_grn
ORDER BY b.registered_at, b.grn
LIMIT @max;

-- name: GetRegisteredBot :one
SELECT b.grn, b.org_grn, b.owner_grn, u.nickname AS owner_name, b.desktop, b.local_id,
       b.kind, b.name, b.registered_at
FROM registered_bots b JOIN users u ON u.grn = b.owner_grn
WHERE b.grn = @grn;

-- name: SendRegisteredBotMail :one
INSERT INTO registered_bot_mail (bot_grn, person_grn, direction, body)
SELECT b.grn, @person_grn::text, 'in', @body::text
FROM registered_bots b
WHERE b.grn = @bot_grn
  AND (SELECT count(*) FROM registered_bot_mail w
       WHERE w.bot_grn = b.grn AND w.direction = 'in' AND w.taken_at IS NULL) < @max_waiting::bigint
RETURNING id, bot_grn, person_grn, direction, body, in_reply_to, created_at;

-- name: ListWaitingMailOfDesktop :many
SELECT m.id, m.bot_grn, m.person_grn, m.direction, m.body, m.in_reply_to, m.created_at
FROM registered_bot_mail m JOIN registered_bots b ON b.grn = m.bot_grn
JOIN org_members s ON s.org_grn = b.org_grn AND s.user_grn = m.person_grn
WHERE b.owner_grn = @owner_grn AND b.desktop = @desktop
  AND m.direction = 'in' AND m.taken_at IS NULL
ORDER BY m.created_at, m.id
LIMIT @max;

-- name: TakeRegisteredBotMail :one
UPDATE registered_bot_mail m SET taken_at = COALESCE(m.taken_at, now())
FROM registered_bots b
WHERE m.id = @id AND m.direction = 'in' AND b.grn = m.bot_grn
  AND b.owner_grn = @owner_grn AND b.desktop = @desktop
RETURNING m.id;

-- name: ReplyRegisteredBotMail :one
INSERT INTO registered_bot_mail (bot_grn, person_grn, direction, body, in_reply_to)
SELECT m.bot_grn, m.person_grn, 'out', @body, m.id
FROM registered_bot_mail m JOIN registered_bots b ON b.grn = m.bot_grn
JOIN org_members s ON s.org_grn = b.org_grn AND s.user_grn = m.person_grn
WHERE m.id = @id AND m.direction = 'in'
  AND b.owner_grn = @owner_grn AND b.desktop = @desktop
RETURNING id, bot_grn, person_grn, direction, body, in_reply_to, created_at;

-- name: ListRegisteredBotReplies :many
SELECT id, bot_grn, person_grn, direction, body, in_reply_to, created_at
FROM registered_bot_mail
WHERE person_grn = @person_grn AND direction = 'out' AND created_at < @before
ORDER BY created_at DESC, id
LIMIT @max;

-- name: HoldMembership :exec
SELECT 1 FROM org_members WHERE org_grn = @org_grn AND user_grn = @user_grn FOR UPDATE;
