#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# Same IDs as the running simulator (device-0001 … device-0050)
DEVICE_ID="${DEVICE_ID:-device-0001}"

echo "seeding 1 year (1-minute points) for ${DEVICE_ID} …"
docker compose -f "$ROOT/docker-compose.yml" exec -T clickhouse \
  clickhouse-client --password clickhouse --multiquery --param_id="${DEVICE_ID}" \
  < "$ROOT/scripts/seed-one-year.sql"

echo "done. counts:"
docker compose -f "$ROOT/docker-compose.yml" exec clickhouse \
  clickhouse-client --password clickhouse --param_id="${DEVICE_ID}" -q "
SELECT
  count() AS rows_1m,
  min(bucket) AS min_bucket,
  max(bucket) AS max_bucket
FROM monitoring.metrics_1m
WHERE device_id={id:String}
"
echo "UI: select ${DEVICE_ID}, range 1 Year"
