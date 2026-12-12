-- A personal bot a desktop registered with an organization, and the
-- mail between the organization's members and it (ADR-0251).
--
-- The owner's membership is the registration's foreign key, so a person
-- who leaves or is removed from the organization takes their
-- registrations, and the mail they hold, with it. garam draws the bot's
-- identifier; the desktop's own identifier is `local_id`, kept to find
-- the same bot again when the desktop registers its set anew.
CREATE TABLE registered_bots (
    grn           text PRIMARY KEY,
    org_grn       text NOT NULL,
    owner_grn     text NOT NULL,
    desktop       text NOT NULL CHECK (char_length(desktop) BETWEEN 1 AND 128),
    local_id      text NOT NULL CHECK (char_length(local_id) BETWEEN 1 AND 128),
    kind          text NOT NULL CHECK (kind IN ('representative', 'registered')),
    name          text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 128),
    registered_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_grn, owner_grn) REFERENCES org_members (org_grn, user_grn) ON DELETE CASCADE,
    UNIQUE (org_grn, owner_grn, desktop, local_id)
);

CREATE INDEX registered_bots_org_idx ON registered_bots (org_grn);
CREATE INDEX registered_bots_desktop_idx ON registered_bots (owner_grn, desktop);

-- `in` is mail a member sent a registered bot, waiting for its owner's
-- desktop to take it (`taken_at`); `out` is a reply the desktop sent
-- back to that member, answering the mail named by `in_reply_to`.
CREATE TABLE registered_bot_mail (
    id          text PRIMARY KEY DEFAULT gen_random_uuid()::text,
    bot_grn     text NOT NULL REFERENCES registered_bots (grn) ON DELETE CASCADE,
    person_grn  text NOT NULL REFERENCES users (grn) ON DELETE CASCADE,
    direction   text NOT NULL CHECK (direction IN ('in', 'out')),
    body        text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 65536),
    in_reply_to text REFERENCES registered_bot_mail (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    taken_at    timestamptz
);

CREATE INDEX registered_bot_mail_waiting_idx ON registered_bot_mail (bot_grn, created_at)
    WHERE direction = 'in' AND taken_at IS NULL;
CREATE INDEX registered_bot_mail_person_idx ON registered_bot_mail (person_grn, created_at)
    WHERE direction = 'out';

-- A piece of mail is answered once.
CREATE UNIQUE INDEX registered_bot_mail_answer_idx ON registered_bot_mail (in_reply_to)
    WHERE direction = 'out';
