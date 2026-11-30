-- اسکیمای اولیهٔ ClickHouse (فقط بار اول volume). زنجیره: raw → 1m → 1h → 1d.
CREATE DATABASE IF NOT EXISTS monitoring;

-- رجیستری دستگاه برای جستجوی UI. ReplacingMergeTree آخرین last_seen را نگه می‌دارد.

CREATE TABLE IF NOT EXISTS monitoring.devices
(
    id         String,
    name       String,
    created_at DateTime64(3, 'UTC') DEFAULT now64(3),
    last_seen  DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(last_seen)
ORDER BY id;

-- نمونهٔ خام ingest. TTL هفت روز؛ نمودار سال از اینجا خوانده نمی‌شود.
-- تکرار (device_id, event_time, event_id) بعد از merge / FINAL یکی می‌شود.
CREATE TABLE IF NOT EXISTS monitoring.metrics_raw
(
    device_id   String,
    event_id    String,
    event_time  DateTime64(3, 'UTC'),
    ingested_at DateTime64(3, 'UTC') DEFAULT now64(3),
    schema_ver  UInt16 DEFAULT 1,
    cpu_usage       Decimal32(3),
    memory_usage    Decimal32(3),
    disk_usage      Decimal32(3),
    disk_busy       Decimal32(3),
    network_in      Decimal32(3),
    network_out     Decimal32(3),
    fan_speed       Decimal32(3)
)
ENGINE = ReplacingMergeTree(ingested_at)
PARTITION BY toYYYYMM(event_time)
ORDER BY (device_id, event_time, event_id)
TTL toDateTime(event_time) + INTERVAL 7 DAY;

-- تجمیع دقیقه‌ای (هر سنسور یک ردیف). منبع نمودار ساعت/چندروز و seed تاریخ.
CREATE TABLE IF NOT EXISTS monitoring.metrics_1m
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

-- تجمیع ساعتی برای بازه‌های هفته/ماه.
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

-- تجمیع روزانه؛ منبع نمودار ۱ ساله (باید زیر ۱ ثانیه لود شود).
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

-- UNION is not allowed in MATERIALIZED VIEW; ARRAY JOIN unpivots the seven sensors.
CREATE MATERIALIZED VIEW IF NOT EXISTS monitoring.metrics_1m_mv TO monitoring.metrics_1m AS
SELECT
    device_id,
    toStartOfMinute(event_time) AS bucket,
    sensor,
    CAST(min(value) AS Decimal32(3)) AS v_min,
    CAST(max(value) AS Decimal32(3)) AS v_max,
    CAST(sum(value) AS Decimal64(3)) AS v_sum,
    count() AS v_count,
    CAST(argMin(value, event_time) AS Decimal32(3)) AS v_first,
    CAST(argMax(value, event_time) AS Decimal32(3)) AS v_last,
    min(event_time) AS first_ts,
    max(event_time) AS last_ts
FROM monitoring.metrics_raw
ARRAY JOIN
    ['cpu_usage', 'memory_usage', 'disk_usage', 'disk_busy', 'network_in', 'network_out', 'fan_speed'] AS sensor,
    [cpu_usage, memory_usage, disk_usage, disk_busy, network_in, network_out, fan_speed] AS value
GROUP BY device_id, bucket, sensor;

-- با هر INSERT به 1m، سطل ساعت پر می‌شود.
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

-- با هر INSERT به 1h، سطل روز پر می‌شود.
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
