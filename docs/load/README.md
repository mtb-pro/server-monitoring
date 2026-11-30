# Load tests

شبیه‌ساز: ۱ POST به ازای هر دستگاه در ثانیه، concurrency 256. سخت‌افزار: i9-13900HX، 31 GiB.

تا **۱۰۰۰ دستگاه** نرخ ۱ هرتز کامل است. گراف‌ها: نوشتن، تأخیر نمودار، CPU، دیسک. گزارش: [RESULTS.md](RESULTS.md).

```bash
docker stop server-monitoring-simulator
OUT_DIR=docs/load API_URL=http://127.0.0.1:18080 \
  STEPS=25,50,100,200,500,1000,2000,4000,8000 DURATION=15 ./scripts/load/run.sh
```
