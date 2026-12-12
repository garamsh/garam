-- name: ResolvesParticipant :one
SELECT (
    EXISTS (SELECT 1 FROM org_members m WHERE m.org_grn = @org_grn AND m.user_grn = @who)
 OR EXISTS (SELECT 1 FROM agents a WHERE a.org_grn = @org_grn AND a.grn = @who)
 OR EXISTS (SELECT 1 FROM registered_bots b WHERE b.org_grn = @org_grn AND b.grn = @who AND b.state = 'active')
)::boolean AS found;

-- name: InGroup :one
SELECT EXISTS (
    SELECT 1 FROM groups g JOIN group_members m ON m.group_grn = g.grn
    WHERE g.org_grn = @org_grn AND g.grn = @group_grn AND m.member_grn = @who
)::boolean AS found;

-- name: InsertMessage :one
INSERT INTO org_messages (org_grn, sender_grn, recipient_grn, to_group, body, replied_to)
VALUES (@org_grn, @sender_grn, @recipient_grn, @to_group, @body, sqlc.narg('replied_to'))
RETURNING id, seq, sent_at;

-- name: InConversation :one
SELECT EXISTS (
    SELECT 1 FROM org_messages m
    WHERE m.org_grn = @org_grn AND m.id = @id AND (
        (@is_group::boolean AND m.to_group AND m.recipient_grn = @peer)
     OR (NOT @is_group::boolean AND NOT m.to_group
         AND ((m.sender_grn = @me AND m.recipient_grn = @peer) OR (m.sender_grn = @peer AND m.recipient_grn = @me)))
    )
)::boolean AS found;

-- name: ConversationMessages :many
SELECT id, seq, sender_grn, recipient_grn, to_group, body, replied_to, sent_at FROM (
    SELECT m.id, m.seq, m.sender_grn, m.recipient_grn, m.to_group, m.body, m.replied_to, m.sent_at
    FROM org_messages m
    WHERE m.org_grn = @org_grn AND (
        (@is_group::boolean AND m.to_group AND m.recipient_grn = @peer)
     OR (NOT @is_group::boolean AND NOT m.to_group
         AND ((m.sender_grn = @me AND m.recipient_grn = @peer) OR (m.sender_grn = @peer AND m.recipient_grn = @me)))
    )
    ORDER BY m.seq DESC LIMIT @max
) latest ORDER BY seq;

-- name: ListConversations :many
WITH mine AS (
    SELECT g.grn AS with_grn, true AS is_group
    FROM groups g JOIN group_members m ON m.group_grn = g.grn
    WHERE g.org_grn = @org_grn AND m.member_grn = @me
), direct AS (
    SELECT DISTINCT CASE WHEN sender_grn = @me THEN recipient_grn ELSE sender_grn END AS with_grn, false AS is_group
    FROM org_messages
    WHERE org_grn = @org_grn AND NOT to_group AND (sender_grn = @me OR recipient_grn = @me)
), every AS (
    SELECT with_grn, is_group FROM mine UNION ALL SELECT with_grn, is_group FROM direct
)
SELECT c.with_grn::text AS with_grn, c.is_group::boolean AS is_group,
       l.id AS last_id, l.seq AS last_seq, COALESCE(l.sender_grn, '')::text AS last_sender, COALESCE(l.recipient_grn, '')::text AS last_recipient,
       COALESCE(l.to_group, false)::boolean AS last_to_group, COALESCE(l.body, '')::text AS last_body, l.replied_to AS last_replied_to, l.sent_at AS last_sent_at,
       (SELECT count(*) FROM org_messages u
        WHERE u.org_grn = @org_grn AND u.sender_grn <> @me AND u.seq > COALESCE(r.read_seq, 0) AND (
            (c.is_group AND u.to_group AND u.recipient_grn = c.with_grn)
         OR (NOT c.is_group AND NOT u.to_group AND u.sender_grn = c.with_grn AND u.recipient_grn = @me)
        ))::int AS unread
FROM every c
LEFT JOIN LATERAL (
    SELECT m.id, m.seq, m.sender_grn, m.recipient_grn, m.to_group, m.body, m.replied_to, m.sent_at
    FROM org_messages m
    WHERE m.org_grn = @org_grn AND (
        (c.is_group AND m.to_group AND m.recipient_grn = c.with_grn)
     OR (NOT c.is_group AND NOT m.to_group
         AND ((m.sender_grn = @me AND m.recipient_grn = c.with_grn) OR (m.sender_grn = c.with_grn AND m.recipient_grn = @me)))
    )
    ORDER BY m.seq DESC LIMIT 1
) l ON true
LEFT JOIN org_chat_reads r ON r.org_grn = @org_grn AND r.reader_grn = @me AND r.conversation = c.with_grn
ORDER BY l.seq DESC NULLS LAST, c.with_grn
LIMIT @max;

-- name: MarkConversationRead :exec
INSERT INTO org_chat_reads (org_grn, reader_grn, conversation, read_seq)
SELECT @org_grn, @me, @peer, COALESCE(max(m.seq), 0)
FROM org_messages m
WHERE m.org_grn = @org_grn AND (
    (@is_group::boolean AND m.to_group AND m.recipient_grn = @peer)
 OR (NOT @is_group::boolean AND NOT m.to_group
     AND ((m.sender_grn = @me AND m.recipient_grn = @peer) OR (m.sender_grn = @peer AND m.recipient_grn = @me)))
)
ON CONFLICT (org_grn, reader_grn, conversation)
DO UPDATE SET read_seq = GREATEST(org_chat_reads.read_seq, EXCLUDED.read_seq);
