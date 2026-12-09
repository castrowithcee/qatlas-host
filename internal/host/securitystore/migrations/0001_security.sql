-- The origins (client addresses) of SSH logins. known is 1 for an origin of the baseline or one an administrator
-- confirmed, 0 for one that was reported and waits for a decision.
CREATE TABLE origin (
	address TEXT PRIMARY KEY,
	known INTEGER NOT NULL,
	first_seen INTEGER NOT NULL,
	last_seen INTEGER NOT NULL
) WITHOUT ROWID;

-- What the last looks saw of administrators, SSH keys and open ports, by kind.
CREATE TABLE state (
	kind TEXT NOT NULL,
	item TEXT NOT NULL,
	PRIMARY KEY (kind, item)
) WITHOUT ROWID;

-- Small counters of the watch: which source has its baseline and where the login read goes on.
CREATE TABLE meta (
	key TEXT PRIMARY KEY,
	value INTEGER NOT NULL
) WITHOUT ROWID;

-- The history of the anomalies, newest last. ts is the Unix time of the event.
CREATE TABLE anomaly (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	ts INTEGER NOT NULL,
	kind TEXT NOT NULL,
	user TEXT NOT NULL,
	address TEXT NOT NULL,
	detail TEXT NOT NULL,
	count INTEGER NOT NULL
);
CREATE INDEX anomaly_ts ON anomaly (ts);
