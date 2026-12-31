-- The bots the app stopped to switch a bot's isolation and has yet to
-- start again, seat being the seat one of them fills.
CREATE TABLE stopped_bots (
    bot TEXT PRIMARY KEY,
    seat TEXT NOT NULL DEFAULT ''
);
