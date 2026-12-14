-- The bans of the blocking tools (fail2ban, CrowdSec). A row is open while gone_at is NULL: a ban counts once for as
-- long as the tool reports it without a break, and one that comes back after a break gets a new row. first_seen is
-- the first look that saw it, times Unix.
CREATE TABLE ban (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	tool TEXT NOT NULL,
	jail TEXT NOT NULL,
	address TEXT NOT NULL,
	first_seen INTEGER NOT NULL,
	gone_at INTEGER
);
CREATE UNIQUE INDEX ban_open ON ban (tool, jail, address) WHERE gone_at IS NULL;
CREATE INDEX ban_first_seen ON ban (first_seen);
CREATE INDEX ban_gone_at ON ban (gone_at);
