-- A lead bot whose deletion was asked for, until its workers' records are
-- removed (ADR-0505 decision 12).
CREATE TABLE worker_leaving (bot TEXT PRIMARY KEY) STRICT;

-- The daemon's identity of the lead a worker was started for, which a bot
-- made again under the name does not share.
ALTER TABLE workers ADD COLUMN lead_identity TEXT NOT NULL DEFAULT '';
