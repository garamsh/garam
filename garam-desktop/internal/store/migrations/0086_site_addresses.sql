-- The addresses inside a network that the owner confirmed for each name
-- a bot's secrets and services go to (ADR-0449), with those the name
-- answers now that wait to be confirmed (found), and those no one can
-- confirm (barred).
CREATE TABLE site_addresses (
    host TEXT NOT NULL,
    address TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('confirmed', 'found', 'barred')),
    PRIMARY KEY (host, address, state)
) STRICT;

-- The names the owner has yet to be told of: their addresses were taken
-- as confirmed when this list began.
CREATE TABLE site_addresses_taken (
    host TEXT NOT NULL PRIMARY KEY
) STRICT;

-- One row once the names there were at the first start have been taken.
CREATE TABLE site_addresses_begun (
    id INTEGER NOT NULL PRIMARY KEY CHECK (id = 1)
) STRICT;
