-- The switch that has this PC take no phone's request to show its code
-- (ADR-0514). It takes them until the person says not.
ALTER TABLE remote_use ADD COLUMN no_requests INTEGER NOT NULL DEFAULT 0;
