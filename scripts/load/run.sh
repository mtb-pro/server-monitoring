#!/usr/bin/env bash
# تست بار: تعداد دستگاه را پله‌ای بالا می‌برد، نرخ نوشتن / تأخیر نمودار / CPU و دیسک را اندازه می‌گیرد و SVG می‌سازد.
# شبیه‌ساز Compose را قبل از اجرا خاموش کنید تا دو منبع ingest قاطی نشوند.
# Example: API_URL=http://127.0.0.1:18080 STEPS=25,50,100 DURATION=20 ./scripts/load/run.sh
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
API_URL="${API_URL:-http://127.0.0.1:18080}"
STEPS="${STEPS:-25,50,100,200}"
DURATION="${DURATION:-20}"
OUT_DIR="${OUT_DIR:-$ROOT/docs/load}"
mkdir -p "$OUT_DIR"

command -v python3 >/dev/null
command -v curl >/dev/null
command -v go >/dev/null

BIN="${SIM_BIN:-/tmp/server-monitoring-simulator.bin}"
echo "building simulator…"
(cd "$ROOT/src" && GOPROXY="${GOPROXY:-https://proxy.golang.org,direct}" go build -o "$BIN" ./cmd/simulator)

HW="$OUT_DIR/hardware.txt"
{
  echo "date_utc=$(date -u --iso-8601=seconds)"
  echo "uname=$(uname -a)"
  command -v lscpu >/dev/null && lscpu | grep -E 'Model name|CPU\(s\)|Thread|MHz' || true
  echo "--- memory ---"
  free -h
  echo "--- disk ---"
  df -h / /var/lib/docker 2>/dev/null || df -h /
} >"$HW"

CH_URL="${CH_URL:-http://127.0.0.1:18123}"
CH_USER="${CH_USER:-default}"
CH_PASSWORD="${CH_PASSWORD:-clickhouse}"

ch_raw_count() {
  curl -sS -u "${CH_USER}:${CH_PASSWORD}" --data-binary \
    "SELECT count() FROM monitoring.metrics_raw FORMAT TSV" "${CH_URL}/" 2>/dev/null | tr -d '[:space:]' || echo 0
}

CSV="$OUT_DIR/results.csv"
echo "devices,duration_s,sent,failed,write_rps,fail_ratio,stored_rps,q5m_s,q1y_s,cpu_pct,rss_mb,disk_r_mbs,disk_w_mbs" >"$CSV"

query_sec() {
  local span="$1"
  local from to
  to=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  from=$(date -u -d "$span" +%Y-%m-%dT%H:%M:%SZ)
  curl -sS --max-time 15 -o /dev/null -w '%{time_total}' \
    "${API_URL}/api/v1/metrics/query?device_ids=device-0001&sensors=cpu_usage&from=${from}&to=${to}&max_points=400" \
    || echo 0
}

median3() {
  python3 - <<PY
vals=sorted(float(x) for x in """$1 $2 $3""".split())
print(vals[1])
PY
}

cpu_mem() {
  python3 - <<'PY'
import time
def snap():
    with open("/proc/stat") as f:
        p = f.readline().split()
    idle = float(p[4])
    total = sum(float(x) for x in p[1:])
    return idle, total
a = snap()
time.sleep(0.25)
b = snap()
di, dt = b[0] - a[0], b[1] - a[1]
print("0.0" if dt <= 0 else f"{100 * (1 - di / dt):.1f}")
PY
}

# Whole-disk sector counts (512 B) for host I/O during the step, including ClickHouse in Docker.
disk_snap() {
  python3 - <<'PY'
import re
whole = re.compile(r"^(sd[a-z]+|vd[a-z]+|xvd[a-z]+|nvme\d+n\d+|md\d+|mmcblk\d+)$")
rsec = wsec = 0
try:
    lines = open("/proc/diskstats")
except OSError:
    print("0 0")
    raise SystemExit
for line in lines:
    p = line.split()
    if len(p) < 10 or not whole.match(p[2]):
        continue
    rsec += int(p[5])
    wsec += int(p[9])
print(rsec, wsec)
PY
}

rss_mb() {
  python3 - <<'PY'
import os
mb=0
for pid in os.listdir("/proc"):
    if not pid.isdigit():
        continue
    try:
        cmd=open(f"/proc/{pid}/cmdline","rb").read().replace(b"\x00", b" ").decode()
    except OSError:
        continue
    if "server-monitoring" in cmd or "monitoring-api" in cmd or "go run" in cmd:
        try:
            for line in open(f"/proc/{pid}/status"):
                if line.startswith("VmRSS:"):
                    mb=max(mb, int(line.split()[1])/1024)
        except OSError:
            pass
print(f"{mb:.1f}")
PY
}

IFS=',' read -ra STEP_ARR <<<"$STEPS"
for n in "${STEP_ARR[@]}"; do
  n="$(echo "$n" | tr -d ' ')"
  echo "=== load devices=${n} duration=${DURATION}s ==="
  ch0=$(ch_raw_count)
  [[ "${ch0}" =~ ^[0-9]+$ ]] || ch0=0
  log="$OUT_DIR/sim-${n}.log"
  SIM_DEVICES="$n" SIM_API_URL="${API_URL}/api/v1/metrics" SIM_RATE_SEC=1 \
    SIM_CONCURRENCY="${SIM_CONCURRENCY:-256}" \
    "$BIN" >"$log" 2>&1 &
  spid=$!
  d0=$(disk_snap)
  sleep "$DURATION"
  d1=$(disk_snap)
  if kill -0 "$spid" 2>/dev/null; then
    kill -TERM "$spid" 2>/dev/null || true
    wait "$spid" 2>/dev/null || true
  fi
  sleep "${CH_LAG_SEC:-2}"
  ch1=$(ch_raw_count)
  [[ "${ch1}" =~ ^[0-9]+$ ]] || ch1=0
  sent=$(grep -E 'stats sent=' "$log" | tail -1 | sed -n 's/.*sent=\([0-9]*\).*/\1/p')
  failed=$(grep -E 'stats sent=' "$log" | tail -1 | sed -n 's/.*failed=\([0-9]*\).*/\1/p')
  sent=${sent:-0}
  failed=${failed:-0}
  wr=$(python3 - <<PY
print(round((${sent})/${DURATION}, 2))
PY
)
  stored=$(python3 - <<PY
print(round(max(0, int("${ch1}") - int("${ch0}")) / ${DURATION}, 2))
PY
)
  fr=$(python3 - <<PY
tot=${sent}+${failed}
print(0 if tot==0 else round(${failed}/tot, 4))
PY
)
  a1=$(query_sec '5 minutes ago'); a2=$(query_sec '5 minutes ago'); a3=$(query_sec '5 minutes ago')
  b1=$(query_sec '365 days ago'); b2=$(query_sec '365 days ago'); b3=$(query_sec '365 days ago')
  q5=$(median3 "$a1" "$a2" "$a3")
  qy=$(median3 "$b1" "$b2" "$b3")
  cpu=$(cpu_mem)
  rss=$(rss_mb)
  disk=$(python3 - <<PY
r0,w0 = "${d0}".split()
r1,w1 = "${d1}".split()
dt = max(1, int("${DURATION}"))
# /proc/diskstats sectors are 512 bytes
rb = max(0, int(r1) - int(r0)) * 512 / dt / 1e6
wb = max(0, int(w1) - int(w0)) * 512 / dt / 1e6
print(f"{rb:.2f},{wb:.2f}")
PY
)
  echo "${n},${DURATION},${sent},${failed},${wr},${fr},${stored},${q5},${qy},${cpu},${rss},${disk}" | tee -a "$CSV"
done

python3 "$ROOT/scripts/load/plot.py" "$CSV" "$OUT_DIR"
echo "wrote $CSV"
echo "hardware: $HW"
