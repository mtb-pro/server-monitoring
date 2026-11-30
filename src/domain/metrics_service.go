// قوانین دامنه: اعتبارسنجی نمونه، بچ insert، محدودیت کوئری نمودار.
package domain

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/mtb-pro/server-monitoring/pkg/config"
	"github.com/sirupsen/logrus"
)

// LiveBroadcaster بعد از ذخیرهٔ موفق، نمونه را به WebSocket می‌فرستد (اختیاری).
type LiveBroadcaster interface {
	Broadcast(report MetricReport)
}

// MonitoringService هستهٔ ingest و query. صف جدا ندارد؛ بچ در حافظه است.
type MonitoringService struct {
	cfg     config.App
	repoDb  DeviceStore
	metrics MetricsStore
	live    LiveBroadcaster

	mu         sync.Mutex
	stopOnce   sync.Once
	wg         sync.WaitGroup
	localBatch []MetricReport
	localFlush *time.Ticker
	localStop  chan struct{}
}

// NewMonitoringService بچ‌کننده را در goroutine جدا راه می‌اندازد؛ موقع shutdown باید Stop صدا زده شود.
func NewMonitoringService(cfg config.App, repo DeviceStore, metrics MetricsStore, live LiveBroadcaster) *MonitoringService {
	s := &MonitoringService{
		cfg: cfg, repoDb: repo, metrics: metrics, live: live,
		localStop:  make(chan struct{}),
		localBatch: make([]MetricReport, 0, cfg.BatchSize),
		localFlush: time.NewTicker(cfg.BatchFlushDur),
	}
	s.wg.Add(1)
	go s.runLocalBatcher()
	return s
}

// runLocalBatcher هر BatchFlushDur یک‌بار بچ را به ClickHouse می‌فرستد.
func (s *MonitoringService) runLocalBatcher() {
	defer s.wg.Done()
	for {
		select {
		case <-s.localStop:
			s.flushLocal(context.Background())
			return
		case <-s.localFlush.C:
			s.flushLocal(context.Background())
		}
	}
}

// Stop تیکر را می‌بندد، آخرین بچ را می‌نویسد، و تا پایان flush صبر می‌کند.
func (s *MonitoringService) Stop() {
	s.stopOnce.Do(func() {
		if s.localFlush != nil {
			s.localFlush.Stop()
		}
		close(s.localStop)
		s.wg.Wait()
	})
}

// Ingest یک نمونه را validate می‌کند، دستگاه را ثبت می‌کند، و در بچ می‌گذارد.
// وقتی بچ پر شود همان لحظه flush می‌شود؛ در غیر این صورت تا تیکر صبر می‌کند. خطا یعنی نمونه قبول نشده.
func (s *MonitoringService) Ingest(ctx context.Context, report MetricReport) error {
	if report.SchemaVer == 0 {
		report.SchemaVer = 1
	}
	if err := report.Validate(); err != nil {
		return fmt.Errorf("validation: %w", err)
	}
	report.RoundSensors()
	if err := s.repoDb.EnsureDevice(ctx, report.DeviceID); err != nil {
		return fmt.Errorf("device registry: %w", err)
	}
	s.mu.Lock()
	s.localBatch = append(s.localBatch, report)
	full := len(s.localBatch) >= s.cfg.BatchSize
	s.mu.Unlock()
	if full {
		s.flushLocal(ctx)
	}
	return nil
}

func (s *MonitoringService) pendingCap() int {
	if s.cfg.IngestMaxPending > 0 {
		return s.cfg.IngestMaxPending
	}
	n := s.cfg.BatchSize * 8
	if n < 1024 {
		return 1024
	}
	return n
}

// flushLocal بچ را از حافظه برمی‌دارد و InsertReports می‌زند.
// اگر insert شکست بخورد بچ به جلوی صف برمی‌گردد (at-least-once) و خطا لاگ می‌شود؛ دور ریخته نمی‌شود مگر سقف حافظه پر باشد.
func (s *MonitoringService) flushLocal(ctx context.Context) {
	s.mu.Lock()
	if len(s.localBatch) == 0 {
		s.mu.Unlock()
		return
	}
	batch := make([]MetricReport, len(s.localBatch))
	copy(batch, s.localBatch)
	s.localBatch = s.localBatch[:0]
	s.mu.Unlock()
	if err := s.metrics.InsertReports(ctx, batch); err != nil {
		s.requeueFailed(batch, err)
		return
	}
	s.notifyLive(batch)
}

func (s *MonitoringService) requeueFailed(batch []MetricReport, err error) {
	s.mu.Lock()
	s.localBatch = append(batch, s.localBatch...)
	capn := s.pendingCap()
	dropped := 0
	if len(s.localBatch) > capn {
		dropped = len(s.localBatch) - capn
		s.localBatch = s.localBatch[:capn]
	}
	pending := len(s.localBatch)
	s.mu.Unlock()
	log := logrus.WithError(err).WithField("pending", pending)
	if dropped > 0 {
		log.WithField("dropped", dropped).Error("clickhouse insert failed; requeued batch, dropped overflow")
		return
	}
	log.Error("clickhouse insert failed; requeued batch for retry")
}

func (s *MonitoringService) notifyLive(batch []MetricReport) {
	if s.live == nil {
		return
	}
	for _, r := range batch {
		s.live.Broadcast(r)
	}
}

// ListDevices جستجوی دستگاه برای UI است (پارامتر q در HTTP).
func (s *MonitoringService) ListDevices(ctx context.Context, search string, limit int) ([]DeviceEntity, error) {
	return s.repoDb.ListDevices(ctx, search, limit)
}

// QueryMetrics نمودار را از جدول مناسب (raw/1m/1h/1d) می‌خواند. سقف تعداد دستگاه/سنسور/نقطه از config است.
func (s *MonitoringService) QueryMetrics(ctx context.Context, deviceIDs, sensors []string, from, to time.Time, maxPoints int) ([]MetricSeries, error) {
	if len(deviceIDs) == 0 {
		return nil, fmt.Errorf("device_ids required")
	}
	if len(deviceIDs) > s.cfg.QueryMaxDevices {
		return nil, fmt.Errorf("too many devices (max %d)", s.cfg.QueryMaxDevices)
	}
	if len(sensors) == 0 {
		sensors = AllSensors
	}
	if len(sensors) > s.cfg.QueryMaxSensors {
		return nil, fmt.Errorf("too many sensors (max %d)", s.cfg.QueryMaxSensors)
	}
	if maxPoints <= 0 || maxPoints > s.cfg.QueryMaxPoints {
		maxPoints = s.cfg.QueryMaxPoints
	}
	if to.Before(from) {
		return nil, fmt.Errorf("invalid time range")
	}
	return s.metrics.QuerySeries(ctx, deviceIDs, sensors, from, to, maxPoints)
}

// Health برای /health: اگر ClickHouse جواب ندهد، سرویس degraded است.
func (s *MonitoringService) Health(ctx context.Context) error {
	return s.metrics.PingQuery(ctx)
}
