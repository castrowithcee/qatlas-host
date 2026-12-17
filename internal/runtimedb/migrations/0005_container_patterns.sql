-- The containers that fail again and again at the same time of day, whose single failures are reported as a
-- summary. usual is the time of one failure of the pattern, which gives the time of day; reported is when the
-- last message with the failures went out. Both are in UTC unix seconds.
CREATE TABLE container_patterns (
    stack     TEXT    NOT NULL,
    container TEXT    NOT NULL,
    usual     INTEGER NOT NULL,
    reported  INTEGER NOT NULL,
    PRIMARY KEY (stack, container)
) WITHOUT ROWID;
