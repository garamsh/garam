-- One row once the names of the model keys there were at the first
-- start have been taken, as site_addresses_begun has one for the sites
-- (ADR-0454).
CREATE TABLE site_addresses_models_begun (
    id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1)
) STRICT;
