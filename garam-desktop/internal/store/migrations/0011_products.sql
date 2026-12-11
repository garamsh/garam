-- Products, their processes and the items that move along them
-- (ADR-0219 decisions 14 and 15). A manager or an owner is a
-- participant or a group, so it names neither table. Times are
-- nanoseconds since the epoch.
CREATE TABLE products (
	seq     INTEGER PRIMARY KEY,
	id      TEXT NOT NULL UNIQUE,
	name    TEXT NOT NULL,
	manager TEXT NOT NULL
);
CREATE TABLE processes (
	seq     INTEGER PRIMARY KEY,
	id      TEXT NOT NULL UNIQUE,
	product TEXT NOT NULL REFERENCES products (id),
	name    TEXT NOT NULL,
	owner   TEXT NOT NULL
);
CREATE INDEX processes_product ON processes (product);
-- The processes after one, in the order its owner named them. A
-- process named next is not removed.
CREATE TABLE process_next (
	process  TEXT NOT NULL REFERENCES processes (id),
	next     TEXT NOT NULL REFERENCES processes (id),
	position INTEGER NOT NULL,
	PRIMARY KEY (process, next),
	CHECK (process <> next)
);
CREATE INDEX process_next_next ON process_next (next);
-- An item is in one process; a sub-item names its parent. A process
-- holding an item is not removed.
CREATE TABLE items (
	seq        INTEGER PRIMARY KEY,
	id         TEXT NOT NULL UNIQUE,
	product    TEXT NOT NULL REFERENCES products (id),
	process    TEXT NOT NULL REFERENCES processes (id),
	parent     TEXT REFERENCES items (id),
	title      TEXT NOT NULL,
	content    TEXT NOT NULL,
	state      TEXT NOT NULL CHECK (state IN ('open', 'waiting', 'done')),
	changed_at INTEGER NOT NULL
);
CREATE INDEX items_product ON items (product);
CREATE INDEX items_process ON items (process);
CREATE INDEX items_parent ON items (parent);
-- How an item flowed: from a process, empty for its creation, to the
-- processes named as a JSON array, by whom and when, with the wake the
-- move asks of the next owner (process owners as they were, the
-- actor's task, the text) and its outcome, NULL until the waker
-- answers. A move's processes may since have been removed.
CREATE TABLE moves (
	seq          INTEGER PRIMARY KEY,
	id           TEXT NOT NULL UNIQUE,
	item         TEXT NOT NULL REFERENCES items (id),
	from_process TEXT NOT NULL,
	to_processes TEXT NOT NULL,
	actor        TEXT NOT NULL REFERENCES participants (id),
	moved_at     INTEGER NOT NULL,
	task         TEXT NOT NULL,
	from_owner   TEXT NOT NULL,
	to_owner     TEXT NOT NULL,
	wake_text    TEXT NOT NULL,
	woken        TEXT
		CHECK (woken IN ('woken', 'notified', 'held', 'denied', 'not-woken'))
);
CREATE INDEX moves_item ON moves (item);
CREATE INDEX moves_unwoken ON moves (seq) WHERE woken IS NULL;
