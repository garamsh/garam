-- Where a single host's mvm-proxy listens and the file of the one
-- authority its certificate chains to (mvmd ADR 0108), which the hub
-- hands the daemon with garam's caller (bot ADR 0086). Empty for a PC
-- set up before setup answered them.
ALTER TABLE mvmd_host ADD COLUMN proxy TEXT NOT NULL DEFAULT '';
ALTER TABLE mvmd_host ADD COLUMN proxy_ca TEXT NOT NULL DEFAULT '';
