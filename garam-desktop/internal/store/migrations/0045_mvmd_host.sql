-- What this PC's mvmd came to for garam (ADR-0263): the state of the
-- one setup the app ran, and where it is ready, the Machine API's URL
-- and the paths of garam's caller files. One row at most; no key or
-- secret value is kept here.
CREATE TABLE mvmd_host (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    state TEXT NOT NULL,
    machine_api TEXT NOT NULL,
    certificate TEXT NOT NULL,
    key_file TEXT NOT NULL,
    ca TEXT NOT NULL,
    not_after INTEGER NOT NULL,
    missing TEXT NOT NULL,
    error TEXT NOT NULL,
    set_up_at INTEGER NOT NULL
) STRICT;
