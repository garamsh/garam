-- What keeping and removing a worker's folder needs to remember
-- (ADR-0505 decisions 12 to 14). Times are in nanoseconds, 0 for none.
ALTER TABLE workers ADD COLUMN files_seen_at INTEGER NOT NULL DEFAULT 0;
-- Set from a dismissal until a check of its folder answers.
ALTER TABLE workers ADD COLUMN kept_unknown INTEGER NOT NULL DEFAULT 0;
-- Set once a removal of its folder was asked for, until a check finds the
-- folder again.
ALTER TABLE workers ADD COLUMN removing INTEGER NOT NULL DEFAULT 0;
-- When it was last seen held by its lead's stop or the stop switch.
ALTER TABLE workers ADD COLUMN idle_from INTEGER NOT NULL DEFAULT 0;
-- Set while a lead's chat is still to be told that it was dismissed idle.
ALTER TABLE workers ADD COLUMN dismissal_untold INTEGER NOT NULL DEFAULT 0;

-- A side Bot being made for a worker that is not kept yet.
CREATE TABLE worker_making (side_bot TEXT PRIMARY KEY) STRICT;
