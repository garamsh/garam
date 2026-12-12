-- A registered bot's own credential and the trace of who opened its
-- mailbox or chat (ADR-0255).
--
-- The credential is a secret the bot presents instead of its owner's
-- session. garam keeps its SHA-256 and nothing else, so it can be
-- checked and never read back. A registered bot holds one: issuing
-- again replaces it. Both tables cascade from the registration, so a
-- registrant who leaves or is removed takes the credential and the
-- trace with them, as they take the mail.
CREATE TABLE registered_bot_credentials (
    bot_grn    text PRIMARY KEY REFERENCES registered_bots (grn) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE CHECK (char_length(token_hash) = 64),
    created_at timestamptz NOT NULL DEFAULT now()
);

-- One entry of the trace: the owner, or a personal bot acting for them,
-- opened this bot's mailbox or chat. `opened_at` is when the desktop
-- says it happened and `recorded_at` when garam stored it. The
-- organization reads the entries; the owner's session does not write
-- them, since the bot's credential does.
CREATE TABLE registered_bot_access_traces (
    id          text PRIMARY KEY DEFAULT gen_random_uuid()::text,
    bot_grn     text NOT NULL REFERENCES registered_bots (grn) ON DELETE CASCADE,
    actor       text NOT NULL CHECK (actor IN ('owner', 'personal_bot')),
    target      text NOT NULL CHECK (target IN ('mailbox', 'chat')),
    opened_at   timestamptz NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX registered_bot_access_traces_bot_idx ON registered_bot_access_traces (bot_grn, opened_at DESC);
