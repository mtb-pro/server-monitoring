# ADR 0001: ClickHouse only

## Context

Time-series با نرخ بالا؛ metadata دستگاه کم‌حجم؛ یک پشته برای اجرا با Compose.

## Decision

فقط ClickHouse برای رجیستری دستگاه و متریک‌ها. Ingest مستقیم با بچ داخل API. صف جدا نیست.

## Alternatives rejected

- PostgreSQL جدا برای device registry — پیچیدگی عملیاتی اضافه.
- Kafka به‌عنوان بافر ingest — رد شد؛ جزئیات در [0002](0002-no-queue.md).
- Timescale / Influx — بدون نیاز به اکوسیستم جدا.

## Consequences

یک سیستم storage؛ DDL/backup فقط ClickHouse. اگر ingest از حدود ۱۰۰۰ نمونه/ثانیه بدون خطا بالاتر برود، اول مدل درخواست را عوض می‌کنیم نه ذخیره‌ساز را.
