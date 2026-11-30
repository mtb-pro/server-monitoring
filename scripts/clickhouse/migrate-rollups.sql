-- Apply on an existing volume (init.sql runs only on first empty data dir).
-- Does not rewrite metrics_raw ORDER BY (immutable). Fresh volume uses init.sql.

CREATE TABLE IF NOT EXISTS monitoring.metrics_1h
(
    device_id String,
    bucket    DateTime('UTC'),
    sensor    LowCardinality(String),
    v_min     Decimal32(3),
    v_max     Decimal32(3),
    v_sum     Decimal64(3),
    v_count   UInt64,
    v_first   Decimal32(3),
    v_last    Decimal32(3),
    first_ts  DateTime64(3, 'UTC'),
    last_ts   DateTime64(3, 'UTC')
)
ENGINE = MergeTree()
PARTITION BY toYYYYMM(bucket)
ORDER BY (device_id, sensor, bucket)
TTL bucket + INTERVAL 400 DAY;

CREATE TABLE IF NOT EXISTS monitoring.metrics_1d
(
    device_id String,
    bucket    DateTime('UTC'),
    sensor    LowCardinality(String),
    v_min     Decimal32(3),
    v_max     Decimal32(3),
    v_sum     Decimal64(3),
    v_count   UInt64,
    v_first   Decimal32(3),
    v_last    Decimal32(3),
    first_ts  DateTime64(3, 'UTC'),
    last_ts   DateTime64(3, 'UTC')
)
ENGINE = MergeTree()
PARTITION BY toYYYYMM(bucket)
ORDER BY (device_id, sensor, bucket)
TTL bucket + INTERVAL 400 DAY;

CREATE MATERIALIZED VIEW IF NOT EXISTS monitoring.metrics_1h_mv TO monitoring.metrics_1h AS
SELECT
    device_id,
    toStartOfHour(bucket) AS bucket,
    sensor,
    min(v_min) AS v_min,
    max(v_max) AS v_max,
    sum(v_sum) AS v_sum,
    sum(v_count) AS v_count,
    argMin(v_first, metrics_1m.first_ts) AS v_first,
    argMax(v_last, metrics_1m.last_ts) AS v_last,
    min(metrics_1m.first_ts) AS first_ts,
    max(metrics_1m.last_ts) AS last_ts
FROM monitoring.metrics_1m
GROUP BY device_id, bucket, sensor;

CREATE MATERIALIZED VIEW IF NOT EXISTS monitoring.metrics_1d_mv TO monitoring.metrics_1d AS
SELECT
    device_id,
    toStartOfDay(bucket) AS bucket,
    sensor,
    min(v_min) AS v_min,
    max(v_max) AS v_max,
    sum(v_sum) AS v_sum,
    sum(v_count) AS v_count,
    argMin(v_first, metrics_1h.first_ts) AS v_first,
    argMax(v_last, metrics_1h.last_ts) AS v_last,
    min(metrics_1h.first_ts) AS first_ts,
    max(metrics_1h.last_ts) AS last_ts
FROM monitoring.metrics_1h
GROUP BY device_id, bucket, sensor;

INSERT INTO monitoring.metrics_1h
SELECT
    device_id,
    toStartOfHour(bucket) AS bucket,
    sensor,
    min(v_min) AS v_min,
    max(v_max) AS v_max,
    sum(v_sum) AS v_sum,
    sum(v_count) AS v_count,
    argMin(v_first, metrics_1m.first_ts) AS v_first,
    argMax(v_last, metrics_1m.last_ts) AS v_last,
    min(metrics_1m.first_ts) AS first_ts,
    max(metrics_1m.last_ts) AS last_ts
FROM monitoring.metrics_1m
GROUP BY device_id, bucket, sensor;

INSERT INTO monitoring.metrics_1d
SELECT
    device_id,
    toStartOfDay(bucket) AS bucket,
    sensor,
    min(v_min) AS v_min,
    max(v_max) AS v_max,
    sum(v_sum) AS v_sum,
    sum(v_count) AS v_count,
    argMin(v_first, metrics_1h.first_ts) AS v_first,
    argMax(v_last, metrics_1h.last_ts) AS v_last,
    min(metrics_1h.first_ts) AS first_ts,
    max(metrics_1h.last_ts) AS last_ts
FROM monitoring.metrics_1h
GROUP BY device_id, bucket, sensor;
