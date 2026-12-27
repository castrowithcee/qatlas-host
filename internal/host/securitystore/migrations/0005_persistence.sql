-- Traces of programs that run again by themselves or with the rights of root. Every one the watch ever saw is kept
-- under its key, which holds the digest of the content; finding marks one that was new and unexplained when first seen.
-- A finding is open while known_at is NULL.
CREATE TABLE trace (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	key TEXT NOT NULL UNIQUE,
	ts INTEGER NOT NULL,
	kind TEXT NOT NULL,
	path TEXT NOT NULL,
	user TEXT NOT NULL,
	target TEXT NOT NULL,
	finding INTEGER NOT NULL,
	known_at INTEGER,
	gone_at INTEGER
);
CREATE INDEX trace_gone_at ON trace (gone_at);
