package domain

import (
	"context"
	"time"
)

// MetricsStore نوشتن بچ ingest و خواندن سری نمودار است.
type MetricsStore interface {
	InsertReports(ctx context.Context, batch []MetricReport) error
	QuerySeries(ctx context.Context, deviceIDs, sensors []string, from, to time.Time, maxPoints int) ([]MetricSeries, error)
	PingQuery(ctx context.Context) error
}

// DeviceStore رجیستری دستگاه برای جستجوی UI است (جدول devices).
type DeviceStore interface {
	EnsureDevice(ctx context.Context, deviceID string) error
	ListDevices(ctx context.Context, search string, limit int) ([]DeviceEntity, error)
}