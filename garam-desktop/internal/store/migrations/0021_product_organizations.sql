-- Products belong to an organization and carry what the Store shows of
-- them (ADR-0230, #2482). organization is the joined organization's
-- identifier, kept as text with no reference so that a product of an
-- organization this PC left stays in the hub, hidden, until the PC
-- joins it again. An empty organization is a product made before
-- products had one: it goes to the current organization the first time
-- the hub reads products with one chosen.
ALTER TABLE products ADD COLUMN organization TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN promotion_title TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN promotion_summary TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN promotion_introduction TEXT NOT NULL DEFAULT '';
-- A data: URL of a PNG, JPEG, WebP or GIF, empty for none.
ALTER TABLE products ADD COLUMN promotion_image TEXT NOT NULL DEFAULT '';
ALTER TABLE products ADD COLUMN published INTEGER NOT NULL DEFAULT 0 CHECK (published IN (0, 1));
CREATE INDEX products_organization ON products (organization);

-- Products already kept go to the organization the app works in, or
-- else the first one this PC joined; with none joined they wait.
UPDATE products SET organization = COALESCE(
	(SELECT organization FROM current_organization WHERE id = 1),
	(SELECT id FROM organizations ORDER BY seq LIMIT 1),
	'');
