#!/bin/bash
# سرویس Compose «seed»: یک سال 1m برای device-0001.
# اگر metrics_1d از قبل پر باشد هیچ insertی نمی‌زند (volume تکراری نشود).
# MV همان insert را به 1h و 1d می‌برد تا نمودار سال در UI کار کند.
set -euo pipefail
HOST="${CLICKHOUSE_HOST:-clickhouse}"
USER="${CLICKHOUSE_USER:-default}"
PASSWORD="${CLICKHOUSE_PASSWORD:-clickhouse}"
DEVICE="${SEED_DEVICE_ID:-device-0001}"

n=$(clickhouse-client --host "$HOST" --user "$USER" --password "$PASSWORD" -q \
  "SELECT count() FROM monitoring.metrics_1d WHERE device_id='${DEVICE}'" || echo 0)
n=$(echo "$n" | tr -d '[:space:]')
if [[ "${n}" =~ ^[0-9]+$ ]] && [[ "${n}" -gt 100 ]]; then
  echo "year seed skip: ${DEVICE} already has ${n} daily rows"
  exit 0
fi

echo "year seed: inserting 1m history for ${DEVICE} …"
clickhouse-client --host "$HOST" --user "$USER" --password "$PASSWORD" \
  --param_id="${DEVICE}" --queries-file /sql/seed-one-year.sql
echo "year seed done"
