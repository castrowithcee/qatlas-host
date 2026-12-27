-- The session of systemd-logind that the suspicious login opened, with its beginning in microseconds since 1970. Both are
-- empty for a suspicion of an earlier format and where the session was over or could not be told for certain.
ALTER TABLE suspicion ADD COLUMN session TEXT NOT NULL DEFAULT '';
ALTER TABLE suspicion ADD COLUMN session_start INTEGER NOT NULL DEFAULT 0;
