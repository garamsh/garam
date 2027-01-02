-- Whether the owner began the message by a press over given work
-- (ADR-0506 decision 5): it is no turn of the owner's own words.
ALTER TABLE messages ADD COLUMN of_given INTEGER NOT NULL DEFAULT 0;
