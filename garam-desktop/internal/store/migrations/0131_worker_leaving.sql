-- A lead bot whose deletion was asked for, until its workers' records are
-- removed (ADR-0505 decision 12).
CREATE TABLE worker_leaving (bot TEXT PRIMARY KEY) STRICT;
