-- The failures of the containers as the monitor found them, and the restarts it made to repair them. A container
-- is named by stack and container name, so its history survives a recreate. ts is the time in UTC unix seconds.
CREATE TABLE container_failures (
    ts        INTEGER NOT NULL,
    stack     TEXT    NOT NULL,
    container TEXT    NOT NULL,
    PRIMARY KEY (stack, container, ts)
) WITHOUT ROWID;

CREATE TABLE container_repairs (
    ts        INTEGER NOT NULL,
    stack     TEXT    NOT NULL,
    container TEXT    NOT NULL,
    PRIMARY KEY (stack, container, ts)
) WITHOUT ROWID;
