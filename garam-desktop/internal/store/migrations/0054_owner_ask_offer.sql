-- The application a bot asked the owner to send, as JSON, which the
-- owner reads with its SOUL before a register choice sends it
-- (ADR-0335). Empty on every other ask.
ALTER TABLE owner_asks ADD COLUMN offer TEXT NOT NULL DEFAULT '';
