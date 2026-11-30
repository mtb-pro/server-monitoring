// تنظیمات اجرا از متغیر محیط. پیش‌فرض‌ها برای Docker Compose هستند.
package config

import (
	"strconv"
	"time"

	envplus "github.com/mtb-pro/server-monitoring/src/pkg/go-plus/env"
)

// App holds runtime configuration loaded from the environment.
type App struct {
	HTTPAddress string
	GRPCAddress string

	ClickHouseAddr     string
	ClickHouseDatabase string
	ClickHouseUser     string
	ClickHousePassword string

	BatchSize        int           // حداکثر ردیف در یک INSERT (BATCH_SIZE)
	BatchFlushDur    time.Duration // حداکثر فاصلهٔ flush (BATCH_FLUSH_MS)
	IngestMaxPending int           // سقف ردیف در حافظه اگر insert شکست بخورد (INGEST_MAX_PENDING؛ ۰ = پیش‌فرض)

	QueryMaxDevices  int
	QueryMaxSensors  int
	QueryMaxPoints   int
	QueryTimeout     time.Duration
	IngestMaxBodyBytes int64
}

// Load مقادیر را از env می‌خواند. بدون Docker به CLICKHOUSE_ADDR=127.0.0.1:19000 نیاز است.
func Load() App {
	flushMs, _ := strconv.Atoi(envplus.EnvOrDefault("BATCH_FLUSH_MS", "200"))
	batchSize, _ := strconv.Atoi(envplus.EnvOrDefault("BATCH_SIZE", "10000"))
	qTimeoutSec, _ := strconv.Atoi(envplus.EnvOrDefault("QUERY_TIMEOUT_SEC", "30"))
	maxDevices, _ := strconv.Atoi(envplus.EnvOrDefault("QUERY_MAX_DEVICES", "10"))
	maxSensors, _ := strconv.Atoi(envplus.EnvOrDefault("QUERY_MAX_SENSORS", "7"))
	maxPoints, _ := strconv.Atoi(envplus.EnvOrDefault("QUERY_MAX_POINTS", "2000"))
	maxBody, _ := strconv.ParseInt(envplus.EnvOrDefault("INGEST_MAX_BODY_BYTES", "1048576"), 10, 64)
	maxPending, _ := strconv.Atoi(envplus.EnvOrDefault("INGEST_MAX_PENDING", "0"))

	return App{
		HTTPAddress:        envplus.EnvOrDefault("HTTP_ADDRESS", "0.0.0.0:8000"),
		GRPCAddress:        envplus.EnvOrDefault("GRPC_ADDRESS", "0.0.0.0:50051"),
		ClickHouseAddr:     envplus.EnvOrDefault("CLICKHOUSE_ADDR", "localhost:9000"),
		ClickHouseDatabase: envplus.EnvOrDefault("CLICKHOUSE_DATABASE", "monitoring"),
		ClickHouseUser:     envplus.EnvOrDefault("CLICKHOUSE_USER", "default"),
		ClickHousePassword: envplus.EnvOrDefault("CLICKHOUSE_PASSWORD", ""),
		BatchSize:          batchSize,
		BatchFlushDur:      time.Duration(flushMs) * time.Millisecond,
		IngestMaxPending:   maxPending,
		QueryMaxDevices:    maxDevices,
		QueryMaxSensors:    maxSensors,
		QueryMaxPoints:     maxPoints,
		QueryTimeout:       time.Duration(qTimeoutSec) * time.Second,
		IngestMaxBodyBytes: maxBody,
	}
}