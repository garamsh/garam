-- The hub no longer keeps products, processes, items or orders: they live
-- on the platform, and a registered bot works them there as itself
-- (ADR-0275). The tables the retired local domain kept are dropped, the
-- children before the tables they reference, and with them the item a
-- hand-off's wake was about, which nothing writes any more.
DROP TABLE orders;
DROP TABLE moves;
DROP TABLE items;
DROP TABLE process_next;
DROP TABLE processes;
DROP TABLE products;
DROP INDEX IF EXISTS unnotified_hand_offs;
ALTER TABLE messages DROP COLUMN item;
