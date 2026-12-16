-- Container metrics: one row per container and minute, and one per container and closed hour. The container is
-- named by stack and container name, so its history survives a recreate; container_id tells recreates apart.
-- The t_* columns hold the cumulative counters of the cgroup as read, the base of the next increment; the other
-- counters hold the increment since the previous reading. cpu_percent is NULL where there was no earlier reading.
CREATE TABLE container_metrics_raw (
    ts              INTEGER NOT NULL,
    stack           TEXT    NOT NULL,
    container       TEXT    NOT NULL,
    service         TEXT    NOT NULL,
    container_id    TEXT    NOT NULL,
    cpu_percent     REAL,
    memory          INTEGER NOT NULL,
    pids            INTEGER NOT NULL,
    memory_limit    INTEGER NOT NULL,
    pids_limit      INTEGER NOT NULL,
    cpu_limit_milli INTEGER NOT NULL,
    oom             INTEGER NOT NULL,
    oom_kill        INTEGER NOT NULL,
    pids_hits       INTEGER NOT NULL,
    periods         INTEGER NOT NULL,
    throttled       INTEGER NOT NULL,
    throttled_usec  INTEGER NOT NULL,
    t_cpu_usec      INTEGER NOT NULL,
    t_oom           INTEGER NOT NULL,
    t_oom_kill      INTEGER NOT NULL,
    t_pids_hits     INTEGER NOT NULL,
    t_periods       INTEGER NOT NULL,
    t_throttled     INTEGER NOT NULL,
    t_throttled_usec INTEGER NOT NULL,
    PRIMARY KEY (stack, container, ts)
) WITHOUT ROWID;
CREATE INDEX container_metrics_raw_ts ON container_metrics_raw (ts);

CREATE TABLE container_metrics_hour (
    hour            INTEGER NOT NULL,
    stack           TEXT    NOT NULL,
    container       TEXT    NOT NULL,
    service         TEXT    NOT NULL,
    samples         INTEGER NOT NULL,
    cpu_samples     INTEGER NOT NULL,
    memory_min      INTEGER NOT NULL,
    memory_avg      REAL    NOT NULL,
    memory_max      INTEGER NOT NULL,
    memory_p95      INTEGER NOT NULL,
    cpu_min         REAL,
    cpu_avg         REAL,
    cpu_max         REAL,
    cpu_p95         REAL,
    pids_min        INTEGER NOT NULL,
    pids_avg        REAL    NOT NULL,
    pids_max        INTEGER NOT NULL,
    pids_p95        INTEGER NOT NULL,
    memory_limit    INTEGER NOT NULL,
    pids_limit      INTEGER NOT NULL,
    cpu_limit_milli INTEGER NOT NULL,
    oom             INTEGER NOT NULL,
    oom_kill        INTEGER NOT NULL,
    pids_hits       INTEGER NOT NULL,
    periods         INTEGER NOT NULL,
    throttled       INTEGER NOT NULL,
    throttled_usec  INTEGER NOT NULL,
    PRIMARY KEY (stack, container, hour)
) WITHOUT ROWID;
CREATE INDEX container_metrics_hour_hour ON container_metrics_hour (hour);
