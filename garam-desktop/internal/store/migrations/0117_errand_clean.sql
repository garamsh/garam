-- Whether the PC knows of no outside words (ADR-0481) in what an errand's
-- Bot holds. One kept before this says nothing of it.
ALTER TABLE errand_workspaces ADD COLUMN clean INTEGER NOT NULL DEFAULT 0;
