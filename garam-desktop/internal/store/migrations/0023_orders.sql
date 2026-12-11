-- The Store's orders (ADR-0235). An order runs as one item of the
-- product it was placed on. item and product name no row: a removed
-- product takes its items with it and its orders are then read as
-- withdrawn, or as delivered where the result was already kept.
-- result and delivered_at are NULL until the item is done.
CREATE TABLE orders (
	seq          INTEGER PRIMARY KEY,
	id           TEXT NOT NULL UNIQUE,
	product      TEXT NOT NULL,
	organization TEXT NOT NULL,
	orderer      TEXT NOT NULL REFERENCES participants (id),
	title        TEXT NOT NULL,
	request      TEXT NOT NULL,
	item         TEXT NOT NULL UNIQUE,
	placed_at    INTEGER NOT NULL,
	result       TEXT,
	delivered_at INTEGER
);
CREATE INDEX orders_orderer ON orders (orderer);
CREATE INDEX orders_organization ON orders (organization);
