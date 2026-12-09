-- The findings of the security assessment. A row is open while gone_at is NULL; a finding that went away and comes
-- back gets a new row. finding is the stable ID of the assessment, check the check that found it, times Unix.
CREATE TABLE finding (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	finding TEXT NOT NULL,
	check_id TEXT NOT NULL,
	urgency TEXT NOT NULL,
	subject TEXT NOT NULL,
	why TEXT NOT NULL,
	first_seen INTEGER NOT NULL,
	gone_at INTEGER
);
CREATE UNIQUE INDEX finding_open ON finding (finding) WHERE gone_at IS NULL;
CREATE INDEX finding_first_seen ON finding (first_seen);
CREATE INDEX finding_gone_at ON finding (gone_at);

-- The score of the last assessment of each day (UTC), ts its Unix time.
CREATE TABLE score (
	day INTEGER PRIMARY KEY,
	ts INTEGER NOT NULL,
	value INTEGER NOT NULL
);
