-- The warnings about a container near a limit that were sent, so a restart of the service does not send them
-- again while the situation lasts. ts is when the container was last seen near the limit; the rows of a situation
-- that ended are deleted by the assessment, the retention only collects what it left behind.
CREATE TABLE limit_notices (
    stack       TEXT    NOT NULL,
    container   TEXT    NOT NULL,
    resource    TEXT    NOT NULL,
    limit_value REAL    NOT NULL,
    ts          INTEGER NOT NULL,
    PRIMARY KEY (stack, container, resource, limit_value)
) WITHOUT ROWID;
