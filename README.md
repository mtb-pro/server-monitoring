# Server Monitoring

سیستم دریافت متریک سرور (۷ سنسور ۰–۱۰۰)، ذخیره در ClickHouse، نمودار از ۵ دقیقه تا ۱ سال، و داده زنده.

مسیر: **شبیه‌ساز → API → بچ در حافظه → ClickHouse**. صف جدا نیست.

تصمیم‌ها، ظرفیت و برنامهٔ ۱۰ هزار دستگاه: [`docs/CHALLENGE.md`](docs/CHALLENGE.md).

---

## پیش‌نیاز تست

- Docker و Docker Compose
- `curl` و `python3` (برای smoke و بار)
- برای تست بار: Go مطابق `src/go.mod` (الان **1.26**)
- ایمیج‌ها از **`docker.arvancloud.ir`** می‌آیند (Docker Hub از بعضی شبکه‌ها timeout می‌دهد)

پورت‌های host غیراستانداردند تا با ۸۰۰۰ / ۸۱۲۳ تداخل نگیرند.

---

## ۱. بالا آوردن کل سیستم

از ریشهٔ مخزن:

```bash
docker compose up --build
```

منتظر بمانید تا این‌ها سبز شوند:

- `server-monitoring-clickhouse` healthy
- `server-monitoring-seed` **Exited (0)** — یک سال داده برای `device-0001`
- `server-monitoring-api` healthy
- `server-monitoring-simulator` در حال ارسال زنده

اگر `seed` قبلاً روی همین volume اجرا شده باشد، سریع skip می‌کند و `year seed skip` در لاگ می‌آید.

```bash
docker compose ps
docker logs server-monitoring-seed
docker logs --tail 20 server-monitoring-simulator
```

توقف:

```bash
docker compose down          # دادهٔ ClickHouse می‌ماند (volume)
docker compose down -v       # volume هم پاک می‌شود؛ seed دوباره از صفر می‌زند
```

### آدرس‌ها

| سرویس | آدرس |
|--------|------|
| HTTP API + UI | http://127.0.0.1:**18080** |
| UI | http://127.0.0.1:18080/ui/index.html |
| Health | http://127.0.0.1:18080/health → `{"status":"ok"}` |
| gRPC | `127.0.0.1:15051` |
| ClickHouse HTTP | http://127.0.0.1:**18123** (user `default` / password `clickhouse`) |
| ClickHouse native | `127.0.0.1:19000` |

---

## ۲. تست دستی UI

1. مرورگر: http://127.0.0.1:18080/ui/index.html
2. در Search بخشی از نام دستگاه را بزنید (مثلاً `0001`). جستجو به API می‌رود (`GET /api/v1/devices?q=`)؛ لیست دراپ‌داون از سرور فیلتر می‌شود نه فقط در مرورگر.
3. دستگاه **`device-0001`** را انتخاب کنید.
4. یک یا چند سنسور را تیک بزنید (محور Y ثابت ۰–۱۰۰ است).
5. بازه را عوض کنید: **5 Minutes** تا **1 Year**.
6. **Refresh**. برای ۱ سال باید زیر یک ثانیه پر شود (روی ماشین توسعه حدود ۳۵ms از API).
7. بازه را **5 Minutes** بگذارید. Live به‌طور پیش‌فرض روشن است و هر نمونهٔ تازه‌ذخیره‌شده را به **همان نمودار** اضافه می‌کند. برای بازه‌های بلند (۷ روز / ۱ سال) نقطهٔ ثانیه‌ای مخلوط نمی‌شود؛ همان دکمه را می‌توان خاموش کرد.

اگر لیست دستگاه خالی است: چند ثانیه صبر کنید تا شبیه‌ساز POST بزند، بعد Refresh صفحه.

---

## ۳. Smoke (الزامی برای تکرار نتیجه)

نیاز: `curl` + `python3`. پشته باید بالا باشد.

```bash
chmod +x scripts/smoke.sh
API_URL=http://127.0.0.1:18080 ./scripts/smoke.sh
```

موفق یعنی آخر خروجی `smoke ok` و این‌ها:

- `ok  health`
- `ok  ingest HTTP 202`
- `ok  duplicate event_id FINAL count=1`
- `ok  clickhouse raw rows=…`
- `ok  query chart points=…`
- `ok  devices list`
- `ok  ui served`
- **`ok  year query r=1d points=365`**

اگر سال fail شد (`points=0` یا `r` چیز دیگری است):

```bash
docker compose run --rm seed
API_URL=http://127.0.0.1:18080 ./scripts/smoke.sh
```

اسکریپت یک دستگاه موقت `smoke-…` می‌سازد، ingest می‌کند، از ClickHouse می‌خواند، کوئری کوتاه و کوئری یک‌سالهٔ `device-0001` را می‌زند.

---

## ۴. نمودار یک سال از API (بدون UI)

```bash
TO=$(date -u +%Y-%m-%dT%H:%M:%SZ)
FROM=$(date -u -d '365 days ago' +%Y-%m-%dT%H:%M:%SZ)
curl -sS -w '\n time_total=%{time_total}\n' \
  "http://127.0.0.1:18080/api/v1/metrics/query?device_ids=device-0001&sensors=cpu_usage&from=${FROM}&to=${TO}&max_points=400"
```

در JSON باید `"r":"1d"` باشد و حدود ۳۶۵ نقطه. `time_total` باید خیلی کمتر از ۱ باشد.

---

## ۵. داده در ClickHouse

```bash
# ping
curl -sS -u default:clickhouse http://127.0.0.1:18123/ping

# تاریخچهٔ 1m (device-0001 ≈ یک سال؛ 0002–0005 ≈ هفت روز)
curl -sS -u default:clickhouse --data-binary \
  "SELECT device_id, min(bucket), max(bucket), count() FROM monitoring.metrics_1m GROUP BY device_id ORDER BY device_id LIMIT 8 FORMAT Pretty" \
  http://127.0.0.1:18123/

# ردیف‌های روزانه برای نمودار سال
curl -sS -u default:clickhouse --data-binary \
  "SELECT count() FROM monitoring.metrics_1d WHERE device_id='device-0001' FORMAT TSV" \
  http://127.0.0.1:18123/
```

رمز پیش‌فرض Compose: کاربر `default`، پسورد `clickhouse`.

---

## ۶. شبیه‌ساز

پیش‌فرض Compose: **۵۰ دستگاه**، هر ثانیه یک HTTP، ۷ روز تاریخ bulk برای ۵ دستگاه اول.

تعداد دستگاه را عوض کنید:

```bash
# مثال: ۱۰۰ دستگاه زنده (تاریخ را دست نزنید)
docker compose up -d --no-deps
docker compose stop simulator
docker compose run --rm -e SIM_DEVICES=100 simulator
```

یا در `docker-compose.yml` فیلد `SIM_DEVICES` را عوض کنید و `docker compose up -d simulator`.

متغیرهای مفید:

| متغیر | معنی | پیش‌فرض Compose |
|--------|------|-----------------|
| `SIM_DEVICES` | تعداد دستگاه زنده | 50 |
| `SIM_RATE_SEC` | فاصلهٔ ارسال زنده (ثانیه) | 1 |
| `SIM_API_URL` | آدرس ingest | `http://api:8000/api/v1/metrics` |
| `SIM_HISTORY_DAYS` | روزهای گذشته (bulk به CH) | 7 |
| `SIM_HISTORY_DEVICES` | چند دستگاه اول تاریخ بگیرند | 5 |
| `SIM_CH_URL` | ClickHouse HTTP برای تاریخ | `http://clickhouse:8123` |

تاریخ **با POST تکی ساخته نمی‌شود**؛ بدون `SIM_CH_URL` اسکیپ می‌شود.

لاگ زنده هر ۱۰ ثانیه: `stats sent=… failed=…`

---

## ۷. تست بار

اسکریپت از **شبیه‌ساز داخل Compose** جدا است. اول شبیه‌ساز Compose را خاموش کنید وگرنه دو منبع ingest قاطی می‌شوند:

```bash
docker stop server-monitoring-simulator

chmod +x scripts/load/run.sh
API_URL=http://127.0.0.1:18080 \
  STEPS=25,50,100,200,500 \
  DURATION=15 \
  ./scripts/load/run.sh
```

خروجی: `docs/load/results.csv` و SVGها:

- نرخ نوشتن: `write_rate.svg`
- زمان نمودار: `query_latency.svg` و `query_latency_5m.svg`
- منابع: `resources.svg` (CPU)، `disk_write.svg` و `disk_read.svg` (I/O دیسک host)

نتیجهٔ همین ماشین (۱ هرتز تا ۱۰۰۰ دستگاه؛ دیسک گلوگاه نیست): [`docs/load/RESULTS.md`](docs/load/RESULTS.md).

اجرای کامل‌تر (مثل گزارش داخل مخزن؛ چند دقیقه طول می‌کشد):

```bash
OUT_DIR=docs/load API_URL=http://127.0.0.1:18080 \
  STEPS=25,50,100,200,500,1000,2000,4000,8000 DURATION=15 \
  ./scripts/load/run.sh
```

نیاز: `go` برای build شبیه‌ساز روی host.

بعد از بار، شبیه‌ساز Compose را برگردانید:

```bash
docker start server-monitoring-simulator
```

---

## ۸. Ingest دستی (HTTP)

```bash
NOW=$(date -u +%Y-%m-%dT%H:%M:%SZ)
curl -sS -X POST http://127.0.0.1:18080/api/v1/metrics \
  -H 'Content-Type: application/json' \
  -d "{\"device_id\":\"manual-1\",\"event_time\":\"${NOW}\",\"cpu_usage\":11.1,\"memory_usage\":22.2,\"disk_usage\":33.3,\"disk_busy\":4.4,\"network_in\":5.5,\"network_out\":6.6,\"fan_speed\":7.7}"
```

باید HTTP **202** و `event_id` برگردد. بچ حداکثر حدود ۱ ثانیه بعد در ClickHouse دیده می‌شود (`BATCH_FLUSH_MS=1000`). اگر insert fail شود همان بچ دوباره تلاش می‌شود (لاگ خطا). POST تکراری با همان `event_id` و `event_time` در raw بعد از merge یکی است.

لیست دستگاه:

```bash
curl -sS "http://127.0.0.1:18080/api/v1/devices?q=manual&limit=20"
```

---

## ۹. اجرا بدون Docker (فقط API روی host)

ClickHouse را با Compose نگه دارید، API را محلی:

```bash
docker compose up -d clickhouse seed
cp src/.env.example src/.env
# HTTP_ADDRESS=127.0.0.1:18080
# CLICKHOUSE_ADDR=127.0.0.1:19000
cd src && go run .
```

بعد smoke همان `API_URL=http://127.0.0.1:18080` است. شبیه‌ساز Compose را در این حالت روشن نکنید مگر `SIM_API_URL` را به host بدهید.

---

## ۱۰. اگر چیزی کار نکرد

| علامت | کار |
|--------|-----|
| `compose` روی pull گیر می‌کند | رجیستری باید `docker.arvancloud.ir` باشد؛ Docker Hub را مستقیم استفاده نکنید |
| API unhealthy | `docker logs server-monitoring-api` — معمولاً ClickHouse هنوز ready نیست؛ دوباره `up` |
| UI خالی | شبیه‌ساز را چک کنید: `docker logs --tail 30 server-monitoring-simulator` |
| smoke سال fail | `docker compose run --rm seed` بعد دوباره smoke |
| پورت 18080 اشغال | همان پورت در `docker-compose.yml` عوض شود |
| volume قدیمی بدون جدول 1h/1d | یک‌بار: `docker compose down -v && docker compose up --build` یا `scripts/clickhouse/migrate-rollups.sql` |
| تست بار و شبیه‌ساز با هم | `docker stop server-monitoring-simulator` |

Go در Docker باید **1.26** باشد (`golang:1.26-bookworm` در Compose). با 1.23 معمولاً خطای نسخه می‌گیرید.

---

## اسناد کنار تست

| فایل | محتوا |
|------|--------|
| [`docs/CHALLENGE.md`](docs/CHALLENGE.md) | ذخیره‌ساز، نمودار سال، حجم/هزینه، رشد، مهاجرت، عملیات |
| [`docs/load/RESULTS.md`](docs/load/RESULTS.md) | گراف بار (نوشتن، نمودار، CPU، دیسک) و گلوگاه |
| [`docs/adr/0001-storage-selection.md`](docs/adr/0001-storage-selection.md) | چرا ClickHouse |
| [`docs/adr/0002-no-queue.md`](docs/adr/0002-no-queue.md) | چرا صف نیست |
| [`docs/adr/0003-aggregation.md`](docs/adr/0003-aggregation.md) | raw → 1m → 1h → 1d |
| [`TASKS_OPEN.temp.md`](TASKS_OPEN.temp.md) | وضعیت بک‌لاگ چالش |
