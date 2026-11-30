# Reliability

Ingest at-least-once است: نمونه بعد از validate در حافظه می‌ماند تا `InsertReports` موفق شود. اگر ClickHouse خطا بدهد بچ به جلوی صف برمی‌گردد و در تیکر بعدی دوباره نوشته می‌شود. خطا **لاگ** می‌شود؛ دور ریخته نمی‌شود مگر صف از `INGEST_MAX_PENDING` (پیش‌فرض `BATCH_SIZE * 8`) بگذرد.

تکراری با همان `(device_id, event_time, event_id)` در `metrics_raw` با `ReplacingMergeTree` بعد از merge / `FINAL` یکی می‌شود. materialized view روی **هر insert** اجرا می‌شود؛ پس تکرار قبل از merge می‌تواند سطل 1m/1h/1d را کمی بالا ببرد. برای چالش این قابل قبول است (نمودار سال از 1d است و تکرار ingest نادر است).

| Failure | Behavior |
|---------|----------|
| ClickHouse down | Health خراب؛ insert fail → لاگ + retry در حافظه؛ اگر سقف pending پر شود قدیمی‌ترین‌ها drop می‌شوند |
| Duplicate POST همان event_id | raw بعد از FINAL یک ردیف؛ HTTP هر دو بار 202 |
| Slow WS client | Drop when buffer full |
| Graceful shutdown | SIGTERM → HTTP/gRPC stop، flush بچ محلی (صبر تا پایان insert) |
