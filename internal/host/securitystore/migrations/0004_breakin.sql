-- The failed logins of the last day or so, to tell whether a successful one followed many of them. seq counts the
-- events of one second, so reading the same events again adds nothing.
CREATE TABLE login_failure (
	ts INTEGER NOT NULL,
	seq INTEGER NOT NULL,
	address TEXT NOT NULL,
	PRIMARY KEY (ts, seq)
) WITHOUT ROWID;
CREATE INDEX login_failure_address ON login_failure (address, ts);

-- Suspicions of a break-in. A row is open while cleared_at is NULL; at most one is open for an account and address.
CREATE TABLE suspicion (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	ts INTEGER NOT NULL,
	user TEXT NOT NULL,
	address TEXT NOT NULL,
	failures INTEGER NOT NULL,
	banned_by TEXT NOT NULL,
	cleared_at INTEGER,
	cleared_reason TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX suspicion_open ON suspicion (address, user) WHERE cleared_at IS NULL;
CREATE INDEX suspicion_cleared_at ON suspicion (cleared_at);
