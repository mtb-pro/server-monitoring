#!/usr/bin/env bash
# تست تکرارپذیر چالش: health → ingest → ردیف ClickHouse → query کوتاه → لیست دستگاه → UI → نمودار ۱ سال.
# پیش‌نیاز: docker compose up و سرویس seed. خروجی موفق: «smoke ok» و year query با r=1d.
# Usage: API_URL=http://127.0.0.1:18080 ./scripts/smoke.sh
set -euo pipefail

API_URL="${API_URL:-http://127.0.0.1:18080}"
CH_URL="${CH_URL:-http://127.0.0.1:18123}"
CH_USER="${CH_USER:-default}"
CH_PASSWORD="${CH_PASSWORD:-clickhouse}"
WAIT_SEC="${WAIT_SEC:-2}"

fail() { echo "FAIL: $*" >&2; exit 1; }
ok() { echo "ok  $*"; }

command -v python3 >/dev/null || fail "python3 is required"
command -v curl >/dev/null || fail "curl is required"

iso_utc() { date -u -d "$1" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -v"$1" +%Y-%m-%dT%H:%M:%SZ; }

DEVICE="smoke-$(date -u +%s)"
NOW=$(date -u +%Y-%m-%dT%H:%M:%SZ)

echo "API_URL=${API_URL}"
echo "device=${DEVICE}"

code=$(curl -sS -o /tmp/smoke-health.json -w '%{http_code}' "${API_URL}/health" || true)
[[ "${code}" == "200" ]] || fail "health HTTP ${code}"
python3 - <<'PY' || fail "health json"
import json
d=json.load(open("/tmp/smoke-health.json"))
assert d.get("status")=="ok", d
PY
ok "health"

body=$(python3 - <<PY
import json
print(json.dumps({
  "device_id": "${DEVICE}",
  "event_time": "${NOW}",
  "cpu_usage": 11.1, "memory_usage": 22.2, "disk_usage": 33.3,
  "disk_busy": 4.4, "network_in": 5.5, "network_out": 6.6, "fan_speed": 7.7
}))
PY
)
code=$(curl -sS -o /tmp/smoke-ingest.json -w '%{http_code}' \
  -H 'Content-Type: application/json' -d "${body}" \
  "${API_URL}/api/v1/metrics" || true)
[[ "${code}" == "202" ]] || fail "ingest HTTP ${code} $(cat /tmp/smoke-ingest.json)"
python3 - <<'PY' || fail "ingest json"
import json
d=json.load(open("/tmp/smoke-ingest.json"))
assert d.get("event_id"), d
PY
ok "ingest HTTP 202"

DUP_EVENT="dup-${DEVICE}"
dup_body=$(python3 - <<PY
import json
print(json.dumps({
  "device_id": "${DEVICE}",
  "event_id": "${DUP_EVENT}",
  "event_time": "${NOW}",
  "cpu_usage": 11.1, "memory_usage": 22.2, "disk_usage": 33.3,
  "disk_busy": 4.4, "network_in": 5.5, "network_out": 6.6, "fan_speed": 7.7
}))
PY
)
for _ in 1 2; do
  dcode=$(curl -sS -o /tmp/smoke-dup.json -w '%{http_code}' \
    -H 'Content-Type: application/json' -d "${dup_body}" \
    "${API_URL}/api/v1/metrics" || true)
  [[ "${dcode}" == "202" ]] || fail "duplicate ingest HTTP ${dcode} $(cat /tmp/smoke-dup.json)"
done
ok "duplicate ingest HTTP 202 x2 event_id=${DUP_EVENT}"

sleep "${WAIT_SEC}"

ch_ok=0
if curl -sf -u "${CH_USER}:${CH_PASSWORD}" "${CH_URL}/ping" >/dev/null 2>&1; then
  cnt=$(curl -sS -u "${CH_USER}:${CH_PASSWORD}" \
    --data-binary "SELECT count() FROM monitoring.metrics_raw WHERE device_id='${DEVICE}' FORMAT TSV" \
    "${CH_URL}/" | tr -d '[:space:]')
  [[ "${cnt}" =~ ^[0-9]+$ && "${cnt}" -ge 1 ]] || fail "clickhouse raw count=${cnt:-empty}"
  ok "clickhouse raw rows=${cnt}"
  dup_final=$(curl -sS -u "${CH_USER}:${CH_PASSWORD}" \
    --data-binary "SELECT count() FROM monitoring.metrics_raw FINAL WHERE device_id='${DEVICE}' AND event_id='${DUP_EVENT}' FORMAT TSV" \
    "${CH_URL}/" | tr -d '[:space:]')
  [[ "${dup_final}" == "1" ]] || fail "duplicate event_id FINAL count=${dup_final:-empty} want 1"
  ok "duplicate event_id FINAL count=1"
  ch_ok=1
else
  echo "skip clickhouse ping (${CH_URL})"
fi

FROM=$(iso_utc '15 minutes ago')
TO=$(date -u +%Y-%m-%dT%H:%M:%SZ)
qs="device_ids=${DEVICE}&sensors=cpu_usage&from=${FROM}&to=${TO}&max_points=50"
points=0
for i in 1 2 3 4 5; do
  code=$(curl -sS -o /tmp/smoke-query.json -w '%{http_code}' \
    "${API_URL}/api/v1/metrics/query?${qs}" || true)
  [[ "${code}" == "200" ]] || fail "query HTTP ${code} $(cat /tmp/smoke-query.json)"
  points=$(python3 - <<'PY'
import json
d=json.load(open("/tmp/smoke-query.json"))
assert "s" in d and "r" in d, d
pts=(d["s"][0].get("p") or []) if d.get("s") else []
print(len(pts))
PY
)
  [[ "${points}" -ge 1 ]] && break
  sleep 1
done
[[ "${points}" -ge 1 ]] || fail "query returned no points (compact keys s/p). body=$(cat /tmp/smoke-query.json)"
python3 - <<'PY' || fail "query shape"
import json
d=json.load(open("/tmp/smoke-query.json"))
s=d["s"][0]
assert s["d"], s
assert s["n"]=="cpu_usage", s
p=s["p"][0]
for k in "t","m","x","a","l","c":
    assert k in p, p
print("resolution", d.get("r"), "avg", p["a"])
PY
ok "query chart points=${points}"

code=$(curl -sS -o /tmp/smoke-devices.json -w '%{http_code}' \
  "${API_URL}/api/v1/devices?q=${DEVICE}&limit=20" || true)
[[ "${code}" == "200" ]] || fail "devices HTTP ${code}"
python3 - <<PY || fail "device not listed"
import json
d=json.load(open("/tmp/smoke-devices.json"))
ids=[x.get("id") for x in d.get("devices") or []]
assert "${DEVICE}" in ids, ids
PY
ok "devices list"

curl -sS -o /tmp/smoke-devices-miss.json \
  "${API_URL}/api/v1/devices?q=zzz-no-such-device&limit=20" || fail "devices miss request"
python3 - <<'PY' || fail "search should return no devices for unknown q"
import json
d=json.load(open("/tmp/smoke-devices-miss.json"))
devs=d.get("devices") or []
assert devs == [], d
PY
ok "devices search miss"

ui=$(curl -sS -o /tmp/smoke-ui.html -w '%{http_code}' "${API_URL}/ui/index.html" || true)
[[ "${ui}" == "200" ]] || fail "ui HTTP ${ui}"
grep -q 'metrics/query' /tmp/smoke-ui.html || fail "ui missing metrics/query"
grep -q 'api/v1/devices' /tmp/smoke-ui.html || fail "ui missing devices search"
grep -q "qs.set('q'" /tmp/smoke-ui.html || fail "ui must send q= to API"
ok "ui served"

YFROM=$(iso_utc '365 days ago')
ycode=$(curl -sS -o /tmp/smoke-year.json -w '%{http_code}' \
  "${API_URL}/api/v1/metrics/query?device_ids=device-0001&sensors=cpu_usage&from=${YFROM}&to=${TO}&max_points=400" || true)
[[ "${ycode}" == "200" ]] || fail "year query HTTP ${ycode} $(cat /tmp/smoke-year.json 2>/dev/null)"
ypts=$(python3 - <<'PY'
import json
d=json.load(open("/tmp/smoke-year.json"))
pts=(d["s"][0].get("p") or []) if d.get("s") else []
print(len(pts), d.get("r"))
PY
)
ycount=${ypts%% *}
yres=${ypts##* }
[[ "${ycount}" -ge 200 && "${yres}" == "1d" ]] || fail "year chart r=${yres} points=${ycount} (want r=1d and >=200 points)"
ok "year query r=1d points=${ycount}"

echo "smoke ok"
