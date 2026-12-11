-- The item a hand-off's wake is about (ADR-0219 decision 15), empty for
-- any other message. A hand-off is chat, so it wakes as chat does.
ALTER TABLE messages ADD COLUMN item TEXT NOT NULL DEFAULT '';
-- A hand-off to a person is told of once, as a reply is.
CREATE INDEX unnotified_hand_offs ON messages (seq) WHERE item != '' AND state = 'sent' AND notified = 0;
