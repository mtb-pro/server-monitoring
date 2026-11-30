# Data Model (ClickHouse)

## `devices`

| Column | Type |
|--------|------|
| id | String |
| name | String |
| created_at | DateTime64 |
| last_seen | DateTime64 |

Engine: `ReplacingMergeTree(last_seen)`.

## `metrics_raw`

یک ردیف per event — هفت سنسور **`Decimal32(3)`** (درصد ۰–۱۰۰ با حداکثر ۳ رقم اعشار)، `device_id`, `event_id`, `event_time`.

`Decimal32(3)` همان ۴ بایت `Float32` است؛ دقت ثابت اعشاری دارد نه ممیز شناور.

## `metrics_1m` / `metrics_1h` / `metrics_1d`

فرمت long: per `device_id`, `sensor`, `bucket` — min, max, sum, count, first/last.

MV زنجیره: raw → 1m → 1h → 1d. کوئری بازهٔ یک‌ساله از `metrics_1d` می‌خواند.

`metrics_raw` ORDER BY `(device_id, event_time, event_id)` تا فیلتر دستگاه+بازه از primary index استفاده کند. همان سه‌تایی کلید جایگزینی `ReplacingMergeTree(ingested_at)` است: ingest تکراری eventual یک ردیف می‌ماند (`SELECT … FINAL`).