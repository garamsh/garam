-- The platform renames its agents to bots (ADR-0203): every
-- grn:<org>/iam/agent/<id> cowork keeps becomes
-- grn:<org>/iam/bot/<id>. Only columns that hold a GRN are rewritten;
-- what a person wrote in a body or a description stays as written.
--
-- There is no down migration: a bot declared as one before this ran is
-- indistinguishable afterwards from a rewritten agent. A second run
-- finds no agent GRN and changes nothing, so a rollback past this
-- version can apply it again.
BEGIN;

CREATE FUNCTION pg_temp.bot_grn(p_grn text) RETURNS text
LANGUAGE sql IMMUTABLE AS $$
    SELECT regexp_replace(p_grn, '^(grn:[^/]+/iam/)agent/', '\1bot/')
$$;

UPDATE pages SET created_by = pg_temp.bot_grn(created_by)
    WHERE created_by <> pg_temp.bot_grn(created_by);
UPDATE channels SET created_by = pg_temp.bot_grn(created_by)
    WHERE created_by <> pg_temp.bot_grn(created_by);

-- A channel may list one record under both names; the bot row stays.
DELETE FROM channel_members a USING channel_members b
    WHERE a.member <> pg_temp.bot_grn(a.member)
      AND b.org = a.org AND b.channel_id = a.channel_id
      AND b.member = pg_temp.bot_grn(a.member);
UPDATE channel_members SET member = pg_temp.bot_grn(member)
    WHERE member <> pg_temp.bot_grn(member);

UPDATE messages SET author = pg_temp.bot_grn(author)
    WHERE author <> pg_temp.bot_grn(author);
-- Mentions keep their order, and one named under both names is kept
-- once, where it was first.
UPDATE messages SET mentions = ARRAY(
        SELECT pg_temp.bot_grn(m)
        FROM unnest(mentions) WITH ORDINALITY AS u (m, n)
        GROUP BY pg_temp.bot_grn(m)
        ORDER BY min(n))
    WHERE EXISTS (SELECT 1 FROM unnest(mentions) AS m WHERE m <> pg_temp.bot_grn(m));

UPDATE tasks SET assignee = pg_temp.bot_grn(assignee)
    WHERE assignee <> pg_temp.bot_grn(assignee);
UPDATE tasks SET created_by = pg_temp.bot_grn(created_by)
    WHERE created_by <> pg_temp.bot_grn(created_by);
UPDATE task_comments SET author = pg_temp.bot_grn(author)
    WHERE author <> pg_temp.bot_grn(author);
UPDATE artifacts SET created_by = pg_temp.bot_grn(created_by)
    WHERE created_by <> pg_temp.bot_grn(created_by);
UPDATE artifact_versions SET created_by = pg_temp.bot_grn(created_by)
    WHERE created_by <> pg_temp.bot_grn(created_by);

DROP FUNCTION pg_temp.bot_grn(text);

COMMIT;
