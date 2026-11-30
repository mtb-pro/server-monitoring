# Load test results — HTTP batch → ClickHouse

Repeat: `API_URL=http://127.0.0.1:18080 STEPS=25,50,100,200,500,1000,2000,4000,8000 DURATION=15 ./scripts/load/run.sh`

## Hardware

- **CPU:** 13th Gen Intel Core i9-13900HX, 32 threads, up to 5.4 GHz
- **RAM:** 31 GiB
- **OS:** Ubuntu, kernel 6.8.0-90-generic x86_64
- **Date:** 2026-11-29

## Setup under test

- API: in-process batch → ClickHouse
- ClickHouse Compose container
- Simulator: 1 intended report/device/s, `SIM_CONCURRENCY=256`
- Year charts against seeded `device-0001` / `metrics_1d`

## Numbers (15 s per step)

| Devices | Write rps | Fail | vs 1 Hz | Query 5m (s) | Query 1y (s) | Host CPU % |
|--------:|----------:|-----:|---------|-------------:|-------------:|-----------:|
| 25 | 25 | 0 | ok | 0.013 | 0.026 | 3.4 |
| 50 | 50 | 0 | ok | 0.012 | 0.031 | 3.7 |
| 100 | 100 | 0 | ok | 0.013 | 0.030 | 4.7 |
| 200 | 200 | 0 | ok | 0.013 | 0.032 | 6.6 |
| 500 | 500 | 0 | ok | 0.019 | 0.043 | 11.7 |
| **1000** | **1000** | 0 | **last 1:1** | 0.016 | 0.032 | 6.7 |
| 2000 | **1153** | 0 | miss (peak rps) | 0.014 | 0.020 | 13.8 |
| 4000 | 865 | 0 | miss, rps drops | 0.015 | 0.035 | 6.1 |
| 8000 | 771 | 0 | miss, worse | 0.009 | 0.026 | 20.6 |

HTTP errors stayed **zero**. The system did not crash; it **stopped keeping one sample per device per second**.

## Graphs

### Write rate

![write rate](write_rate.svg)

Peak ~**1150 writes/s** at 2000 devices, then down as each simulator round waits for all devices (`WaitGroup` + concurrency 256).

### Chart query latency (1 year)

![query 1y](query_latency.svg)

Always **&lt; 50 ms**. 5-minute: [query_latency_5m.svg](query_latency_5m.svg).

### Host CPU

![cpu](resources.svg)

CPU is not the wall (max ~21% at 8000). The wall is **round-trip HTTP ingest + simulator waiting for a full round**.

## Bottleneck

**Highest 1 Hz fidelity:** **1000 devices**.

**Highest raw ingest:** **~1150 POST/s** (at 2000 devices).

Past that, adding devices **lowers** achieved rps because one tick must finish 4000–8000 HTTP POSTs before the next tick, with only 256 in flight.

Chart read path stayed healthy the whole time (`metrics_1d`).

## If device count reaches 10 000

We did not run 10 000; 8000 already delivers only **~770/s** (~8% of the 10 000/s target).

- **First thing that breaks:** the **1-second sampling contract**, around **1000–2000 devices** on this HTTP-per-sample design — not ClickHouse queries, not process crash.
- **What to change:** چند نمونه در یک HTTP (یا استریم)؛ concurrency بالاتر / چند API؛ بچ insert همان ۱۰k–۱۰۰k ردیف تا merge در ClickHouse ارزان بماند.

Raw CSV: [results.csv](results.csv). Hardware dump: [hardware.txt](hardware.txt).
