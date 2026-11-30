-- History seed writes 1-minute aggregates directly.
-- metrics_raw TTL is 7 days, so year-long rows must not go through raw.
-- 1h/1d fill from materialized views on this insert.
-- Override device: clickhouse-client --param_id=device-0002 --queries-file …

INSERT INTO monitoring.devices (id, name, created_at, last_seen)
VALUES ({id:String}, {id:String}, now64(3), now64(3));

INSERT INTO monitoring.metrics_1m
(
    device_id, bucket, sensor,
    v_min, v_max, v_sum, v_count, v_first, v_last, first_ts, last_ts
)
SELECT
    {id:String} AS device_id,
    toStartOfMinute(now64(3) - toIntervalMinute(number)) AS bucket,
    sensor,
    CAST(value AS Decimal32(3)) AS v_min,
    CAST(value AS Decimal32(3)) AS v_max,
    CAST(value AS Decimal64(3)) AS v_sum,
    1 AS v_count,
    CAST(value AS Decimal32(3)) AS v_first,
    CAST(value AS Decimal32(3)) AS v_last,
    now64(3) - toIntervalMinute(number) AS first_ts,
    now64(3) - toIntervalMinute(number) AS last_ts
FROM numbers(365 * 24 * 60)
ARRAY JOIN
    ['cpu_usage', 'memory_usage', 'disk_usage', 'disk_busy', 'network_in', 'network_out', 'fan_speed'] AS sensor,
    [
        round(40 + 18 * sin(number / 90)  + (number % 11) * 0.05, 3),
        round(50 + 10 * sin(number / 180) + (number % 7)  * 0.08, 3),
        round(45 +  5 * sin(number / 1440), 3),
        round(20 + 15 * sin(number / 30)  + (number % 5)  * 0.1, 3),
        round(25 + 20 * sin(number / 45), 3),
        round(22 + 18 * sin(number / 40), 3),
        round(35 + 12 * sin(number / 120), 3)
    ] AS value;
